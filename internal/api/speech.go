package api

// Speaking with a model: the page sends what somebody has said and gets the
// words, asks the question like in any conversation, and gets the answer as
// sound. Sound is never stored and never written into a log.

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"kiserver/internal/auth"
	"kiserver/internal/core"
	"kiserver/internal/crash"
	"kiserver/internal/module"
	"kiserver/internal/speech"
)

const (
	speechID = "sprache"
	// pause is how long a conversation counts as going on. Until then no model
	// takes its card away.
	pause = 90 * time.Second
	// silence is below everything that a microphone gives when somebody speaks.
	silence = -70 // decibels
	// uploadTime is how long a browser may take to send a recording of 2 MB.
	uploadTime = 30 * time.Second
)

// spokenRules replace the usual ones. The beginning is always the same, so that
// the engine need not read it again. A model hears what was recognized, not said.
var spokenRules = map[string]string{
	"de": "Du sprichst mit einem Menschen. Er hört deine Antwort und liest sie nicht. Antworte auf Deutsch, in höchstens drei kurzen Sätzen, so wie man spricht. " +
		"Keine Listen, keine Überschriften, keine Formeln, kein Programmtext, keine Internetadressen. Schreib Abkürzungen und Einheiten als Wörter aus. " +
		"Die Fragen kommen aus einer Spracherkennung und können falsch verstandene Wörter enthalten. Ergibt etwas keinen Sinn, frag kurz nach. " +
		"Du kannst in diesem Gespräch nichts am Rechner auslösen und nichts im Internet nachsehen. Bittet dich jemand darum, sag das. " +
		"Wenn du etwas nicht sicher weißt, sag es und rate nicht.",
	"en": "You are talking with a person who hears your answer and does not read it. Answer in English, in at most three short sentences, the way people speak. " +
		"No lists, no headings, no formulas, no code, no web addresses. Write abbreviations and units as words. " +
		"The questions come from speech recognition and may contain words that were misheard. If something makes no sense, ask briefly. " +
		"In this conversation you cannot do anything on the computer and cannot look anything up on the internet. If somebody asks for that, say so. " +
		"If you are not sure about something, say it and do not guess.",
}

func rulesFor(lang string, now time.Time) string {
	if lang == "en" {
		return spokenRules[lang] + " Today is " + now.Format("Monday, 2 January 2006") + "."
	}
	return spokenRules[lang] + " Heute ist " + day(now) + "."
}

// talking looks after the programs of the module. They start with the first
// person who speaks, never because somebody only looks at the page.
type talking struct {
	mu   sync.Mutex
	now  *session
	uses atomic.Int32
	last atomic.Int64  // when somebody spoke, Unix nanoseconds
	line chan struct{} // recordings that are taken at once
	stay time.Duration // in memory after the last sentence
}

// session is one stay of the programs in memory.
type session struct {
	ctx    context.Context
	end    context.CancelFunc
	hears  chan struct{} // closed when it is ready
	speaks chan struct{}
	gone   chan struct{} // closed when its memory is free
	err    error         // why, after gone
}

func (t *talking) busy() bool {
	return t.uses.Load() > 0 || time.Since(time.Unix(0, t.last.Load())) < pause
}

func (x *session) leave() {
	x.end()
	<-x.gone
}

// wake returns the session that runs or begins one.
func (s *Server) wake(ctx context.Context) (*session, error) {
	t := &s.speech
	for {
		t.mu.Lock()
		x := t.now
		if x == nil || isClosed(x.gone) {
			break // still locked
		}
		t.mu.Unlock()
		if x.ctx.Err() == nil {
			t.last.Store(time.Now().UnixNano())
			return x, nil
		}
		select { // it is ending, a new one needs its place
		case <-x.gone:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	defer t.mu.Unlock()
	if !s.isOn(speechID) { // since a moment ago; turnSpeech waits for this lock
		return nil, core.ErrModuleOff
	}
	if err := s.Speech.Ready(ctx); err != nil {
		return nil, err
	}
	m, _ := module.Find(speechID) // a test looks whether it is there
	x := &session{hears: make(chan struct{}), speaks: make(chan struct{}), gone: make(chan struct{})}
	x.ctx, x.end = context.WithCancel(context.Background())
	card, back := "Vulkan0", func() {}
	if l, ok := s.Backend.(core.Lender); ok {
		var err error
		if card, err = l.Lend(core.Guest{Name: m.Name.DE, VRAMMiB: *m.VRAMMiB, RAMMiB: *m.RAMMiB, Busy: t.busy, Leave: x.leave}); err != nil {
			x.end()
			return nil, err
		}
		back = l.GiveBack
	}
	t.last.Store(time.Now().UnixNano())
	t.now = x
	go func() {
		defer close(x.gone)
		defer back()
		defer x.end()
		x.err = s.keepSpeech(x, card)
		if x.ctx.Err() == nil {
			log.Printf("speech: %v", x.err)
		}
	}()
	return x, nil
}

func (s *Server) keepSpeech(x *session, card string) (err error) {
	defer crash.Catch("speech", &err)
	go func() { // ends it when nobody has spoken for a while
		for {
			select {
			case <-x.ctx.Done():
				return
			case <-time.After(s.speech.stay / 60):
				if s.speech.uses.Load() == 0 && time.Since(time.Unix(0, s.speech.last.Load())) > s.speech.stay {
					x.end()
				}
			}
		}
	}()
	return s.Speech.Run(x.ctx, card, func(part string) {
		switch part {
		case speech.Hears:
			close(x.hears)
		case speech.Speaks:
			close(x.speaks)
		}
	})
}

func isClosed(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// use wakes the programs and waits until one of them is ready. The context ends
// with the request and with the session.
func (s *Server) use(ctx context.Context, part func(*session) chan struct{}) (context.Context, func(), error) {
	t := &s.speech
	t.uses.Add(1)
	free := func() {
		t.last.Store(time.Now().UnixNano())
		t.uses.Add(-1)
	}
	x, err := s.wake(ctx)
	if err != nil {
		free()
		return nil, nil, err
	}
	select {
	case <-part(x):
	case <-x.gone:
		free()
		return nil, nil, errors.Join(speech.ErrFailed, x.err)
	case <-ctx.Done():
		free()
		return nil, nil, ctx.Err()
	}
	both, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(x.ctx, cancel)
	return both, func() { stop(); cancel(); free() }, nil
}

// speaking registers what the page needs.
func (s *Server) speaking() {
	if s.Store == nil || s.Speech == nil {
		return
	}
	handle, db := s.within(speechID), s.Store.DB
	s.speech.line, s.speech.stay = make(chan struct{}, 2), 5*time.Minute
	s.mods.parts[speechID] = behind{
		ready: func(ctx context.Context) bool { return s.speech.present() != nil || s.Speech.Ready(ctx) == nil },
		busy:  func() (bool, error) { return s.speech.present() != nil && s.speech.busy(), nil },
		turn:  s.turnSpeech,
	}
	handle("GET /voice", user, func(w http.ResponseWriter, r *http.Request, _ auth.User) error {
		x, state := s.speech.present(), "asleep"
		if x != nil {
			if state = "starting"; isClosed(x.hears) && isClosed(x.speaks) {
				state = "ready"
			}
		}
		return reply(w, map[string]any{"ready": x != nil || s.Speech.Ready(r.Context()) == nil, "state": state, "longest": speech.MaxSound/speech.HearRate/2 - 1})
	})
	// Somebody has pressed the button. The programs start while they still speak.
	handle("POST /voice/wake", user, func(w http.ResponseWriter, r *http.Request, _ auth.User) error {
		_, err := s.wake(r.Context())
		return done(w, err)
	})
	handle("POST /voice/hear", user, func(w http.ResponseWriter, r *http.Request, _ auth.User) error {
		select {
		case s.speech.line <- struct{}{}:
			defer func() { <-s.speech.line }()
		case <-r.Context().Done():
			return r.Context().Err()
		}
		in := http.NewResponseController(w)
		in.SetReadDeadline(time.Now().Add(uploadTime))
		sound, err := io.ReadAll(http.MaxBytesReader(w, r.Body, speech.MaxSound))
		if err != nil || len(sound) == 0 || len(sound)%2 != 0 {
			return core.ErrBadRequest
		}
		in.SetReadDeadline(time.Time{})
		level, text, start := speech.Level(sound), "", time.Now()
		if level > silence {
			ctx, free, err := s.use(r.Context(), func(x *session) chan struct{} { return x.hears })
			if err != nil {
				return err
			}
			defer free()
			if text, err = s.Speech.Hear(ctx, sound); err != nil {
				return cutShort(r, err)
			}
		}
		log.Printf("speech: heard %.1f s at %.0f dB, %d letters after %.1f s", float64(len(sound))/2/speech.HearRate, level, len([]rune(text)), time.Since(start).Seconds())
		return reply(w, map[string]string{"text": text})
	})
	// The answer of a conversation as sound, while it is still being written.
	handle("POST /voice/chats/{id}/sound", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := number(r, "id")
		if err != nil {
			return err
		}
		var in struct{ Lang string }
		if err := read(w, r, &in); err != nil {
			return err
		}
		if !speech.Known(in.Lang) {
			return core.ErrBadRequest
		}
		var mine bool
		if err := db.QueryRow("SELECT COUNT(*) FROM chats WHERE id=? AND user_id=?", id, u.ID).Scan(&mine); err != nil {
			return err
		}
		if !mine {
			return core.ErrNotFound
		}
		a, text := s.answers.of(id), ""
		if a == nil { // already finished
			if err := db.QueryRow("SELECT COALESCE((SELECT text FROM messages WHERE chat_id=? AND role='assistant' ORDER BY id DESC LIMIT 1),'')", id).Scan(&text); err != nil {
				return err
			}
		}
		ctx, free, err := s.use(r.Context(), func(x *session) chan struct{} { return x.speaks })
		if err != nil {
			return err
		}
		defer free()
		return cutShort(r, s.sayAnswer(ctx, w, a, text, in.Lang))
	})
}

// cutShort explains why something was cancelled that the browser still waits for:
// the programs have ended.
func cutShort(r *http.Request, err error) error {
	if errors.Is(err, context.Canceled) && r.Context().Err() == nil {
		return speech.ErrFailed
	}
	return err
}

// sayAnswer speaks what follows from a, or the finished text.
func (s *Server) sayAnswer(ctx context.Context, w http.ResponseWriter, a *answer, text, lang string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	out, begun := http.NewResponseController(w), false
	begin := func() {
		if !begun {
			begun = true
			w.Header().Set("Content-Type", "audio/pcm;rate="+strconv.Itoa(speech.SpeakRate))
			w.Header().Set("Cache-Control", "no-store")
		}
	}
	var failed error
	var cutter speech.Cutter
	say := func(final bool) {
		for failed == nil {
			piece := cutter.Next(final)
			if piece == "" {
				return
			}
			failed = s.Speech.Speak(ctx, piece, lang, func(sound []byte) error {
				begin()
				out.SetWriteDeadline(time.Now().Add(writeTime))
				if _, err := w.Write(sound); err != nil {
					return err
				}
				err := out.Flush()
				out.SetWriteDeadline(time.Time{}) // see eventWriter
				return err
			})
		}
		cancel() // so that nobody follows the answer any more
	}
	if a == nil {
		cutter.Add(text)
		say(true)
	} else {
		// While a sentence is spoken the answer grows, and the next piece is longer.
		a.follow(ctx, func(kind string, v any) {
			switch kind {
			case "text":
				if m, ok := v.(map[string]string); ok {
					cutter.Add(m["text"])
					say(false)
				}
			case "done", "error":
				say(true)
			}
		})
	}
	if failed == nil {
		failed = ctx.Err()
	}
	if failed == nil {
		begin() // also when there was nothing to speak
		return nil
	}
	if begun { // the page must not take half an answer for the whole one
		if !errors.Is(failed, context.Canceled) {
			log.Printf("speech: %v", failed)
		}
		panic(http.ErrAbortHandler)
	}
	return failed
}

// present is the session that runs now, nil: none.
func (t *talking) present() *session {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.now == nil || t.now.ctx.Err() != nil {
		return nil
	}
	return t.now
}

// turnSpeech ends everything at once when the module is switched off.
func (s *Server) turnSpeech(ctx context.Context, on bool) error {
	if on {
		return nil
	}
	s.speech.mu.Lock()
	x := s.speech.now
	s.speech.mu.Unlock()
	if x != nil {
		x.end()
		select {
		case <-x.gone:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return s.Speech.End(ctx)
}
