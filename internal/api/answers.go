package api

// Answers are written by the server, not by the page that asked. Whoever leaves
// the page or reloads it finds the answer again, still growing or finished.

import (
	"context"
	"strings"
	"sync"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/crash"
)

// longestAnswer ends an answer that never stops by itself.
const longestAnswer = time.Hour

type answer struct {
	cancel context.CancelFunc
	user   int64
	stored chan struct{} // closed when nothing more is written into the conversation

	mu             sync.Mutex
	thinking, text strings.Builder
	parts          []*part       // of a team
	steps          []step        // what was looked up
	ended          []int         // members that have finished, in this order
	place          int           // in the queue, 0: it is its turn
	end            string        // kind of the last event, "" while it is being written
	result         any           // and its content
	changed        chan struct{} // closed at every change
}

// member is a piece of news about one model of a team.
type member struct {
	Index   int    `json:"index"`
	ModelID string `json:"modelId,omitempty"` // only in the first one
	Name    string `json:"name,omitempty"`
	Text    string `json:"text,omitempty"`
	Done    bool   `json:"done,omitempty"`
	Error   string `json:"error,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

type answers struct {
	mu   sync.Mutex
	list map[int64]*answer // by conversation
	// Conversations that are being deleted, or with chat 0 all of a person.
	closed map[owned]int
}

type owned struct{ user, chat int64 }

// patience is how long a deletion waits for the end of an answer.
const patience = 15 * time.Second

// begin reserves the conversation, nil: an answer is already being written there.
func (l *answers) begin(user, chat int64) (*answer, context.Context) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.list[chat] != nil || l.closed[owned{user, chat}] > 0 || l.closed[owned{user, 0}] > 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), longestAnswer)
	a := &answer{cancel: cancel, user: user, stored: make(chan struct{}), changed: make(chan struct{})}
	if l.list == nil {
		l.list = map[int64]*answer{}
	}
	l.list[chat] = a
	return a, ctx
}

func (l *answers) of(chat int64) *answer {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.list[chat]
}

// finish releases the conversation first: who hears the end can ask again at once.
func (l *answers) finish(chat int64, a *answer, kind string, result any) {
	l.mu.Lock()
	delete(l.list, chat)
	l.mu.Unlock()
	a.cancel()
	close(a.stored)
	a.change(func() { a.end, a.result = kind, result })
}

// abandon releases a conversation whose answer has crashed before its end.
func (l *answers) abandon(chat int64, a *answer) {
	if l.of(chat) == a {
		l.finish(chat, a, "error", map[string]string{"error": crash.Err.Error()})
	}
}

// still ends what is being written in a conversation, or with chat 0 in all of a
// person, and lets nothing new begin until release is called.
func (l *answers) still(user, chat int64) (release func(), err error) {
	key := owned{user, chat}
	l.mu.Lock()
	if l.closed == nil {
		l.closed = map[owned]int{}
	}
	l.closed[key]++
	var running []*answer
	for id, a := range l.list {
		if a.user == user && (chat == 0 || id == chat) {
			running = append(running, a)
		}
	}
	l.mu.Unlock()
	release = func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.closed[key]--; l.closed[key] <= 0 {
			delete(l.closed, key)
		}
	}
	for _, a := range running {
		a.cancel()
	}
	late := time.After(patience)
	for _, a := range running {
		select {
		case <-a.stored:
		case <-late:
			release()
			return nil, core.ErrAnswering
		}
	}
	return release, nil
}

func (a *answer) change(do func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	do()
	close(a.changed)
	a.changed = make(chan struct{})
}

func (a *answer) add(kind, text string) {
	a.change(func() {
		a.place = 0
		if kind == "" {
			return
		}
		if kind == "text" {
			a.text.WriteString(text)
		} else {
			a.thinking.WriteString(text)
		}
	})
}

// follow sends everything from the beginning and then what is new, until the
// answer ends or the reader leaves.
func (a *answer) follow(ctx context.Context, send func(kind string, v any)) {
	thinking, text, place, ended, steps := 0, 0, 0, 0, 0
	var read []int // of every member
	for {
		a.mu.Lock()
		moreThinking, moreText, nowPlace := a.thinking.String()[thinking:], a.text.String()[text:], a.place
		end, result, changed := a.end, a.result, a.changed
		var news []member
		for i, p := range a.parts {
			if i == len(read) {
				read = append(read, 0)
				news = append(news, member{Index: i, ModelID: p.ModelID, Name: p.Name})
			}
			if len(p.Text) > read[i] {
				news = append(news, member{Index: i, Text: p.Text[read[i]:]})
				read[i] = len(p.Text)
			}
		}
		for ; ended < len(a.ended); ended++ {
			p := a.parts[a.ended[ended]]
			news = append(news, member{Index: a.ended[ended], Done: true, Error: p.Error, Detail: p.Detail})
		}
		looked := a.steps[steps:]
		a.mu.Unlock()
		for _, m := range news {
			send("member", m)
		}
		for _, x := range looked {
			steps++
			send("step", x)
		}
		if nowPlace != place {
			place = nowPlace
			send("queue", map[string]int{"place": place})
		}
		if moreThinking != "" {
			thinking += len(moreThinking)
			send("thinking", map[string]string{"text": moreThinking})
		}
		if moreText != "" {
			text += len(moreText)
			send("text", map[string]string{"text": moreText})
		}
		if end != "" {
			send(end, result)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		}
	}
}
