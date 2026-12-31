// Tests the life of a model: load, ask, displace, cancel.
package simulation

import (
	"testing"
	"time"

	"kiserver/internal/core"
)

func newSim(t *testing.T, scenario string) (*Sim, func(time.Duration)) {
	now := time.Unix(1000, 0)
	sim, err := New(scenario, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	return sim, func(d time.Duration) { now = now.Add(d); sim.Tick() }
}

func TestLoadAskUnload(t *testing.T) {
	sim, step := newSim(t, "five")
	if err := sim.Load("muse", "", false, core.Who{}); err != nil {
		t.Fatal(err)
	}
	if err := sim.Load("llama", "", false, core.Who{}); err != core.ErrBusy {
		t.Fatalf("second load: %v", err)
	}
	step(2 * time.Second)
	if len(sim.s.Jobs) != 1 || sim.s.Jobs[0].Done != 8000 {
		t.Fatalf("progress: %+v", sim.s.Jobs)
	}
	step(5 * time.Second)
	if len(sim.s.Jobs) != 0 || len(sim.s.Loaded) != 1 {
		t.Fatal("not loaded")
	}
	if sim.s.Loaded[0].TokensPerSecond != nil {
		t.Error("an idle model must not show a speed")
	}
	if err := sim.Ask("muse"); err != nil || sim.s.Loaded[0].TokensPerSecond == nil {
		t.Error("asking must show a speed")
	}
	step(answerTime + time.Second)
	if sim.s.Loaded[0].TokensPerSecond != nil {
		t.Error("speed must disappear after the answer")
	}
	if err := sim.Unload("muse", core.Who{}); err != nil || len(sim.s.Loaded) != 0 {
		t.Error("unload")
	}
}

func TestTwoModelsSideBySideAndDisplacing(t *testing.T) {
	sim, step := newSim(t, "five")
	for _, id := range []string{"muse", "llama"} {
		if err := sim.Load(id, "", false, core.Who{}); err != nil {
			t.Fatal(id, err)
		}
		step(10 * time.Second)
	}
	if len(sim.s.Loaded) != 2 {
		t.Fatal("two models must run side by side")
	}
	if err := sim.Load("gemma", "", false, core.Who{}); err != core.ErrNeedsConfirm {
		t.Fatalf("must ask before displacing, got %v", err)
	}
	if len(sim.s.Loaded) != 2 {
		t.Fatal("nothing may be displaced without confirmation")
	}
	if err := sim.Load("gemma", "", true, core.Who{}); err != nil {
		t.Fatal(err)
	}
}

func TestLostCardHasNoReadings(t *testing.T) {
	sim, _ := newSim(t, "lost")
	c := sim.s.Machine.Cards[3]
	if !c.Lost || c.TempC != nil || c.VRAMUsed != nil {
		t.Errorf("a lost card must not report values: %+v", c)
	}
}

func TestCancelFreesMemory(t *testing.T) {
	sim, step := newSim(t, "one")
	if err := sim.Load("muse", "", true, core.Who{}); err != core.ErrDoesNotFit {
		t.Fatal(err)
	}
	if err := sim.Load("llama", "", false, core.Who{}); err != nil {
		t.Fatal(err)
	}
	step(200 * time.Millisecond)
	if err := sim.CancelJob(sim.s.Jobs[0].ID, core.Who{}); err != nil || *sim.s.Machine.Cards[0].VRAMUsed != 5 {
		t.Error("memory not freed")
	}
}

// The cards of a model that is only being loaded are already taken.
func TestLoadingTakesItsCards(t *testing.T) {
	sim, err := New("five", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if err := sim.Load("muse", "", false, core.Who{}); err != nil {
		t.Fatal(err)
	}
	taken := map[string]bool{}
	for _, s := range sim.s.Jobs[0].Shares {
		taken[s.CardID] = true
	}
	for _, p := range sim.s.Plans {
		if p.ModelID == "llama" && p.StartCard == "" && (len(p.Shares) != 1 || taken[p.Shares[0].CardID]) {
			t.Errorf("planned on a card that is just being filled: %+v, taken %v", p.Shares, taken)
		}
		if p.ModelID == "muse" && p.Reason == "already_loaded" {
			t.Error("it is not loaded yet")
		}
	}
}
