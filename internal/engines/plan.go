// Package engines knows models and decides whether they fit on a machine.
// Plan is the single source of the traffic light: the UI only displays it.
package engines

import (
	"cmp"
	"slices"

	"kiserver/internal/hardware"
)

// ReserveMiB stays free on every card, the default target of llama.cpp (--fit-target).
const ReserveMiB = 1024

// DeskMiB stays free in addition on a card of another computer with a screen:
// what somebody opens there needs room at any moment.
const DeskMiB = 1024

// lastMiB must be free on the card that only does the last step of a model: the
// matrix for the vocabulary and room for computing with it.
const lastMiB = 2048

// computeMiB is taken on every card that takes part, for computing.
const computeMiB = 300

// screenMiB is what a card has in use at least when a screen hangs on it. Many
// laptops draw the screen with the graphics unit of the processor instead.
const screenMiB = 512

// SystemRAMMiB is kept free for the operating system and this program.
const SystemRAMMiB = 2048

// Model describes a model file and what it needs in memory.
type Model struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Quant      string `json:"quant"`
	License    string `json:"license"`
	WeightsMiB int64  `json:"weightsMiB"` // part that must be on the cards
	LastMiB    int64  `json:"-"`          // of that the matrix for the last step
	TableMiB   int64  `json:"tableMiB"`   // part that lies in the system memory, contained in RAMMiB
	ContextMiB int64  `json:"contextMiB"` // assumption for a normal context
	RAMMiB     int64  `json:"ramMiB"`     // system memory while running
	Layers     int64  `json:"layers"`
	Installed  bool   `json:"installed"`
	// Sizes are the weights of each layer in MiB, Memory what each one remembers
	// of the conversation. Without them every layer counts as an average one.
	Sizes  []int64 `json:"-"`
	Memory []int64 `json:"-"`
	// Some models run the layers from LoopStart on several times. All of these
	// must lie on one card, Visits counts every pass of every layer. 0: no loop.
	LoopStart int64 `json:"-"`
	Visits    int64 `json:"-"`
	// Ahead is how many tokens an extra layer guesses at once, 0: off.
	Ahead    int  `json:"ahead"`
	CanAhead bool `json:"canAhead"` // the file has such a layer
	// Here: only cards of this computer, although others would lend theirs.
	Here   bool `json:"here"`
	Helper bool `json:"-"` // only speeds up another model, cannot answer alone
}

// Verdict is the colour of the traffic light.
type Verdict string

// The four possible verdicts.
const (
	Good    Verdict = "good"
	Tight   Verdict = "tight"
	No      Verdict = "no"
	Unknown Verdict = "unknown"
)

// Share is the part of a model on one card.
type Share struct {
	CardID string `json:"cardId"`
	MiB    int64  `json:"miB"`
}

// Placement is a model that already occupies memory.
type Placement struct {
	ModelID string  `json:"modelId"`
	RAMMiB  int64   `json:"-"`
	Shares  []Share `json:"shares"`
}

// Plan says how a model would be placed and which running models would have to go.
type Plan struct {
	ModelID   string   `json:"modelId"`
	StartCard string   `json:"startCard"`
	Verdict   Verdict  `json:"verdict"`
	Reason    string   `json:"reason"` // key of an explanation in the language files
	Shares    []Share  `json:"shares"`
	Displaces []string `json:"displaces"`
	// Last: all layers are on cards of other computers, one card here only does the last step.
	Last bool `json:"-"`
	// Squeezed: it only fits without the room kept for the desk, see DeskMiB.
	Squeezed bool `json:"-"`
	// Order is how the engine has to fill the cards, with the number of layers
	// instead of memory. Empty when the sizes of the layers are not known.
	Order []Share `json:"-"`
}

// MakePlan places model m on machine, beginning with card startCard. Without one
// it begins with the emptiest card, so that a small model does not fill the
// gaps beside a big one while other cards are idle. It prefers free memory and only suggests
// displacing running models when there is no other way.
func MakePlan(m Model, machine hardware.Machine, running []Placement, startCard string) Plan {
	p := Plan{ModelID: m.ID, StartCard: startCard, Shares: []Share{}, Displaces: []string{}}
	if m.Helper {
		p.Verdict, p.Reason = No, "helper_only"
		return p
	}
	var others []Placement
	for _, r := range running {
		if r.ModelID == m.ID {
			p.Verdict, p.Reason, p.Shares = Good, "already_loaded", r.Shares
			return p
		}
		others = append(others, r)
	}

	cards := workingCards(machine.Cards)
	if m.Here {
		cards = slices.DeleteFunc(cards, func(c hardware.Card) bool { return c.Net })
	}
	for _, c := range cards {
		if c.VRAMTotal == nil {
			p.Verdict, p.Reason = Unknown, "vram_unknown"
			return p
		}
	}

	fit, squeezed := place, false
	var exact func(m Model, machine hardware.Machine, cards []hardware.Card, running []Placement, start string, desk int64) (shares, engine []Share, spare int64, last bool, reason string)
	switch {
	case m.Visits > 0:
		exact = placeLoop
	case int64(len(m.Sizes)) == m.Layers && m.Layers > 0:
		exact = placeLayers
	}
	if exact != nil {
		fit = func(m Model, machine hardware.Machine, cards []hardware.Card, running []Placement, start string) ([]Share, int64, bool, string) {
			shares, order, spare, last, reason := exact(m, machine, cards, running, start, DeskMiB)
			if squeezed = reason == "vram_too_small"; squeezed { // rather little room for the desk than not at all
				shares, order, spare, last, reason = exact(m, machine, cards, running, start, 0)
			}
			p.Order = order
			return shares, spare, last, reason
		}
	}
	// Try with everything that runs, then give up the oldest models one by one.
	for drop := 0; drop <= len(others); drop++ {
		remaining := others[drop:]
		// What fits on one card gets only one: every further card costs time for
		// each token and is missing for something else.
		if card, spare, ok := single(m, machine, cards, remaining, startCard); ok {
			p.Shares, p.Order, p.Squeezed = []Share{{card, m.WeightsMiB + m.ContextMiB}}, nil, false
			for _, o := range others[:drop] {
				p.Displaces = append(p.Displaces, o.ModelID)
			}
			p.Verdict, p.Reason = Good, "fits"
			if spare*100 < (m.WeightsMiB+m.ContextMiB)*15 {
				p.Verdict, p.Reason = Tight, "little_room"
			}
			return p
		}
		if shares, spare, last, reason := fit(m, machine, cards, remaining, startCard); reason == "" {
			p.Shares, p.Last, p.Squeezed = shares, last, squeezed
			for _, o := range others[:drop] {
				p.Displaces = append(p.Displaces, o.ModelID)
			}
			p.Verdict, p.Reason = Good, "fits"
			if squeezed || spare*100 < (m.WeightsMiB+m.ContextMiB)*15 {
				p.Verdict, p.Reason = Tight, "little_room"
			}
			if len(cards) == 0 {
				p.Verdict, p.Reason = Tight, "cpu_only"
			}
			return p
		} else {
			p.Reason = reason
		}
	}
	p.Verdict = No
	return p
}

// single finds one card for the whole model: the start card, otherwise one of
// this computer, otherwise one of another. It returns the free memory left on
// all cards.
func single(m Model, machine hardware.Machine, cards []hardware.Card, running []Placement, start string) (card string, spare int64, ok bool) {
	used, ramFree := taken(m, machine, cards, running)
	if len(cards) == 0 || ramFree < 0 {
		return "", 0, false
	}
	free, order := rooms(cards, used, start, DeskMiB)
	need := m.WeightsMiB + m.ContextMiB
	best := -1
	for _, i := range order {
		room := usable(cards[i], free[i])
		spare += room
		if room < need {
			continue
		}
		if best < 0 || cards[best].ID != start && cards[best].Net && !cards[i].Net {
			best = i
		}
	}
	if best < 0 {
		return "", 0, false
	}
	return cards[best].ID, spare - need, true
}

// place tries to distribute the model over as few cards as possible: the start
// card first, then always the one with most room. It returns
// the free memory left on all cards afterwards, or the key of the reason why not.
func place(m Model, machine hardware.Machine, cards []hardware.Card, running []Placement, start string) ([]Share, int64, bool, string) {
	need := m.WeightsMiB + m.ContextMiB
	used, ramFree := taken(m, machine, cards, running)
	if ramFree < 0 {
		return nil, 0, false, "ram_too_small"
	}
	if len(cards) == 0 {
		return []Share{}, ramFree, false, ""
	}

	layers := max(m.Layers, 1)
	perLayer := (need + layers - 1) / layers
	free, order := rooms(cards, used, start, DeskMiB)
	var total, kept int64 // kept: layers that would fit on the card for pictures
	for i, c := range cards {
		if c.Reserved {
			kept += free[i] / perLayer
			free[i] = 0
		}
		total += free[i]
	}
	var chosen []int
	var capacity int64
	if shares := withLastStep(cards, free, order, layers, need-m.LastMiB); shares != nil {
		return shares, total - need, true, ""
	}
	for _, i := range order {
		if fit := free[i] / perLayer; fit > 0 {
			chosen = append(chosen, i)
			capacity += fit
		}
		if capacity >= layers {
			break
		}
	}
	if capacity < layers && capacity+kept >= layers {
		return nil, 0, false, "card_reserved"
	}
	if capacity < layers {
		return nil, 0, false, "vram_too_small"
	}
	slices.Sort(chosen) // the cables then do not cross
	count := make([]int64, len(cards))
	for left := layers; left > 0; left-- {
		// Give the next layer to the card with most room. A card of another
		// computer is only there because it is fast, so it is filled first.
		best := slices.IndexFunc(chosen, func(i int) bool { return cards[i].Net && (count[i]+1)*perLayer <= free[i] })
		if best >= 0 {
			count[chosen[best]]++
			continue
		}
		for _, i := range chosen {
			if best < 0 || free[i]-count[i]*perLayer > free[best]-count[best]*perLayer {
				best = i
			}
		}
		count[best]++
	}
	shares := []Share{}
	for _, i := range chosen {
		if count[i] > 0 {
			shares = append(shares, Share{cards[i].ID, count[i] * perLayer})
		}
	}
	return shares, total - need, false, ""
}

// rooms returns the free memory of each card, and the cards in the order in which
// they are filled: the start card, then those with most room. desk stays free on
// a card with a screen.
func rooms(cards []hardware.Card, used map[string]int64, start string, desk int64) (free []int64, order []int) {
	free, order = make([]int64, len(cards)), make([]int, len(cards))
	for i, c := range cards {
		free[i] = *c.VRAMTotal - ReserveMiB - max(c.OtherMiB, c.Promised) - used[c.ID]
		if c.Net && c.OtherMiB >= screenMiB {
			free[i] -= desk
		}
		free[i], order[i] = max(free[i], 0), i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if start != "" && (cards[a].ID == start) != (cards[b].ID == start) {
			if cards[a].ID == start {
				return -1
			}
			return 1
		}
		return cmp.Compare(roughly(usable(cards[b], free[b])), roughly(usable(cards[a], free[a])))
	})
	return free, order
}

func usable(c hardware.Card, free int64) int64 {
	if c.Reserved {
		return 0
	}
	return free
}

// placeLoop places a model that runs some layers several times. The engine keeps
// the memory of each pass where the pass is counted, but computes where the
// weights are. On two cards that memory would travel for every word: Inkling 2
// Mini then wrote 1.7 tokens per second. So everything from the loop on stays on
// one card, only the layers before it and the last step may lie elsewhere.
func placeLoop(m Model, machine hardware.Machine, cards []hardware.Card, running []Placement, start string, desk int64) (shares, engine []Share, spare int64, alone bool, reason string) {
	used, ramFree := taken(m, machine, cards, running)
	if ramFree < 0 {
		return nil, nil, 0, false, "ram_too_small"
	}
	if len(cards) == 0 {
		return []Share{}, nil, ramFree, false, ""
	}
	free, order := rooms(cards, used, start, desk)
	size := func(from, to, visits int64) int64 {
		weights := (m.WeightsMiB - m.LastMiB) * (to - from) / m.Layers
		if int64(len(m.Sizes)) == m.Layers {
			weights = sum(m.Sizes[from:to])
		}
		return weights + m.ContextMiB*visits/m.Visits + 1
	}
	before, rest := size(0, m.LoopStart, m.LoopStart), size(m.LoopStart, m.Layers, m.Visits-m.LoopStart)
	pick := func(need int64, good func(i int) bool) int {
		k := slices.IndexFunc(order, func(i int) bool { return !cards[i].Reserved && free[i] >= need && good(i) })
		if k < 0 {
			return -1
		}
		free[order[k]] -= need
		return order[k]
	}
	// The cards in the network are the fast ones.
	either := func(need int64) int {
		if i := pick(need, func(i int) bool { return cards[i].Net }); i >= 0 {
			return i
		}
		return pick(need, func(int) bool { return true })
	}
	main := either(rest + m.LastMiB)
	if main < 0 {
		return nil, nil, 0, false, "vram_too_small"
	}
	last := main
	if cards[main].Net {
		if i := pick(lastMiB, func(i int) bool { return !cards[i].Net }); i >= 0 {
			last = i
			free[main] += m.LastMiB
		}
	}
	first := pick(before, func(i int) bool { return i == main })
	if first < 0 {
		first = either(before)
	}
	if first < 0 {
		return nil, nil, 0, false, "vram_too_small"
	}
	on := make([]int64, len(cards))
	on[first] += before
	on[main] += rest
	on[last] += max(m.LastMiB, 1)
	for i, c := range cards {
		if on[i] > 0 {
			shares = append(shares, Share{c.ID, on[i]})
		}
		spare += usable(c, free[i])
	}
	engine = give(engine, cards[first].ID, m.LoopStart)
	engine = give(engine, cards[main].ID, m.Visits-m.LoopStart)
	engine = give(engine, cards[last].ID, 1)
	return shares, engine, spare, last != main, ""
}

// give adds layers for a card at the end of the order of the engine.
func give(engine []Share, card string, layers int64) []Share {
	if n := len(engine); n > 0 && engine[n-1].CardID == card {
		engine[n-1].MiB += layers
		return engine
	}
	return append(engine, Share{card, layers})
}

func sum(list []int64) (all int64) {
	for _, x := range list {
		all += x
	}
	return all
}

// taken returns what running models use on each card, and the system memory that
// is left when m runs too.
func taken(m Model, machine hardware.Machine, cards []hardware.Card, running []Placement) (map[string]int64, int64) {
	// Other programs count as they are now, but the system never with less than usual.
	used, ramFree := map[string]int64{}, machine.RAMTotal-max(SystemRAMMiB, machine.RAMOther+SystemRAMMiB/2)-m.RAMMiB
	for _, r := range running {
		ramFree -= r.RAMMiB
		for _, s := range r.Shares {
			used[s.CardID] += s.MiB
		}
	}
	if len(cards) == 0 {
		ramFree -= m.WeightsMiB + m.ContextMiB
	}
	return used, ramFree
}

// placeLayers uses the real size of every layer. They can differ a lot, in
// NemoChonk from 45 to 1,399 MiB, so an average fills one card too much. The
// engine fills the cards one after the other and is told how many layers each
// one gets, so what is planned here is what it does.
func placeLayers(m Model, machine hardware.Machine, cards []hardware.Card, running []Placement, start string, desk int64) (shares, engine []Share, spare int64, last bool, reason string) {
	used, ramFree := taken(m, machine, cards, running)
	if ramFree < 0 {
		return nil, nil, 0, false, "ram_too_small"
	}
	if len(cards) == 0 {
		return []Share{}, nil, ramFree, false, ""
	}
	free, order := rooms(cards, used, start, desk)
	try := func(reserved bool) []Share {
		var far, near []int
		for _, i := range order {
			switch {
			case cards[i].Reserved && !reserved || free[i] == 0:
			case cards[i].Net:
				far = append(far, i)
			default:
				near = append(near, i)
			}
		}
		// Best is everything on the fast cards of other computers and only the
		// last step here, see lastMiB.
		if k := slices.IndexFunc(near, func(i int) bool { return free[i] >= lastMiB }); k >= 0 && len(far) > 0 {
			if found := m.fill(cards, free, far, near[k:k+1], 0); found != nil && found[len(found)-1].MiB == 1 {
				last = true
				return found
			}
		}
		// Otherwise as few cards as possible, in the order of rooms.
		for n := 1; n <= len(order); n++ {
			far, near = nil, nil
			for _, i := range order[:n] {
				if cards[i].Reserved && !reserved || free[i] == 0 {
					continue
				}
				if cards[i].Net {
					far = append(far, i)
				} else {
					near = append(near, i)
				}
			}
			slices.Sort(near) // the cables then do not cross
			// The cards of this computer are equally slow, so they share evenly.
			for slack := int64(4096); slack >= 0; slack -= 128 {
				if found := m.fill(cards, free, far, near, slack); found != nil {
					return found
				}
			}
		}
		return nil
	}
	if engine = try(false); engine == nil {
		if try(true) != nil {
			return nil, nil, 0, false, "card_reserved"
		}
		return nil, nil, 0, false, "vram_too_small"
	}
	on := map[string]int64{}
	layer := int64(0)
	for _, part := range engine {
		for range part.MiB {
			on[part.CardID] += m.cost(layer)
			layer++
		}
	}
	for i, c := range cards {
		if on[c.ID] > 0 {
			shares = append(shares, Share{c.ID, on[c.ID]})
		}
		spare += usable(c, free[i]) - on[c.ID]
	}
	return shares, engine, spare, last, ""
}

// cost is the memory for a layer, the one after the last stands for the last step.
func (m Model) cost(layer int64) int64 {
	if layer >= m.Layers {
		return max(m.WeightsMiB-sum(m.Sizes), m.LastMiB, 1) // with small parts that belong to no layer
	}
	if layer < int64(len(m.Memory)) {
		return m.Sizes[layer] + m.Memory[layer]
	}
	return m.Sizes[layer] + m.ContextMiB/m.Layers
}

// fill gives layers to the cards one after the other, far ones first, and the
// last step to a near one if there is any. slack stays free on the near ones. It
// returns how many layers each card gets, nil: they do not fit.
func (m Model) fill(cards []hardware.Card, free []int64, far, near []int, slack int64) (engine []Share) {
	devices := slices.Concat(far, near)
	at, left := -1, int64(0)
	next := func() bool {
		if at++; at >= len(devices) {
			return false
		}
		left = free[devices[at]] - computeMiB
		if at >= len(far) {
			left -= slack
		}
		return true
	}
	for layer := range m.Layers + 1 {
		if layer == m.Layers && len(near) > 0 {
			for at < len(far) {
				next()
			}
		}
		for at < 0 || left < m.cost(layer) {
			if !next() {
				return nil
			}
		}
		left -= m.cost(layer)
		engine = give(engine, cards[devices[at]].ID, 1)
	}
	return engine
}

// withLastStep puts all layers on cards of other computers and only the last
// step on one of this computer, or returns nil when that is not possible. The
// last card returns a number for every word of the vocabulary, about 1 MB per
// token. Over the network that takes as long as the computing. The share of the
// last step is as large as that of one layer, which is how the engine counts.
func withLastStep(cards []hardware.Card, free []int64, order []int, layers, need int64) []Share {
	perLayer := (need + layers - 1) / layers
	count := make([]int64, len(cards))
	last, left := -1, layers
	for _, i := range order {
		if cards[i].Net {
			count[i] = min(free[i]/perLayer, left)
			left -= count[i]
		} else if last < 0 && free[i] >= lastMiB {
			last, count[i] = i, 1
		}
	}
	if last < 0 || left > 0 {
		return nil
	}
	shares := []Share{}
	for i, c := range cards {
		if count[i] > 0 {
			shares = append(shares, Share{c.ID, count[i] * perLayer})
		}
	}
	return shares
}

// roughly ignores small differences: an idle card also uses some megabytes, on
// each card a few more or less. That must not decide the order.
func roughly(miB int64) int64 { return (miB + 256) / 512 }

// workingCards leaves out cards that have failed or cannot be reached.
func workingCards(all []hardware.Card) []hardware.Card {
	return slices.DeleteFunc(slices.Clone(all), func(c hardware.Card) bool { return c.Lost || c.Away })
}
