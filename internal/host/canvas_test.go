package host

import (
	"path/filepath"
	"testing"

	"kiserver/internal/core"
	"kiserver/internal/engines"
	"kiserver/internal/hardware"
	"kiserver/internal/store"
)

func TestFreeCards(t *testing.T) {
	total := int64(8192)
	h := &Host{devices: map[string]string{}, changed: make(chan struct{}, 1)}
	set := func(used ...int64) {
		h.machine.Cards = nil
		for i, u := range used {
			id := string(rune('a' + i))
			h.devices[id] = "Vulkan" + string(rune('0'+i))
			h.machine.Cards = append(h.machine.Cards, hardware.Card{ID: id, VRAMTotal: &total, VRAMUsed: &u})
		}
	}
	for _, c := range []struct {
		used        []int64
		paint, read string
	}{
		{[]int64{5000, 5000, 5000, 5, 5}, "vulkan4", "vulkan3"},    // beside a big model
		{[]int64{5000, 5, 5000, 3000, 5000}, "vulkan1", "vulkan3"}, // two different ones
		{[]int64{5000, 5, 5000}, "vulkan1", "vulkan1"},             // only one is free
		{[]int64{5000, 5000}, "", ""},
		{nil, "", ""},
	} {
		set(c.used...)
		if paint, read, _, ok := h.FreeCards(); paint != c.paint || read != c.read || ok != (c.paint != "") {
			t.Errorf("%v: %s %s %v", c.used, paint, read, ok)
		}
	}
	h.paint = nil
	set(5, 5)
	h.jobs = []*job{{Job: core.Job{Kind: "load"}}}
	if _, _, _, ok := h.FreeCards(); ok {
		t.Error("while a model is loaded, its cards are promised")
	}
}

func TestPaintIsShownOnTheCard(t *testing.T) {
	h := &Host{}
	h.machine.Cards = []hardware.Card{{ID: "a", OtherMiB: 5}, {ID: "b", OtherMiB: 5000}}
	h.Painting("Maler", []string{"b"})
	h.Painted(3, 8)
	s := h.state()
	if s.Paint == nil || s.Paint.Name != "Maler" || s.Paint.Step != 3 || s.Paint.Steps != 8 || len(s.Paint.Shares) != 1 || s.Paint.Shares[0].MiB != 5000 || s.Painting[0] != "b" {
		t.Errorf("%+v", s.Paint)
	}
	h.Painting("", nil)
	if s := h.state(); s.Paint != nil || len(s.Painting) != 0 {
		t.Errorf("still painting: %+v", s.Paint)
	}
}

func TestReservedCard(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	total, small, empty, half := int64(8192), int64(4096), int64(5), int64(5000)
	h := &Host{store: s, devices: map[string]string{"a": "Vulkan0", "b": "Vulkan1", "c": "Vulkan2"}, changed: make(chan struct{}, 1)}
	h.machine.RAMTotal = 16000
	h.machine.Cards = []hardware.Card{{ID: "a", VRAMTotal: &total, VRAMUsed: &half}, {ID: "b", VRAMTotal: &total, VRAMUsed: &empty}, {ID: "c", VRAMTotal: &small, VRAMUsed: &empty}}
	h.loaded = []core.Loaded{{Placement: engines.Placement{ModelID: "m", Shares: []engines.Share{{CardID: "a", MiB: 4900}}}}}
	if h.Reserve("x") == nil || h.Reserve("c") == nil {
		t.Error("a card has to be there and big enough")
	}
	if err := h.Reserve("b"); err != nil {
		t.Fatal(err)
	}
	if paint, _, cards, ok := h.FreeCards(); !ok || paint != "vulkan1" || cards[0] != "b" || !h.machine.Cards[1].Reserved {
		t.Errorf("%s %v %v", paint, cards, ok)
	}
	h.Painting("", nil)
	if p := engines.MakePlan(engines.Model{ID: "n", WeightsMiB: 13000, Layers: 10}, h.machine, nil, "b"); p.Verdict != engines.No || p.Reason != "card_reserved" {
		t.Errorf("models stay away from it: %+v", p)
	}
	if err := h.Reserve("a"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, ok := h.FreeCards(); ok {
		t.Error("the model is still on this card")
	}
	if b := h.blockers(); len(b) != 1 || b[0] != "m" {
		t.Errorf("%v", b)
	}
	h.machine.Cards[0].Lost = true
	if paint, _, _, ok := h.FreeCards(); !ok || paint != "vulkan1" {
		t.Error("without the card any other is good")
	}
	var kept string
	if err := s.DB.QueryRow("SELECT id FROM picture_card").Scan(&kept); err != nil || kept != "a" {
		t.Errorf("%q %v", kept, err)
	}
	if h.Reserve("") != nil || h.kept != "" {
		t.Error("it can be given back")
	}
}

// Between the choice of the cards and the picture nobody may load a model there.
func TestPictureCardsArePromised(t *testing.T) {
	total, idle := int64(8192), int64(5)
	h := &Host{devices: map[string]string{"a": "Vulkan0", "b": "Vulkan1"}, painter: "Maler", changed: make(chan struct{}, 1)}
	h.machine = hardware.Machine{RAMTotal: 16384, Cards: []hardware.Card{{ID: "a", VRAMTotal: &total, VRAMUsed: &idle}, {ID: "b", VRAMTotal: &total, VRAMUsed: &idle}}}
	x := engines.Model{ID: "x", WeightsMiB: 9000, ContextMiB: 500, Layers: 20}
	if p := engines.MakePlan(x, h.machine, nil, ""); p.Verdict == engines.No {
		t.Fatal(p.Reason)
	}
	if _, _, _, ok := h.FreeCards(); !ok {
		t.Fatal("no card")
	}
	if p := engines.MakePlan(x, h.machine, nil, ""); p.Verdict != engines.No {
		t.Errorf("%+v", p.Shares)
	}
	h.Painting("", nil)
	if p := engines.MakePlan(x, h.machine, nil, ""); p.Verdict == engines.No {
		t.Error("the memory is free again")
	}
}

func TestWithoutPicturesNoCardIsKept(t *testing.T) {
	total, idle := int64(8192), int64(5)
	h := &Host{devices: map[string]string{"a": "Vulkan0"}, kept: "a", changed: make(chan struct{}, 1)}
	h.machine = hardware.Machine{RAMTotal: 16384, Cards: []hardware.Card{{ID: "a", VRAMTotal: &total, VRAMUsed: &idle}}}
	small := engines.Model{ID: "x", WeightsMiB: 3000, ContextMiB: 500, Layers: 20}
	h.Pictures(false)
	if p := engines.MakePlan(small, h.machine, nil, ""); p.Verdict == engines.No || h.machine.Cards[0].Reserved || h.reserved() != nil {
		t.Error("models may use the card", p.Reason)
	}
	h.Pictures(true)
	if p := engines.MakePlan(small, h.machine, nil, ""); p.Verdict != engines.No || !h.machine.Cards[0].Reserved {
		t.Error("the choice comes back")
	}
}
