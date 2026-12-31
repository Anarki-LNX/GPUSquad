// Tests for the traffic light: a wrong "fits" would lead to failed starts.
package engines

import (
	"slices"
	"testing"

	"kiserver/internal/hardware"
)

func machine(cards int, ram int64) hardware.Machine {
	m := hardware.Machine{RAMTotal: ram}
	for i := range cards {
		v := int64(8192)
		m.Cards = append(m.Cards, hardware.Card{ID: string(rune('a' + i)), VRAMTotal: &v})
	}
	return m
}

var big = Model{ID: "big", WeightsMiB: 14960, ContextMiB: 2048, RAMMiB: 1024, Layers: 52}
var small = Model{ID: "small", WeightsMiB: 1915, ContextMiB: 512, RAMMiB: 512, Layers: 28}

func TestVerdicts(t *testing.T) {
	unknown := machine(2, 16384)
	unknown.Cards[1].VRAMTotal = nil
	lost := machine(3, 16384)
	lost.Cards[0].Lost = true
	for _, c := range []struct {
		name    string
		m       Model
		machine hardware.Machine
		want    Verdict
		reason  string
	}{
		{"five cards", big, machine(5, 16384), Good, "fits"},
		{"three cards", big, machine(3, 16384), Good, "fits"},
		{"one card is too small", big, machine(1, 16384), No, "vram_too_small"},
		{"lost card does not count", big, lost, No, "vram_too_small"},
		{"missing reading is unknown, not good", big, unknown, Unknown, "vram_unknown"},
		{"no card, enough RAM", small, machine(0, 16384), Tight, "cpu_only"},
		{"no card, little RAM", big, machine(0, 16384), No, "ram_too_small"},
		{"cards fit but RAM does not", big, machine(5, 2560), No, "ram_too_small"},
	} {
		if p := MakePlan(c.m, c.machine, nil, ""); p.Verdict != c.want || p.Reason != c.reason {
			t.Errorf("%s: got %s/%s, want %s/%s", c.name, p.Verdict, p.Reason, c.want, c.reason)
		}
	}
}

func TestSharesNeverExceedACard(t *testing.T) {
	m := machine(5, 16384)
	first := MakePlan(small, m, nil, "c")
	if first.Shares[0].CardID != "c" {
		t.Fatalf("must start on the chosen card, got %v", first.Shares)
	}
	p := MakePlan(big, m, []Placement{{ModelID: "small", Shares: first.Shares}}, "c")
	used := map[string]int64{}
	var sum int64
	for _, s := range append(p.Shares, first.Shares...) {
		used[s.CardID] += s.MiB
	}
	for _, s := range p.Shares {
		sum += s.MiB
	}
	for id, u := range used {
		if u > 8192-ReserveMiB {
			t.Errorf("card %s is overfull: %d MiB", id, u)
		}
	}
	if sum < big.WeightsMiB+big.ContextMiB {
		t.Errorf("only %d MiB placed", sum)
	}
	if len(p.Displaces) != 0 {
		t.Errorf("displaced %v although there was room", p.Displaces)
	}
}

func TestDisplacesOnlyWhenNeeded(t *testing.T) {
	m := machine(3, 16384)
	run := MakePlan(big, m, nil, "")
	other := big
	other.ID = "other"
	p := MakePlan(other, m, []Placement{{ModelID: "big", Shares: run.Shares}}, "")
	if len(p.Displaces) != 1 || p.Displaces[0] != "big" {
		t.Errorf("want big displaced, got %+v", p)
	}
}

func TestFreeCardsFirst(t *testing.T) {
	m := machine(5, 16384)
	cardsOf := func(p Plan) (ids string) {
		for _, s := range p.Shares {
			ids += s.CardID
		}
		return ids
	}
	first := MakePlan(big, m, nil, "")
	if got := cardsOf(first); got != "abc" {
		t.Fatalf("on empty cards in order, as few as possible: %s", got)
	}
	running := []Placement{{ModelID: "big", Shares: first.Shares}}
	if got := cardsOf(MakePlan(small, m, running, "")); got != "d" {
		t.Errorf("a small model belongs on a free card, not into the gaps: %s", got)
	}
	if got := cardsOf(MakePlan(small, m, running, "e")); got != "e" {
		t.Errorf("the chosen card wins: %s", got)
	}
	m.Cards[3].OtherMiB = 5000 // paints a picture
	if got := cardsOf(MakePlan(small, m, running, "")); got != "e" {
		t.Errorf("busy with something else: %s", got)
	}
	two := big
	two.ID, two.WeightsMiB = "two", 10000
	if got := cardsOf(MakePlan(two, machine(5, 16384), nil, "e")); got != "ae" {
		t.Errorf("start card and the next free one: %s", got)
	}
}

func TestIdleCardsAreEqual(t *testing.T) {
	m := machine(5, 16384)
	for i, used := range []int64{13, 5, 5, 0, 5} { // as measured on a real computer
		m.Cards[i].OtherMiB = used
	}
	if p := MakePlan(big, m, nil, ""); len(p.Shares) != 3 || p.Shares[0].CardID != "a" || p.Shares[2].CardID != "c" {
		t.Errorf("some megabytes must not change the order: %+v", p.Shares)
	}
}

func TestHelperIsNoModel(t *testing.T) {
	if p := MakePlan(Model{ID: "draft", WeightsMiB: 10, Helper: true}, machine(1, 8192), nil, ""); p.Verdict != No || p.Reason != "helper_only" {
		t.Errorf("%+v", p)
	}
}

func TestCardsThatAreAwayDoNotCount(t *testing.T) {
	m := machine(3, 16384)
	big16 := int64(16384)
	m.Cards = append(m.Cards, hardware.Card{ID: "net", VRAMTotal: &big16, Net: true, OtherMiB: 600})
	if p := MakePlan(big, m, nil, ""); len(p.Shares) != 2 || p.Shares[1].CardID != "net" {
		t.Errorf("the big card in the network helps: %+v", p.Shares)
	} else if p.Shares[1].MiB < 16384-600-ReserveMiB-DeskMiB-400 || p.Shares[1].MiB > 16384-600-ReserveMiB-DeskMiB {
		t.Errorf("the fast card must be filled first: %+v", p.Shares)
	}
	m.Cards[3].Away, m.Cards[3].VRAMTotal = true, nil
	if p := MakePlan(big, m, nil, ""); p.Verdict != Good || len(p.Shares) != 3 {
		t.Errorf("without it the others do it: %+v", p)
	}
}

// PC and laptop lend a card each: both are filled before the slow ones.
func TestTwoCardsInTheNetwork(t *testing.T) {
	m := machine(4, 16384)
	pc, laptop := int64(16368), int64(12227)
	m.Cards = append(m.Cards, hardware.Card{ID: "pc", VRAMTotal: &pc, Net: true, OtherMiB: 1400}, hardware.Card{ID: "laptop", VRAMTotal: &laptop, Net: true, OtherMiB: 180})
	p := MakePlan(Model{ID: "qwen", WeightsMiB: 22528, ContextMiB: 2900, RAMMiB: 11981, Layers: 41}, m, nil, "")
	share := map[string]int64{}
	for _, s := range p.Shares {
		share[s.CardID] = s.MiB
	}
	if share["pc"] < 12000 || share["laptop"] < 10000 || len(p.Shares) != 3 {
		t.Errorf("%s %+v", p.Verdict, p.Shares)
	}
}

// A model that fits on the cards in the network leaves the last step to a card
// of this computer, which gets exactly one part of layers plus one.
func TestLastStepStaysHere(t *testing.T) {
	m := machine(4, 16384)
	pc, laptop := int64(16368), int64(12227)
	m.Cards = append(m.Cards, hardware.Card{ID: "pc", VRAMTotal: &pc, Net: true, OtherMiB: 1400}, hardware.Card{ID: "laptop", VRAMTotal: &laptop, Net: true, OtherMiB: 180})
	qwen := Model{ID: "qwen", WeightsMiB: 22000, ContextMiB: 900, RAMMiB: 11981, Layers: 41}
	p := MakePlan(qwen, m, nil, "")
	var sum int64
	for _, s := range p.Shares {
		sum += s.MiB
	}
	if len(p.Shares) != 3 || p.Shares[0].CardID != "a" || sum != p.Shares[0].MiB*42 {
		t.Errorf("%s %+v", p.Verdict, p.Shares)
	}
	m.Cards[0].Reserved = true
	if p := MakePlan(qwen, m, nil, ""); len(p.Shares) != 3 || p.Shares[0].CardID != "b" {
		t.Errorf("the card for pictures stays free: %+v", p.Shares)
	}
	for i := range 4 {
		m.Cards[i].OtherMiB = 6000
	}
	if p := MakePlan(qwen, m, nil, ""); len(p.Shares) != 2 || p.Verdict == No {
		t.Errorf("without room it works as before: %s %+v", p.Verdict, p.Shares)
	}
}

// Inkling 2 Mini runs its 12 middle layers three times: 24 layers, 48 visits.
func TestLoopStaysOnOneCard(t *testing.T) {
	m := machine(4, 16384)
	pc, laptop := int64(16368), int64(12227)
	m.Cards = append(m.Cards, hardware.Card{ID: "pc", VRAMTotal: &pc, Net: true, OtherMiB: 1000}, hardware.Card{ID: "laptop", VRAMTotal: &laptop, Net: true, OtherMiB: 180})
	inkling := Model{ID: "i", WeightsMiB: 16344, LastMiB: 469, ContextMiB: 1050, RAMMiB: 1500, Layers: 24, LoopStart: 6, Visits: 48}
	p := MakePlan(inkling, m, nil, "")
	want := []Share{{"laptop", 6}, {"pc", 42}, {"a", 1}}
	if p.Verdict == No || !p.Last || len(p.Shares) != 3 || !slices.Equal(p.Order, want) {
		t.Fatalf("%s %+v, order %+v", p.Verdict, p.Shares, p.Order)
	}
	for _, s := range p.Shares {
		if s.CardID == "pc" && s.MiB > pc-1000-ReserveMiB-DeskMiB {
			t.Errorf("too much on the big card: %+v", p.Shares)
		}
	}
	m.Cards[4].OtherMiB = 1900 // somebody works there: still possible, but tight
	if p := MakePlan(inkling, m, nil, ""); p.Verdict != Tight || !slices.Equal(p.Order, want) {
		t.Errorf("%s %s %+v", p.Verdict, p.Reason, p.Order)
	}
	// No other card has room for the whole loop.
	m.Cards[4].Away = true
	if p := MakePlan(inkling, m, nil, ""); p.Verdict != No || p.Reason != "vram_too_small" {
		t.Errorf("%s %+v", p.Verdict, p.Order)
	}
	// A small one fits on one card completely.
	inkling.WeightsMiB, inkling.LastMiB = 3000, 100
	if p := MakePlan(inkling, machine(1, 16384), nil, ""); len(p.Shares) != 1 || len(p.Order) != 0 {
		t.Errorf("%s %+v %+v", p.Verdict, p.Shares, p.Order)
	}
}

// Layers of very different size: with an average the laptop got 11,940 MiB
// instead of its share, and the engine did not start.
func TestRealSizesOfLayers(t *testing.T) {
	nemo := []int64{99, 95, 45, 1146, 1240, 1327, 49, 1086, 1324, 1324, 1327, 45, 1302, 1324, 1255, 1327, 49, 1302, 1399, 1327, 1399, 45, 1302, 1327, 1255, 1159, 49, 1134, 1159, 1159, 1159, 49, 1134, 1111, 1111, 49, 1134, 1159, 95, 116}
	qwen := []int64{497, 537, 497, 492, 497, 497, 497, 492, 513, 513, 513, 508, 513, 513, 513, 508, 513, 513, 513, 508, 513, 513, 513, 508, 513, 513, 513, 508, 513, 513, 513, 508, 611, 611, 611, 606, 611, 611, 611, 606, 567}
	for _, c := range []struct {
		name         string
		sizes        []int64
		last         int64
		pc, laptop   int64 // in use there
		memory       int64 // of each layer
		cards        int
		onlyLastHere bool
	}{{"NemoChonk", nemo, 528, 850, 570, 10, 5, false}, {"Qwen4", qwen, 515, 1100, 200, 22, 3, true}} {
		m := machine(4, 32768)
		pc, laptop := int64(16368), int64(12227)
		m.Cards = append(m.Cards, hardware.Card{ID: "pc", VRAMTotal: &pc, Net: true, OtherMiB: c.pc}, hardware.Card{ID: "laptop", VRAMTotal: &laptop, Net: true, OtherMiB: c.laptop})
		layers := int64(len(c.sizes))
		x := Model{ID: c.name, Sizes: c.sizes, LastMiB: c.last, WeightsMiB: sum(c.sizes) + c.last, Layers: layers, ContextMiB: c.memory*layers + 300}
		for range c.sizes {
			x.Memory = append(x.Memory, c.memory)
		}
		p := MakePlan(x, m, nil, "")
		if p.Verdict != Good || len(p.Shares) != c.cards || p.Last != c.onlyLastHere {
			t.Errorf("%s: %s %s, last %v, %+v", c.name, p.Verdict, p.Reason, p.Last, p.Shares)
			continue
		}
		// What the engine does with this order, card after card.
		at := 0
		all := append(append([]int64{}, c.sizes...), c.last)
		for _, part := range p.Order {
			var on int64
			for range part.MiB {
				on += all[at]
				if at < len(c.sizes) {
					on += c.memory
				}
				at++
			}
			i := slices.IndexFunc(m.Cards, func(x hardware.Card) bool { return x.ID == part.CardID })
			if free := *m.Cards[i].VRAMTotal - m.Cards[i].OtherMiB - ReserveMiB; on > free {
				t.Errorf("%s: %d MiB on %s, only %d are free", c.name, on, part.CardID, free)
			}
			if j := slices.IndexFunc(p.Shares, func(x Share) bool { return x.CardID == part.CardID }); p.Shares[j].MiB != on {
				t.Errorf("%s: shown %d, real %d", c.name, p.Shares[j].MiB, on)
			}
		}
		if at != len(all) || m.Cards[slices.IndexFunc(m.Cards, func(x hardware.Card) bool { return x.ID == p.Order[len(p.Order)-1].CardID })].Net {
			t.Errorf("%s: %d of %d layers, %+v", c.name, at, len(all), p.Order)
		}
	}
}

func TestRealSizesOnFewCards(t *testing.T) {
	x := Model{ID: "x", Sizes: []int64{3000, 100, 3000, 100, 3000}, Memory: []int64{0, 0, 0, 0, 0}, LastMiB: 200, WeightsMiB: 9400, Layers: 5, ContextMiB: 300}
	if p := MakePlan(x, machine(4, 16384), nil, ""); len(p.Shares) != 2 || p.Last || p.Shares[0].MiB+p.Shares[1].MiB != 9400 {
		t.Errorf("%s %+v", p.Verdict, p.Shares)
	}
	if p := MakePlan(x, machine(1, 16384), nil, ""); p.Verdict != No || p.Reason != "vram_too_small" {
		t.Errorf("%s %+v", p.Verdict, p.Shares)
	}
	m := machine(2, 16384)
	m.Cards[1].Reserved = true
	if p := MakePlan(x, m, nil, ""); p.Reason != "card_reserved" {
		t.Errorf("%s %+v", p.Reason, p.Shares)
	}
}

// A small model is not spread, although a faster card in the network has room.
func TestSmallModelGetsOneCard(t *testing.T) {
	m := machine(4, 16384)
	pc := int64(16368)
	m.Cards = append(m.Cards, hardware.Card{ID: "pc", VRAMTotal: &pc, Net: true, OtherMiB: 900})
	x := Model{ID: "x", WeightsMiB: 1915, LastMiB: 200, ContextMiB: 500, RAMMiB: 500, Layers: 4, Sizes: []int64{400, 400, 400, 500}, Memory: []int64{50, 50, 50, 50}}
	for start, want := range map[string]string{"": "a", "c": "c", "pc": "pc"} {
		if p := MakePlan(x, m, nil, start); p.Verdict != Good || len(p.Shares) != 1 || p.Shares[0].CardID != want {
			t.Errorf("start %q: %s %+v", start, p.Verdict, p.Shares)
		}
	}
	x.WeightsMiB, x.Sizes = 9000, []int64{2200, 2200, 2200, 2200} // too large for a card here
	if p := MakePlan(x, m, nil, ""); len(p.Shares) != 1 || p.Shares[0].CardID != "pc" {
		t.Errorf("%+v", p.Shares)
	}
}

func TestMemoryOfOtherPrograms(t *testing.T) {
	m := machine(4, 16384)
	x := Model{ID: "x", WeightsMiB: 2000, ContextMiB: 500, RAMMiB: 12353, Layers: 28}
	m.RAMOther = 900 // the system itself
	if p := MakePlan(x, m, nil, ""); p.Verdict == No {
		t.Errorf("%s", p.Reason)
	}
	m.RAMOther = 5000
	if p := MakePlan(x, m, nil, ""); p.Reason != "ram_too_small" {
		t.Errorf("%s %s", p.Verdict, p.Reason)
	}
}

// A model may be kept off the cards of other computers.
func TestOnlyCardsOfThisComputer(t *testing.T) {
	m := machine(4, 16384)
	pc := int64(16368)
	m.Cards = append(m.Cards, hardware.Card{ID: "pc", VRAMTotal: &pc, Net: true})
	model := Model{ID: "m", WeightsMiB: 20000, ContextMiB: 1000, RAMMiB: 1000, Layers: 40, Here: true}
	p := MakePlan(model, m, nil, "")
	if p.Verdict == No || p.Last || len(p.Shares) < 3 || slices.ContainsFunc(p.Shares, func(s Share) bool { return s.CardID == "pc" }) {
		t.Errorf("%s %+v", p.Verdict, p.Shares)
	}
	if model.WeightsMiB = 40000; MakePlan(model, m, nil, "").Verdict != No {
		t.Error("too big for this computer alone")
	}
}
