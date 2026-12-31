package host

import (
	"cmp"
	"slices"
	"strings"

	"kiserver/internal/core"
	"kiserver/internal/engines"
	"kiserver/internal/hardware"
)

// What painting needs on the cards in MiB, measured with 1024 x 1024: the model
// with its working memory, and the reader of the description with the decoder.
const (
	paintMiB = 6000
	readMiB  = 4200
	bothMiB  = 7400 // on one card; the parts then take turns
)

// promised is what a picture will take on a card: the number of its cards, and
// which of them it is.
func promised(cards, number int) int64 {
	switch {
	case cards == 1:
		return bothMiB
	case number == 0:
		return paintMiB
	}
	return readMiB
}

// FreeCards finds the emptiest cards and promises them to the picture, until
// Painting says that it is finished. So no model can come in between. While a model is being loaded it finds
// none, because the memory is not taken yet but promised.
func (h *Host) FreeCards() (paint, read string, cards []string, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if paint, read, cards, ok = h.freeCards(); ok {
		h.promise(h.painter, cards)
		h.foreign()
	}
	return paint, read, cards, ok
}

func (h *Host) freeCards() (paint, read string, cards []string, ok bool) {
	for _, j := range h.jobs {
		if j.Kind == "load" && j.Error == "" {
			return "", "", nil, false
		}
	}
	if c := h.reserved(); c != nil {
		if h.roomOn(*c) < bothMiB {
			return "", "", nil, false
		}
		device := strings.ToLower(h.devices[c.ID])
		return device, device, []string{c.ID}, true
	}
	type space struct {
		id, device string
		miB        int64
	}
	var free []space
	for _, c := range h.machine.Cards {
		if device, known := h.devices[c.ID]; known && !c.Lost && c.VRAMTotal != nil && c.VRAMUsed != nil {
			free = append(free, space{c.ID, strings.ToLower(device), h.roomOn(c)})
		}
	}
	// With equal space the last cards, because models begin with the first.
	slices.Reverse(free)
	slices.SortStableFunc(free, func(a, b space) int { return cmp.Compare((b.miB+256)/512, (a.miB+256)/512) })
	switch {
	case len(free) > 1 && free[0].miB >= paintMiB && free[1].miB >= readMiB:
		return free[0].device, free[1].device, []string{free[0].id, free[1].id}, true
	case len(free) > 0 && free[0].miB >= bothMiB:
		return free[0].device, free[0].device, []string{free[0].id}, true
	}
	return "", "", nil, false
}

// roomOn is the free memory of a card, 0 when it does not say. A guest counts
// from the moment it was let in. Call it locked.
func (h *Host) roomOn(c hardware.Card) int64 {
	if c.Lost || c.VRAMTotal == nil || c.VRAMUsed == nil {
		return 0
	}
	used := *c.VRAMUsed
	if h.guest != nil && h.guest.card == c.ID {
		used = max(used, h.guest.used+h.guest.VRAMMiB)
	}
	return *c.VRAMTotal - used
}

// reserved finds the card for pictures. A card that has failed or was taken out
// does not count, then any other is good. Call it locked.
func (h *Host) reserved() *hardware.Card {
	if h.resting {
		return nil
	}
	for i, c := range h.machine.Cards {
		if _, known := h.devices[c.ID]; known && h.kept == c.ID && !c.Lost {
			return &h.machine.Cards[i]
		}
	}
	return nil
}

// blockers are the loaded models of which one has to go before a picture fits.
func (h *Host) blockers() []string {
	list := []string{}
	only := h.reserved()
	for _, l := range h.loaded {
		if slices.ContainsFunc(l.Shares, func(s engines.Share) bool {
			i := slices.IndexFunc(h.machine.Cards, func(c hardware.Card) bool { return c.ID == s.CardID })
			return i >= 0 && !h.machine.Cards[i].Net && (only == nil || only.ID == s.CardID) && h.roomOn(h.machine.Cards[i])+s.MiB >= bothMiB
		}) {
			list = append(list, l.ModelID)
		}
	}
	return list
}

// Reserve keeps a card for pictures, empty: none. Models that already lie there
// stay until somebody unloads them.
func (h *Host) Reserve(card string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if card != "" {
		i := slices.IndexFunc(h.machine.Cards, func(c hardware.Card) bool { return c.ID == card })
		if i < 0 {
			return core.ErrNotFound
		}
		if c := h.machine.Cards[i]; c.Lost || c.Net || c.VRAMTotal == nil || *c.VRAMTotal < bothMiB {
			return core.ErrDoesNotFit
		}
	}
	tx, err := h.store.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM picture_card"); err != nil {
		return err
	}
	if card != "" {
		if _, err := tx.Exec("INSERT INTO picture_card (id) VALUES (?)", card); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	h.kept = card
	h.foreign()
	h.soon()
	return nil
}

// Painter says which model is there for pictures, empty: none.
func (h *Host) Painter(name string) {
	h.mu.Lock()
	changed := h.painter != name
	h.painter = name
	h.mu.Unlock()
	if changed {
		h.soon()
	}
}

// Pictures says whether there are any at all. Without them the card that is kept
// for them is free, and it is kept again when they come back.
func (h *Host) Pictures(on bool) {
	defer h.soon()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.resting = !on
	h.foreign()
}

// Painting shows which model paints on which cards, none: finished.
func (h *Host) Painting(name string, cards []string) {
	defer h.soon()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.promise(name, cards)
	h.foreign()
}

func (h *Host) promise(name string, cards []string) {
	h.paint = nil
	if len(cards) > 0 {
		h.paint = &core.Paint{Name: name}
		for _, id := range cards {
			h.paint.Shares = append(h.paint.Shares, engines.Share{CardID: id})
		}
	}
}

// Painted shows how far the picture is.
func (h *Host) Painted(step, steps int) {
	h.mu.Lock()
	if h.paint != nil {
		h.paint.Step, h.paint.Steps = step, steps
	}
	h.mu.Unlock()
	h.soon()
}
