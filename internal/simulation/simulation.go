// Package simulation invents machines, readings and loading times, so that the
// UI can be built and tested without graphics cards. Nothing here is measured.
package simulation

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/engines"
	"kiserver/internal/events"
	"kiserver/internal/fans"
	"kiserver/internal/hardware"
)

// loadMiBPerSecond is about ten times faster than a real mining board, so that
// nobody has to wait minutes while trying out the prototype.
const loadMiBPerSecond = 4000

// answerTime is how long a simulated test request keeps the cards busy.
const answerTime = 15 * time.Second

// Scenarios lists the machines that can be simulated.
var Scenarios = []string{"none", "one", "five", "six", "eight", "lost", "net"}

// Models is the catalogue of the prototype. File sizes are real (Hugging Face,
// 29.12.2026), context and RAM are assumptions.
var Models = []engines.Model{
	{ID: "muse", Name: "Muse Glimmer 1.5 30B", Quant: "UD-Q4_K_XL", License: "Apache-2.0", WeightsMiB: 14960, ContextMiB: 2048, RAMMiB: 1024, Layers: 52, Installed: true},
	{ID: "gemma", Name: "Gemma 4 26B-A4B", Quant: "UD-Q6_K_XL", License: "Apache-2.0", WeightsMiB: 22220, ContextMiB: 1536, RAMMiB: 1024, Layers: 30, Installed: true},
	{ID: "qwen", Name: "Qwen4 35B-A3B", Quant: "UD-Q4_K_M", License: "Apache-2.0", WeightsMiB: 22528, TableMiB: 10957, ContextMiB: 1536, RAMMiB: 11981, Layers: 40, Installed: true},
	{ID: "llama", Name: "Llama 3.2 3B", Quant: "Q4_K_M", License: "Llama 3.2", WeightsMiB: 1915, ContextMiB: 512, RAMMiB: 512, Layers: 28, Installed: true},
}

var speed = map[string]float64{"muse": 7, "gemma": 22, "qwen": 20, "llama": 60}

// Sim is one simulated machine. Use New.
type Sim struct {
	hub       events.Hub
	mu        sync.Mutex
	now       func() time.Time
	s         core.State
	temp      map[string]float64
	busyUntil map[string]time.Time
	last      time.Time
	lastJob   int
	painter   string
	kept      string         // card for pictures while they are switched off
	guest     *engines.Share // what a module has on a card
}

// New starts with the given scenario. now is replaceable for tests.
func New(scenario string, now func() time.Time) (*Sim, error) {
	sim := &Sim{now: now, last: now(), busyUntil: map[string]time.Time{}}
	return sim, sim.SetScenario(scenario)
}

// SetScenario replaces the machine and forgets everything that was loaded.
func (sim *Sim) SetScenario(id string) error {
	count, ok := map[string]int{"none": 0, "one": 1, "five": 5, "six": 6, "eight": 8, "lost": 6, "net": 5}[id]
	if !ok {
		return core.ErrNotFound
	}
	sim.mu.Lock()
	defer sim.mu.Unlock()
	m := hardware.Machine{ID: "sim", Name: "Simulation", CPUName: "Simulierter Prozessor", RAMTotal: 15930, Cards: []hardware.Card{}}
	sim.temp = map[string]float64{}
	for i := range count {
		total := int64(8192)
		c := hardware.Card{ID: "gpu" + string(rune('1'+i)), Name: "RX 570", VRAMTotal: &total, Link: "PCIe 2.0 x1", FanSet: true}
		if id == "lost" && i == 3 {
			c.Lost, c.VRAMTotal = true, nil
		}
		if id == "net" && i == count-1 {
			*c.VRAMTotal = 16384
			c.Name, c.Link, c.Net, c.Place = "RX 7800 XT", "", true, "PC"
		}
		m.Cards = append(m.Cards, c)
		sim.temp[c.ID] = 24 + float64(i%3)
	}
	clear(sim.busyUntil)
	sim.guest = nil
	sim.s = core.State{Source: "simulation", Scenario: id, Scenarios: Scenarios, Machine: m, Models: Models, Loaded: []core.Loaded{}, Jobs: []core.Job{}, Net: []core.NetMachine{}}
	if id == "net" {
		sim.s.Net = append(sim.s.Net, core.NetMachine{ID: 1, Name: "PC", Address: "192.168.1.50:50052", Online: true, Cards: []string{"RX 7800 XT"}})
	}
	sim.refresh()
	return nil
}

// Load starts loading a model. If running models have to go, confirm must be
// true; the UI asks first and names them.
func (sim *Sim) Load(modelID, startCard string, confirm bool, _ core.Who) error {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	i := slices.IndexFunc(Models, func(m engines.Model) bool { return m.ID == modelID })
	if i < 0 {
		return core.ErrNotFound
	}
	if len(sim.s.Jobs) > 0 {
		return core.ErrBusy
	}
	p := engines.MakePlan(Models[i], sim.s.Machine, core.Placements(sim.s.Loaded), startCard)
	switch {
	case p.Reason == "already_loaded":
		return core.ErrAlreadyLoaded
	case p.Verdict == engines.No || p.Verdict == engines.Unknown:
		return core.ErrDoesNotFit
	case len(p.Displaces) > 0 && !confirm:
		return core.ErrNeedsConfirm
	}
	sim.s.Loaded = slices.DeleteFunc(sim.s.Loaded, func(l core.Loaded) bool { return slices.Contains(p.Displaces, l.ModelID) })
	sim.lastJob++
	sim.s.Jobs = []core.Job{{ID: sim.lastJob, Kind: "load", ModelID: modelID, Title: Models[i].Name, Total: Models[i].WeightsMiB, Unit: "MiB", Shares: p.Shares}}
	sim.refresh()
	return nil
}

// CancelJob stops loading. The memory is free again afterwards.
func (sim *Sim) CancelJob(id int, _ core.Who) error {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	if len(sim.s.Jobs) == 0 || sim.s.Jobs[0].ID != id {
		return core.ErrNotFound
	}
	sim.s.Jobs = []core.Job{}
	sim.refresh()
	return nil
}

// Unload removes a model from memory.
func (sim *Sim) Unload(modelID string, _ core.Who) error {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	n := len(sim.s.Loaded)
	sim.s.Loaded = slices.DeleteFunc(sim.s.Loaded, func(l core.Loaded) bool { return l.ModelID == modelID })
	if len(sim.s.Loaded) == n {
		return core.ErrNotLoaded
	}
	sim.refresh()
	return nil
}

// Ask simulates a request: the cards of the model work for a while.
func (sim *Sim) Ask(modelID string) error {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	for i := range sim.s.Loaded {
		if sim.s.Loaded[i].ModelID == modelID {
			sim.busyUntil[modelID] = sim.now().Add(answerTime)
			sim.refresh()
			return nil
		}
	}
	return core.ErrNotLoaded
}

// Tick advances time and publishes the new readings.
func (sim *Sim) Tick() {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	if len(sim.s.Jobs) > 0 {
		j := &sim.s.Jobs[0]
		j.Done += int64(sim.now().Sub(sim.last).Seconds() * loadMiBPerSecond)
		if j.Done >= j.Total {
			m := sim.model(j.ModelID)
			sim.s.Loaded = append(sim.s.Loaded, core.Loaded{Placement: engines.Placement{ModelID: j.ModelID, RAMMiB: m.RAMMiB, Shares: j.Shares}})
			sim.s.Jobs = []core.Job{}
		}
	}
	sim.refresh()
}

// JSON returns the complete state.
func (sim *Sim) JSON() []byte {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	return sim.encode()
}

// Events returns the stream of states.
func (sim *Sim) Events() *events.Hub { return &sim.hub }

// Run ticks until ctx ends: calm when idle, faster while loading.
func (sim *Sim) Run(ctx context.Context) {
	for ctx.Err() == nil {
		sim.mu.Lock()
		pause := time.Second
		if len(sim.s.Jobs) > 0 {
			pause = 200 * time.Millisecond
		}
		sim.mu.Unlock()
		time.Sleep(pause)
		sim.Tick()
	}
}

func (sim *Sim) model(id string) engines.Model {
	i := slices.IndexFunc(Models, func(m engines.Model) bool { return m.ID == id })
	return Models[i]
}

// refresh recomputes readings and plans and publishes them. Call it locked.
func (sim *Sim) refresh() {
	now := sim.now()
	dt := now.Sub(sim.last).Seconds()
	sim.last = now
	used, load := map[string]int64{}, map[string]float64{}
	sim.s.Machine.RAMUsed = 700
	for i := range sim.s.Loaded {
		l := &sim.s.Loaded[i]
		sim.s.Machine.RAMUsed += l.RAMMiB
		l.TokensPerSecond = nil
		busy := now.Before(sim.busyUntil[l.ModelID])
		l.Working = busy
		if busy {
			v := speed[l.ModelID] + 0.3*math.Sin(float64(now.UnixMilli())/900)
			l.TokensPerSecond = &v
		}
		for _, s := range l.Shares {
			used[s.CardID] += s.MiB
			if busy { // the cards of one model work one after the other
				load[s.CardID] += 96 / float64(len(l.Shares))
			}
		}
	}
	for _, j := range sim.s.Jobs {
		done := j.Done
		for _, s := range j.Shares { // cards fill one after the other
			part := min(done, s.MiB)
			used[s.CardID] += part
			done -= part
			if part > 0 && part < s.MiB {
				load[s.CardID] += 12
			}
		}
	}
	if sim.s.Paint != nil {
		for _, s := range sim.s.Paint.Shares {
			used[s.CardID] += s.MiB
			load[s.CardID] += 97
		}
	}
	if sim.guest != nil {
		used[sim.guest.CardID] += sim.guest.MiB
	}
	cpu := 3.0
	for _, l := range sim.s.Loaded {
		if l.TokensPerSecond != nil {
			cpu += 9
		}
	}
	if len(sim.s.Jobs) > 0 {
		cpu += 22
	}
	sim.s.Machine.CPUPct = &cpu
	// New slice and new pointers: earlier states may still be in use elsewhere.
	cards := slices.Clone(sim.s.Machine.Cards)
	for i := range cards {
		c := &cards[i]
		if c.Lost {
			continue
		}
		l := min(load[c.ID], 100)
		target := 24 + float64(i%3) + l*0.42
		sim.temp[c.ID] += (target - sim.temp[c.ID]) * (1 - math.Exp(-dt/12))
		u, t, p := used[c.ID]+5, math.Round(sim.temp[c.ID]), math.Round(6+l*1.1)
		v, rpm := 0.75+l*0.0035, math.Round(900+max(sim.temp[c.ID]-25, 0)*42)
		rpm = max(rpm, float64(c.FanMin)*26)
		c.VoltageV, c.FanRPM = &v, &rpm
		l = math.Round(l)
		c.VRAMUsed, c.TempC, c.PowerW, c.LoadPct = &u, &t, &p, &l
	}
	sim.s.Machine.Cards = cards

	sim.s.Painter = nil
	if sim.painter != "" {
		_, _, free, _ := sim.freeCards()
		sim.s.Painter = &core.Painter{Name: sim.painter, NeedMiB: 7400, Cards: append([]string{}, free...), Blockers: []string{}}
		for _, c := range sim.s.Machine.Cards {
			if c.Reserved {
				sim.s.Painter.Reserved = c.ID
			}
		}
		for _, l := range sim.s.Loaded {
			if kept := sim.s.Painter.Reserved; kept == "" || slices.ContainsFunc(l.Shares, func(s engines.Share) bool { return s.CardID == kept }) {
				sim.s.Painter.Blockers = append(sim.s.Painter.Blockers, l.ModelID)
			}
		}
	}
	sim.s.Plans = core.AllPlans(Models, sim.s.Machine, sim.s.Loaded, sim.s.Jobs)
	sim.hub.Publish("state", sim.encode())
}

func (sim *Sim) encode() []byte {
	b, err := json.Marshal(sim.s)
	if err != nil {
		panic(err) // only plain values, cannot fail
	}
	return b
}

// FreeCards names the last card without a model for painting.
func (sim *Sim) FreeCards() (paint, read string, cards []string, ok bool) {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	return sim.freeCards()
}

// Lend gives a module the last card without a model.
func (sim *Sim) Lend(g core.Guest) (string, error) {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	_, _, cards, ok := sim.freeCards()
	if !ok {
		return "", core.ErrNoCard
	}
	sim.guest = &engines.Share{CardID: cards[0], MiB: g.VRAMMiB}
	i := slices.IndexFunc(sim.s.Machine.Cards, func(c hardware.Card) bool { return c.ID == cards[0] })
	sim.refresh()
	return "Vulkan" + strconv.Itoa(i), nil
}

// GiveBack makes the card free again.
func (sim *Sim) GiveBack() {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	sim.guest = nil
	sim.refresh()
}

// SetFan chooses the least speed of the fans of a card.
func (sim *Sim) SetFan(_ context.Context, card string, percent int) error {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	cards := slices.Clone(sim.s.Machine.Cards)
	i := slices.IndexFunc(cards, func(c hardware.Card) bool { return c.ID == card && c.FanSet })
	if i < 0 || !slices.Contains(fans.Steps, percent) {
		return core.ErrBadRequest
	}
	cards[i].FanMin = percent
	sim.s.Machine.Cards = cards
	sim.refresh()
	return nil
}

// Reserve keeps a card for pictures, empty: none.
func (sim *Sim) Reserve(card string) error {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	cards := slices.Clone(sim.s.Machine.Cards)
	if card != "" && !slices.ContainsFunc(cards, func(c hardware.Card) bool { return c.ID == card && !c.Lost }) {
		return core.ErrNotFound
	}
	for i := range cards {
		cards[i].Reserved = cards[i].ID == card
	}
	sim.s.Machine.Cards = cards
	sim.refresh()
	return nil
}

func (sim *Sim) freeCards() (paint, read string, cards []string, ok bool) {
	kept := slices.ContainsFunc(sim.s.Machine.Cards, func(c hardware.Card) bool { return c.Reserved })
	for i := len(sim.s.Machine.Cards) - 1; i >= 0; i-- {
		if c := sim.s.Machine.Cards[i]; !c.Lost && !c.Net && c.VRAMUsed != nil && c.Reserved == kept && *c.VRAMUsed < 700 {
			device := "vulkan" + strconv.Itoa(i)
			return device, device, []string{c.ID}, true
		}
	}
	return "", "", nil, false
}

// Pictures says whether there are any at all. Without them no card is kept.
func (sim *Sim) Pictures(on bool) {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	cards := slices.Clone(sim.s.Machine.Cards)
	for i := range cards {
		if !on && cards[i].Reserved {
			sim.kept = cards[i].ID
		}
		cards[i].Reserved = on && (cards[i].Reserved || cards[i].ID == sim.kept)
	}
	if on {
		sim.kept = ""
	}
	sim.s.Machine.Cards = cards
	sim.refresh()
}

// Painter says which model is there for pictures, empty: none.
func (sim *Sim) Painter(name string) {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	sim.painter = name
	sim.refresh()
}

// Painting shows which model paints on which cards, none: finished.
func (sim *Sim) Painting(name string, cards []string) {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	sim.s.Paint, sim.s.Painting = nil, cards
	if len(cards) > 0 {
		sim.s.Paint = &core.Paint{Name: name}
		for _, id := range cards {
			sim.s.Paint.Shares = append(sim.s.Paint.Shares, engines.Share{CardID: id, MiB: 5000})
		}
	}
	sim.refresh()
}

// Painted shows how far the picture is.
func (sim *Sim) Painted(step, steps int) {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	if sim.s.Paint != nil {
		sim.s.Paint.Step, sim.s.Paint.Steps = step, steps
	}
	sim.refresh()
}

// Chat streams a text that says clearly that nobody has thought about it.
func (sim *Sim) Chat(ctx context.Context, modelID string, _ []core.Message, _ bool, _ func(int), out func(kind, text string)) (float64, error) {
	if err := sim.Ask(modelID); err != nil {
		return 0, err
	}
	const answer = "Das ist eine simulierte Antwort. Kein Modell hat sie geschrieben. Sie zeigt nur, wie der Text nach und nach erscheint, auch mit einem Beispiel:\n\n```bash\necho hallo\n```\n"
	for i, word := range strings.SplitAfter(answer, " ") {
		if i == 0 {
			out("thinking", "Simuliertes Nachdenken.")
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(60 * time.Millisecond):
			out("text", word)
		}
	}
	return speed[modelID], nil
}
