package host

// The waiting line in front of a model: people before agents, but an agent that
// has waited long enough is served next, so that it is never forgotten.

import (
	"context"
	"slices"
	"sync"
	"time"
)

const agentPatience = time.Minute

type waiter struct {
	agent bool
	since time.Time
	ready chan struct{}
	place func(int)
}

type queue struct {
	mu   sync.Mutex
	busy bool
	line []*waiter
}

// enter waits for its turn and returns the function that ends it.
func (q *queue) enter(ctx context.Context, agent bool, place func(int)) (func(), error) {
	q.mu.Lock()
	if !q.busy {
		q.busy = true
		q.mu.Unlock()
		return q.leave, nil
	}
	w := &waiter{agent, time.Now(), make(chan struct{}), place}
	q.line = append(q.line, w)
	q.report()
	q.mu.Unlock()
	select {
	case <-w.ready:
		return q.leave, nil
	case <-ctx.Done():
		q.mu.Lock()
		i := slices.Index(q.line, w)
		if i >= 0 {
			q.line = slices.Delete(q.line, i, i+1)
			q.report()
		}
		q.mu.Unlock()
		if i < 0 { // the turn came at the same moment, pass it on
			q.leave()
		}
		return nil, ctx.Err()
	}
}

func (q *queue) leave() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.line) == 0 {
		q.busy = false
		return
	}
	q.sort()
	next := q.line[0]
	q.line = q.line[1:]
	close(next.ready)
	q.report()
}

func (q *queue) sort() {
	slices.SortStableFunc(q.line, func(a, b *waiter) int { return a.rank() - b.rank() })
}

func (w *waiter) rank() int {
	switch {
	case w.agent && time.Since(w.since) > agentPatience:
		return 0
	case !w.agent:
		return 1
	}
	return 2
}

func (q *queue) report() {
	q.sort()
	for i, w := range q.line {
		w.place(i + 1)
	}
}
