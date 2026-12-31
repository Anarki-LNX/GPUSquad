package host

import (
	"context"
	"testing"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/engines"
	"kiserver/internal/hardware"
)

// fakeNet is one card of another computer.
type fakeNet struct {
	open  []int64
	moved int64
}

func (f *fakeNet) Cards() []hardware.Card                    { return nil }
func (f *fakeNet) Machines() []core.NetMachine               { return nil }
func (f *fakeNet) Endpoint(string) (string, bool)            { return "", false }
func (f *fakeNet) Open(string) []int64                       { return f.open }
func (f *fakeNet) Moved() int64                              { return f.moved }
func (f *fakeNet) SetFan(context.Context, string, int) error { return nil }

func TestLostConnectionOfOneModel(t *testing.T) {
	const card = "net:1:x"
	n := &fakeNet{open: []int64{1, 2}}
	h := &Host{net: n}
	shares := []engines.Share{{CardID: card, MiB: 1}}
	h.loaded = append(h.loaded, core.Loaded{Placement: engines.Placement{ModelID: "a", Shares: shares}, Wires: h.wires(shares)})
	n.open = []int64{1, 2, 3}
	h.loaded = append(h.loaded, core.Loaded{Placement: engines.Placement{ModelID: "b", Shares: shares}, Wires: h.wires(shares)})
	if w := h.loaded[1].Wires[card]; len(w) != 1 || w[0] != 3 {
		t.Fatalf("%v", h.loaded)
	}
	check := func(what string, a, b bool) {
		t.Helper()
		if h.cut(h.loaded[0]) != a || h.cut(h.loaded[1]) != b {
			t.Errorf("%s: %v %v", what, h.cut(h.loaded[0]), h.cut(h.loaded[1]))
		}
	}
	check("all there", false, false)
	n.open = []int64{1, 2}
	check("the second is gone, the first hides nothing", false, true)
	n.open = []int64{3}
	check("the first is gone", true, false)
	n.open = []int64{3, 4}
	check("it may have connected again", false, false)
	n.open = nil
	check("the computer is off", true, true)
	h.loaded[0].Wires = nil // loaded by an older version
	n.open = []int64{9}
	check("an unknown one counts", false, false)
}

func TestLoadingThatStandsStill(t *testing.T) {
	old := quietTime
	defer func() { quietTime = old }()
	quietTime = 300 * time.Millisecond
	n := &fakeNet{}
	h := &Host{net: n}
	j := &job{}
	ctx, stop := h.watch(t.Context(), j)
	defer stop()
	for i := range 12 { // slow, but it moves
		time.Sleep(50 * time.Millisecond)
		h.mu.Lock()
		n.moved = int64(i+1) << 20
		h.mu.Unlock()
	}
	if ctx.Err() != nil {
		t.Fatal("a slow network is no reason to stop")
	}
	select {
	case <-ctx.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("it never stops")
	}
	if context.Cause(ctx) != core.ErrStalled {
		t.Error(context.Cause(ctx))
	}
}

func TestOnlyTheOneWhoStartedItMayStop(t *testing.T) {
	h := &Host{changed: make(chan struct{}, 1)}
	stopped := false
	h.jobs = []*job{{Job: core.Job{ID: 1, By: 5}, cancel: func() { stopped = true }}}
	h.loaded = []core.Loaded{{Placement: engines.Placement{ModelID: "x"}, By: 5}}
	if err := h.CancelJob(1, core.Who{ID: 6}); err != core.ErrNotYours || stopped {
		t.Error(err, stopped)
	}
	if err := h.Unload("x", core.Who{ID: 6}); err != core.ErrNotYours {
		t.Error(err)
	}
	for _, who := range []core.Who{{ID: 5}, {ID: 6, Admin: true}} {
		if err := h.Unload("x", who); err != core.ErrNotLoaded { // there is no engine here
			t.Error(err)
		}
		if err := h.CancelJob(1, who); err != nil {
			t.Error(err)
		}
	}
	h.jobs[0].Error = "x" // a message that has been read may go
	if err := h.CancelJob(1, core.Who{ID: 6}); err != nil || len(h.jobs) != 0 {
		t.Error(err)
	}
}
