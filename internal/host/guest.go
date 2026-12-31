package host

// A module that computes on a card for a while, for example the voice. It gets
// what models and pictures leave over, and gives way when a model is loaded.

import (
	"cmp"
	"slices"

	"kiserver/internal/core"
	"kiserver/internal/engines"
	"kiserver/internal/hardware"
)

const (
	// spareMiB stays free on the card of a guest, a guess is never exact.
	spareMiB = 256
	// spareRAMMiB stays free in the system memory beside everything.
	spareRAMMiB = 512
)

type guest struct {
	core.Guest
	card      string
	used      int64 // on the card before it came
	before    int64 // of that by other programs
	ramBefore int64
	leaving   bool
}

// Lend implements core.Lender. A card without any model comes first, so that
// nobody becomes slower, and among those the fullest that still has room.
func (h *Host) Lend(g core.Guest) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.guest != nil {
		return "", core.ErrNoCard
	}
	for _, j := range h.jobs {
		if j.Kind == "load" && j.Error == "" {
			return "", core.ErrBusy // its memory is not taken yet
		}
	}
	if h.machine.RAMTotal-h.machine.RAMUsed < g.RAMMiB+spareRAMMiB {
		return "", core.ErrNoMemory
	}
	type place struct {
		card   hardware.Card
		shared bool
		room   int64
	}
	var free []place
	for _, c := range h.machine.Cards {
		_, known := h.devices[c.ID]
		room := h.roomOn(c)
		if !known || c.Net || c.Reserved || room < g.VRAMMiB+spareMiB || h.paint != nil && on(h.paint.Shares, c.ID) {
			continue
		}
		free = append(free, place{c, slices.ContainsFunc(h.loaded, func(l core.Loaded) bool { return on(l.Shares, c.ID) }), room})
	}
	if len(free) == 0 {
		return "", core.ErrNoCard
	}
	best := slices.MinFunc(free, func(a, b place) int {
		if a.shared != b.shared {
			if b.shared {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.room, b.room)
	}).card
	h.guest = &guest{Guest: g, card: best.ID, used: *best.VRAMUsed, before: best.OtherMiB, ramBefore: h.machine.RAMOther}
	h.foreign()
	h.soon()
	return h.devices[best.ID], nil
}

func on(shares []engines.Share, card string) bool {
	return slices.ContainsFunc(shares, func(s engines.Share) bool { return s.CardID == card })
}

// GiveBack implements core.Lender.
func (h *Host) GiveBack() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.guest = nil
	h.foreign()
	h.soon()
}

// forModels is the machine as a model finds it: a guest with nothing to do goes
// before the model is loaded. Call it locked.
func (h *Host) forModels() hardware.Machine {
	m, g := h.machine, h.guest
	if g == nil || !g.leaving && g.Busy() {
		return m
	}
	m.RAMOther = max(m.RAMOther-g.RAMMiB, 0)
	m.Cards = slices.Clone(m.Cards)
	for i := range m.Cards {
		if c := &m.Cards[i]; c.ID == g.card {
			c.OtherMiB, c.Promised = max(c.OtherMiB-g.VRAMMiB, min(g.before, c.OtherMiB)), 0
		}
	}
	return m
}

// makeRoom returns what sends an idle guest away before a model is loaded. Call
// it locked, and the result without the lock.
func (h *Host) makeRoom() func() {
	g := h.guest
	if g == nil || g.Busy() {
		return func() {}
	}
	g.leaving = true
	return g.Leave
}

// CanHush says whether a model can be asked to answer without thinking first.
func (h *Host) CanHush(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.files[id].canHush
}
