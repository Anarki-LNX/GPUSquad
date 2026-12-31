package host

import (
	"errors"
	"testing"

	"kiserver/internal/core"
	"kiserver/internal/engines"
	"kiserver/internal/hardware"
)

// machineWith has a card of 8 GB for each number, which is what is in use there.
func machineWith(used ...int64) *Host {
	total := int64(8192)
	h := &Host{devices: map[string]string{}, changed: make(chan struct{}, 1)}
	h.machine.RAMTotal, h.machine.RAMUsed = 16000, 1500
	for i, u := range used {
		id := string(rune('a' + i))
		h.devices[id] = "Vulkan" + string(rune('0'+i))
		h.machine.Cards = append(h.machine.Cards, hardware.Card{ID: id, VRAMTotal: &total, VRAMUsed: &u, OtherMiB: u})
	}
	return h
}

func load(h *Host, id string, ram int64, shares ...engines.Share) {
	h.loaded = append(h.loaded, core.Loaded{Placement: engines.Placement{ModelID: id, RAMMiB: ram, Shares: shares}})
	h.foreign()
}

func voice(busy *bool) core.Guest {
	return core.Guest{Name: "sprache", VRAMMiB: 3584, RAMMiB: 1024, Busy: func() bool { return *busy }, Leave: func() {}}
}

func TestGuestGetsAFreeCard(t *testing.T) {
	busy := false
	for name, c := range map[string]struct {
		used   []int64
		change func(h *Host)
		device string
		err    error
	}{
		"beside a model": {[]int64{5000, 4000, 200}, func(h *Host) {
			load(h, "m", 0, engines.Share{CardID: "a", MiB: 5000}, engines.Share{CardID: "b", MiB: 4000})
		}, "Vulkan2", nil},
		"rather idle than full":    {[]int64{4000, 200}, func(h *Host) { load(h, "m", 0, engines.Share{CardID: "a", MiB: 4000}) }, "Vulkan1", nil},
		"the emptiest stays":       {[]int64{200, 2000}, nil, "Vulkan1", nil},
		"every card has a model":   {[]int64{6000, 6000}, nil, "", core.ErrNoCard},
		"no cards":                 {nil, nil, "", core.ErrNoCard},
		"kept for pictures":        {[]int64{200}, func(h *Host) { h.kept = "a"; h.foreign() }, "", core.ErrNoCard},
		"a picture is painted":     {[]int64{200}, func(h *Host) { h.promise("p", []string{"a"}) }, "", core.ErrNoCard},
		"of another computer":      {[]int64{200}, func(h *Host) { h.machine.Cards[0].Net = true }, "", core.ErrNoCard},
		"has failed":               {[]int64{200}, func(h *Host) { h.machine.Cards[0].Lost = true }, "", core.ErrNoCard},
		"sleeps":                   {[]int64{200}, func(h *Host) { h.machine.Cards[0].VRAMUsed = nil }, "", core.ErrNoCard},
		"system memory is full":    {[]int64{200}, func(h *Host) { h.machine.RAMUsed = 14900 }, "", core.ErrNoMemory},
		"a model is loaded now":    {[]int64{200}, func(h *Host) { h.jobs = []*job{{Job: core.Job{Kind: "load"}}} }, "", core.ErrBusy},
		"the engine knows no card": {[]int64{200}, func(h *Host) { clear(h.devices) }, "", core.ErrNoCard},
	} {
		h := machineWith(c.used...)
		if c.change != nil {
			c.change(h)
		}
		before := len(h.loaded)
		device, err := h.Lend(voice(&busy))
		if device != c.device || !errors.Is(err, c.err) || len(h.loaded) != before {
			t.Errorf("%s: %q %v", name, device, err)
		}
	}
}

func TestGuestCountsAndGivesWay(t *testing.T) {
	h, busy := machineWith(200, 200), true
	if _, err := h.Lend(voice(&busy)); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Lend(voice(&busy)); !errors.Is(err, core.ErrNoCard) {
		t.Error("one guest at a time", err)
	}
	m := engines.Model{ID: "m", WeightsMiB: 11000, ContextMiB: 300, RAMMiB: 11900, Layers: 40}
	verdict := func() engines.Verdict { return engines.MakePlan(m, h.forModels(), nil, "").Verdict }
	h.foreign()
	if verdict() != engines.No {
		t.Error("while somebody talks its memory is taken, also before it is filled")
	}
	if _, _, cards, ok := h.FreeCards(); !ok || cards[0] == h.guest.card {
		t.Error("a picture takes the other card", cards, ok)
	}
	h.paint = nil
	h.foreign()
	// Now it is there and the readings show it.
	for i, c := range h.machine.Cards {
		if c.ID == h.guest.card {
			used := int64(200 + 3584)
			h.machine.Cards[i].VRAMUsed = &used
		}
	}
	h.machine.RAMUsed += 1024
	h.foreign()
	if o := h.machine.RAMOther; o != 1500+1024 {
		t.Error("counted twice", o)
	}
	if verdict() != engines.No {
		t.Error("still busy")
	}
	busy = false
	if v := verdict(); v != engines.Good && v != engines.Tight {
		t.Error("a pause must not keep a model away", v)
	}
	left := false
	h.guest.Leave = func() { left = true }
	h.makeRoom()()
	if busy = true; !left || verdict() == engines.No {
		t.Error("it is on its way out")
	}
	h.GiveBack()
	if h.guest != nil || h.machine.Cards[0].Promised+h.machine.Cards[1].Promised != 0 {
		t.Error("everything is free")
	}
	h.makeRoom()()
}
