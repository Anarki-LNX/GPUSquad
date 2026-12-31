package host

import (
	"context"
	"testing"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/hardware"
)

// brokenNet stands for any reading that this program does not expect.
type brokenNet struct{ NetCards }

func (brokenNet) Cards() []hardware.Card { panic("a mistake in the program") }

func TestACrashOnlyEndsTheJob(t *testing.T) {
	h := &Host{ctx: t.Context(), changed: make(chan struct{}, 1)}
	h.mu.Lock()
	h.start(core.Job{Kind: "download", Title: "x"}, func(context.Context, *job) error {
		h.mu.Lock()
		defer h.mu.Unlock()
		var files map[string]file
		files["x"] = file{}
		return nil
	})
	h.mu.Unlock()
	for range 200 {
		h.mu.Lock()
		reason := h.jobs[0].Error
		h.mu.Unlock()
		if reason == "crashed" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the job has to show its end")
}

func TestReadingsGoOnAfterACrash(t *testing.T) {
	h := &Host{changed: make(chan struct{}, 1), reader: hardware.Reader{Root: t.TempDir()}, run: t.TempDir(), net: brokenNet{}}
	if h.tick() == nil || !h.free() {
		t.Fatal("it has to be reported and nothing may stay locked")
	}
	h.net = nil
	if err := h.tick(); err != nil {
		t.Error(err)
	}
}
