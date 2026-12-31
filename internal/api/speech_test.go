package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/simulation"
	"kiserver/internal/speech"
)

// studio plays the service of the module.
type studio struct {
	mu       sync.Mutex
	said     []string
	running  atomic.Int32
	runs     atomic.Int32
	ended    atomic.Int32
	missing  atomic.Bool
	broken   atomic.Bool
	crash    chan error
	speaking chan struct{}
	hears    string
}

func (x *studio) Ready(context.Context) error {
	if x.missing.Load() {
		return speech.ErrMissing
	}
	return nil
}
func (x *studio) End(context.Context) error { x.ended.Add(1); return nil }
func (x *studio) Run(ctx context.Context, _ string, news func(string)) error {
	if x.running.Add(1) != 1 {
		panic("twice at the same time")
	}
	x.runs.Add(1)
	defer x.running.Add(-1)
	if x.broken.Load() {
		return speech.ErrFailed
	}
	news(speech.Hears)
	news(speech.Speaks)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-x.crash:
		return err
	}
}
func (x *studio) Hear(context.Context, []byte) (string, error) { return x.hears, nil }
func (x *studio) Speak(ctx context.Context, text, lang string, out func([]byte) error) error {
	x.mu.Lock()
	x.said = append(x.said, lang+": "+text)
	x.mu.Unlock()
	if err := out([]byte(text)); err != nil {
		return err
	}
	if strings.Contains(text, "endlos") {
		x.speaking <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}
	return nil
}

// thinker is a machine whose model answers in the form of the engine.
type thinker struct {
	*simulation.Sim
	hush   bool
	answer string
	got    chan map[string]any
}

func (m *thinker) CanHush(string) bool { return m.hush }
func (m *thinker) Room(string) int     { return 8192 }
func (m *thinker) Converse(_ context.Context, _ string, body map[string]any, _ func(int)) (*http.Response, error) {
	m.got <- body
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("data: " + say(m.answer) + "\n\ndata: [DONE]\n\n"))}, nil
}

type speaker struct {
	*client
	server *httptest.Server
}

func (c speaker) post(ctx context.Context, path, body string) (int, string, error) {
	r, _ := http.NewRequestWithContext(ctx, "POST", c.server.URL+path, strings.NewReader(body))
	r.AddCookie(c.cookie)
	res, err := c.server.Client().Do(r)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return res.StatusCode, string(b), err
}

func newStudio(t *testing.T) (*Server, *studio, *thinker, func(name string) speaker) {
	t.Helper()
	s, _ := newServer(t, true)
	x := &studio{crash: make(chan error), speaking: make(chan struct{}), hears: "Wie geht es dir?"}
	m := &thinker{Sim: s.Backend.(*simulation.Sim), hush: true, answer: "Danke, gut.", got: make(chan map[string]any, 9)}
	s.Speech, s.Backend = x, m
	h := s.Handler()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	t.Cleanup(func() { s.turnSpeech(context.Background(), false) })
	return s, x, m, func(name string) speaker {
		c := &client{t: t, h: h}
		c.want("login", 200, c.do("POST", "/api/v1/login", `{"name":"`+name+`","password":"`+password+`"}`))
		return speaker{c, server}
	}
}

const moduleOn, moduleOff = `{"on":true}`, `{"on":false,"confirm":true}`

var loud = string(bytes.Repeat([]byte{0, 0x40}, 16000))

func TestSpeakingFromBeginningToEnd(t *testing.T) {
	var written bytes.Buffer
	log.SetOutput(&written)
	defer log.SetOutput(os.Stderr)
	s, x, m, enter := newStudio(t)
	admin, bert := enter("admin"), enter("bert")
	header := func() string { return bert.do("GET", "/", "").Header().Get("Permissions-Policy") }
	for _, a := range []string{"GET /voice", "POST /voice/wake", "POST /voice/hear", "POST /voice/chats/1/sound"} {
		method, path, _ := strings.Cut(a, " ")
		if w := bert.do(method, "/api/v1"+path, "{}"); w.Code != 404 || !strings.Contains(w.Body.String(), "module_off") {
			t.Error("a new module is switched off", a, w.Code, w.Body)
		}
		(&client{t: t, h: bert.h}).want(a, 401, (&client{t: t, h: bert.h}).do(method, "/api/v1"+path, "{}"))
	}
	bert.want("chat", 200, bert.do("POST", "/api/v1/chats", "{}"))
	const ask = `{"modelId":"muse","text":"Wie geht es dir?","spoken":"de","web":true}`
	bert.want("spoken needs the module", 404, bert.do("POST", "/api/v1/chats/1/messages", ask))
	if p := header(); !strings.Contains(p, "microphone=()") {
		t.Error("nobody may listen", p)
	}
	admin.want("on", 200, admin.do("PUT", "/api/v1/modules/sprache", moduleOn))
	if p := header(); !strings.Contains(p, "microphone=(self)") {
		t.Error(p)
	}
	if w := bert.do("GET", "/api/v1/voice", ""); !strings.Contains(w.Body.String(), `"state":"asleep"`) || !strings.Contains(w.Body.String(), `"longest":60`) || x.runs.Load() != 0 {
		t.Error("looking at the page starts nothing", w.Body)
	}
	if w := bert.do("POST", "/api/v1/voice/hear", string(make([]byte, 32000))); w.Code != 200 || w.Body.String() != "{\"text\":\"\"}\n" || x.runs.Load() != 0 {
		t.Error("silence needs no program", w.Code, w.Body)
	}
	bert.want("wake", 200, bert.do("POST", "/api/v1/voice/wake", ""))
	if w := bert.do("POST", "/api/v1/voice/hear", loud); w.Code != 200 || !strings.Contains(w.Body.String(), "Wie geht es dir?") {
		t.Error(w.Code, w.Body)
	}
	bert.want("empty", 400, bert.do("POST", "/api/v1/voice/hear", ""))
	bert.want("half a number", 400, bert.do("POST", "/api/v1/voice/hear", "abc"))
	bert.want("much too long", 400, bert.do("POST", "/api/v1/voice/hear", strings.Repeat("x", speech.MaxSound+2)))

	bert.want("other language", 400, bert.do("POST", "/api/v1/chats/1/messages", `{"modelId":"muse","text":"x","spoken":"fr"}`))
	bert.want("team", 400, bert.do("POST", "/api/v1/chats/1/messages", `{"modelId":"team:muse;muse,llama","text":"x","spoken":"de"}`))
	bert.want("ask", 200, bert.do("POST", "/api/v1/chats/1/messages", ask))
	body, _ := json.Marshal(<-m.got)
	if b := string(body); !strings.Contains(b, `"chat_template_kwargs":{"enable_thinking":false}`) || !strings.Contains(b, "höchstens drei kurzen Sätzen") || strings.Contains(b, `"tools"`) || strings.Contains(b, "calculate") {
		t.Error(b)
	}
	if code, sound, err := bert.post(t.Context(), "/api/v1/voice/chats/1/sound", `{"lang":"de"}`); code != 200 || sound != "Danke, gut." || err != nil {
		t.Error(code, sound, err)
	}
	admin.want("somebody else", 404, admin.do("POST", "/api/v1/voice/chats/1/sound", `{"lang":"de"}`))
	bert.want("no voice", 400, bert.do("POST", "/api/v1/voice/chats/1/sound", `{"lang":"fr"}`))

	m.hush = false
	bert.want("written", 200, bert.do("POST", "/api/v1/chats/1/messages", `{"modelId":"muse","text":"Hallo"}`))
	bert.want("spoken", 200, bert.do("POST", "/api/v1/chats/1/messages", ask))
	for _, name := range []string{"written", "spoken, but the model has no such switch"} {
		if b, _ := json.Marshal(<-m.got); strings.Contains(string(b), "enable_thinking") {
			t.Error(name, string(b))
		}
	}
	if x.runs.Load() != 1 {
		t.Error("the programs stay", x.runs.Load())
	}
	if w := written.String(); strings.Contains(w, "geht") || strings.Contains(w, "Danke") || !strings.Contains(w, "heard 1.0 s at -6 dB, 16 letters") {
		t.Error("the log knows how much, never what", w)
	}
	entries, _ := s.Store.Entries(0)
	for _, e := range entries {
		if strings.Contains(e.Target+e.Detail, "geht") {
			t.Error(e)
		}
	}
}

func TestSpeechTroubles(t *testing.T) {
	s, x, m, enter := newStudio(t)
	admin, bert := enter("admin"), enter("bert")
	admin.want("on", 200, admin.do("PUT", "/api/v1/modules/sprache", moduleOn))
	bert.want("chat", 200, bert.do("POST", "/api/v1/chats", "{}"))
	answer := func(text string) {
		t.Helper()
		m.answer = text
		bert.want("ask", 200, bert.do("POST", "/api/v1/chats/1/messages", `{"modelId":"muse","text":"x","spoken":"de"}`))
		<-m.got
	}
	key := func(name, path, body, want string) {
		t.Helper()
		if w := bert.do("POST", "/api/v1/voice/"+path, body); w.Code < 400 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	x.missing.Store(true)
	key("nothing is set up", "wake", "", "no_speech")
	if w := bert.do("GET", "/api/v1/voice", ""); !strings.Contains(w.Body.String(), `"ready":false`) {
		t.Error(w.Body)
	}
	x.missing.Store(false)
	x.broken.Store(true)
	key("does not start", "hear", loud, "speech_failed")
	x.broken.Store(false)

	bert.want("load", 200, bert.do("POST", "/api/v1/scenario/none", ""))
	key("no card", "hear", loud, "no_free_card")
	bert.want("cards again", 200, bert.do("POST", "/api/v1/scenario/five", ""))
	bert.want("and now", 200, bert.do("POST", "/api/v1/voice/hear", loud))

	answer("```\nnur Code\n```")
	if code, sound, err := bert.post(t.Context(), "/api/v1/voice/chats/1/sound", `{"lang":"de"}`); code != 200 || sound != "" || err != nil {
		t.Error("nothing to say is no error", code, sound, err)
	}

	// The person stops.
	answer("Das geht endlos.")
	ctx, cancel := context.WithCancel(t.Context())
	go func() { <-x.speaking; cancel() }()
	if _, _, err := bert.post(ctx, "/api/v1/voice/chats/1/sound", `{"lang":"de"}`); err == nil {
		t.Error("stopped")
	}
	for i := 0; s.speech.uses.Load() != 0; i++ {
		if i > 300 {
			t.Fatal("the voice still speaks")
		}
		time.Sleep(10 * time.Millisecond)
	}

	// The programs end in the middle of a sentence. The page has to notice.
	go func() { <-x.speaking; x.crash <- errors.New("gone") }()
	if _, sound, err := bert.post(t.Context(), "/api/v1/voice/chats/1/sound", `{"lang":"de"}`); err == nil {
		t.Errorf("half a sentence looks like a whole one: %q", sound)
	}
	bert.want("the next one starts them again", 200, bert.do("POST", "/api/v1/voice/hear", loud))

	// An admin switches the module off in the middle of a sentence.
	done := make(chan error, 1)
	go func() {
		_, _, err := bert.post(t.Context(), "/api/v1/voice/chats/1/sound", `{"lang":"de"}`)
		done <- err
	}()
	<-x.speaking
	if w := admin.do("PUT", "/api/v1/modules/sprache", `{"on":false}`); w.Code != 409 || !strings.Contains(w.Body.String(), "needs_confirm") {
		t.Error("it has to ask", w.Code, w.Body)
	}
	admin.want("off", 200, admin.do("PUT", "/api/v1/modules/sprache", moduleOff))
	if err := <-done; err == nil || x.running.Load() != 0 || x.ended.Load() != 1 {
		t.Error("everything has to end", err, x.running.Load(), x.ended.Load())
	}
	key("off", "hear", loud, "module_off")
	for _, c := range stateOf(t, s).Machine.Cards {
		if *c.VRAMUsed > 100 {
			t.Error("the card is not free", c.ID, *c.VRAMUsed)
		}
	}
}

func TestTwoPeopleSpeak(t *testing.T) {
	_, x, m, enter := newStudio(t)
	admin, bert := enter("admin"), enter("bert")
	admin.want("on", 200, admin.do("PUT", "/api/v1/modules/sprache", moduleOn))
	var all sync.WaitGroup
	for i, c := range []speaker{admin, bert} {
		c.want("chat", 200, c.do("POST", "/api/v1/chats", "{}"))
		all.Go(func() {
			for range 5 {
				if code, text, err := c.post(t.Context(), "/api/v1/voice/hear", loud); code != 200 || err != nil {
					t.Error(code, text, err)
				}
				path := fmt.Sprintf("/api/v1/chats/%d/messages", i+1)
				if code, text, err := c.post(t.Context(), path, `{"modelId":"muse","text":"x","spoken":"en"}`); code != 200 || err != nil {
					t.Error(code, text, err)
				}
				<-m.got
				if code, sound, err := c.post(t.Context(), fmt.Sprintf("/api/v1/voice/chats/%d/sound", i+1), `{"lang":"en"}`); code != 200 || sound != "Danke, gut." || err != nil {
					t.Error(code, sound, err)
				}
			}
		})
	}
	all.Wait()
	if x.runs.Load() != 1 || len(x.said) != 10 {
		t.Error("one voice for all", x.runs.Load(), x.said)
	}
}

// The voice follows an answer that is still being written.
func TestSoundFollowsTheAnswer(t *testing.T) {
	s, x, _, enter := newStudio(t)
	admin := enter("admin")
	admin.want("on", 200, admin.do("PUT", "/api/v1/modules/sprache", moduleOn))
	a, _ := s.answers.begin(1, 1)
	go func() {
		a.add("thinking", "Das ist geheim und lang genug für einen Satz. ")
		a.add("text", "Das ist der erste Satz, der gesprochen wird. Und der zw")
		for {
			x.mu.Lock()
			n := len(x.said)
			x.mu.Unlock()
			if n > 0 {
				break
			}
			time.Sleep(time.Millisecond)
		}
		a.add("text", "eite.")
		s.answers.finish(1, a, "done", nil)
	}()
	w := httptest.NewRecorder()
	if err := s.sayAnswer(t.Context(), w, a, "", "de"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(x.said, "|"); got != "de: Das ist der erste Satz, der gesprochen wird.|de: Und der zweite." || w.Header().Get("Content-Type") != "audio/pcm;rate=44100" {
		t.Error(got, w.Header())
	}
}

func TestSilenceFreesTheCard(t *testing.T) {
	s, x, _, enter := newStudio(t)
	s.speech.stay = 100 * time.Millisecond
	admin := enter("admin")
	admin.want("on", 200, admin.do("PUT", "/api/v1/modules/sprache", moduleOn))
	admin.want("wake", 200, admin.do("POST", "/api/v1/voice/wake", ""))
	s.speech.uses.Add(1)
	time.Sleep(200 * time.Millisecond)
	if x.running.Load() != 1 {
		t.Error("somebody still speaks")
	}
	s.speech.uses.Add(-1)
	for i := 0; x.running.Load() != 0; i++ {
		if i > 300 {
			t.Fatal("it stays for ever")
		}
		time.Sleep(10 * time.Millisecond)
	}
	admin.want("again", 200, admin.do("POST", "/api/v1/voice/hear", loud))
}

var _ core.Converser = (*thinker)(nil)
