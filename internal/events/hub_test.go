// Tests that a slow browser cannot block the others.
package events

import "testing"

func TestSlowSubscriberIsDropped(t *testing.T) {
	var h Hub
	slow, cancel := h.Subscribe()
	defer cancel()
	for range 40 {
		h.Publish("x", nil)
	}
	var last uint64
	for e := range slow {
		if e.Seq != last+1 {
			t.Fatalf("gap after %d: %d", last, e.Seq)
		}
		last = e.Seq
	}
	if last != 32 {
		t.Fatalf("want 32 buffered events before the cut, got %d", last)
	}
}
