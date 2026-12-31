// Package events distributes numbered events to all connected browsers.
// A client that misses events gets the complete state again instead of guessing.
package events

import "sync"

// Event is one numbered message. Data is already encoded JSON.
type Event struct {
	Seq  uint64
	Type string
	Data []byte
}

// Hub hands events to subscribers. The zero value is ready to use.
type Hub struct {
	mu   sync.Mutex
	seq  uint64
	subs map[chan Event]struct{}
}

// Publish numbers the event and sends it to everyone. A subscriber that is too
// slow is disconnected; its browser reconnects and loads the current state.
func (h *Hub) Publish(kind string, data []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.seq++
	for ch := range h.subs {
		select {
		case ch <- Event{h.seq, kind, data}:
		default:
			delete(h.subs, ch)
			close(ch)
		}
	}
}

// Subscribe returns a channel of events and a function that ends the subscription.
func (h *Hub) Subscribe() (<-chan Event, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs == nil {
		h.subs = map[chan Event]struct{}{}
	}
	ch := make(chan Event, 32)
	h.subs[ch] = struct{}{}
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if _, ok := h.subs[ch]; ok {
			delete(h.subs, ch)
			close(ch)
		}
	}
}
