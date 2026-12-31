package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kiserver/internal/core"
	"kiserver/internal/lookup"
	"kiserver/internal/providers"
	"kiserver/internal/secret"
)

func TestDeskOpensOnlyKnownAddresses(t *testing.T) {
	search := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"results":[{"title":"Preis","url":"https://a.example/x?y=1#z","content":"32 Cent"}]}`)
	}))
	defer search.Close()
	d := &desk{search: search.URL, web: true, known: map[string]bool{}, pages: map[string]lookup.Page{}}
	ask := func(name, input string) (string, *step) {
		return d.do(t.Context(), providers.Call{Name: name, Input: json.RawMessage(input)})
	}
	if text, x := ask("read_page", `{"url":"https://a.example/x?y=1"}`); !x.Bad || !strings.Contains(text, "keinem Treffer") {
		t.Error("nobody has named this address yet", text)
	}
	if text, x := ask("web_search", `{"query":"Preis"}`); x.Bad || len(x.Links) != 1 || !strings.Contains(text, "32 Cent") {
		t.Error(text)
	}
	if !d.known["https://a.example/x?y=1"] {
		t.Error("the address of a hit is known", d.known)
	}
	if text, _ := ask("read_page", `{"url":"https://a.example/x?y=1&chat=geheim"}`); !strings.Contains(text, "keinem Treffer") {
		t.Error("a changed address could carry something away", text)
	}
	if text, x := ask("calculate", `{"formula":"2850*0.32+6650*0.08"}`); text != "1444" || x.Text != "2850*0.32+6650*0.08 = 1444" {
		t.Error(text, x)
	}
	d.web = false
	if text, _ := ask("web_search", `{"query":"x"}`); !strings.Contains(text, "gibt es nicht") {
		t.Error("switched off means off", text)
	}
	for _, bad := range []string{`{`, `[]`, `{"formula":5}`} {
		if text, _ := ask("calculate", bad); !strings.HasPrefix(text, "Fehler") {
			t.Error(bad, text)
		}
	}
}

func TestSqueezeKeepsTheNewest(t *testing.T) {
	long := strings.Repeat("a", 5000)
	turns := []providers.Turn{{Role: "system", Text: "s"}, {Role: "tool", Text: long}, {Role: "user", Text: long}, {Role: "tool", Text: long}}
	out := squeeze(turns, 11000)
	if len(out[1].Text) > 400 || out[2].Text != long || out[3].Text != long || turns[1].Text != long {
		t.Error("only the oldest result may be shortened, and only in the copy")
	}
}

// A model behind an address, as every person can connect one.
func fakeModel(t *testing.T, answer func(n int, body map[string]any) (int, string)) *httptest.Server {
	n := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		n++
		code, text := answer(n, body)
		if code != 200 {
			w.WriteHeader(code)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", text)
	}))
	t.Cleanup(s.Close)
	return s
}

const wish = `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"calculate","arguments":"{\"formula\":\"6*7\"}"}}]}}]}`

func say(text string) string {
	return fmt.Sprintf(`{"choices":[{"delta":{"content":%q}}]}`, text)
}

func TestConverse(t *testing.T) {
	s, _ := newServer(t, true)
	var err error
	if s.Secrets, err = secret.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	run := func(m *httptest.Server) *answer {
		t.Helper()
		res, err := s.Store.DB.Exec("INSERT INTO sources (kind,name,url,model,secret,hint) VALUES ('compatible','x',?,'m',?,'')", m.URL, s.Secrets.Seal("", m.URL))
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		a := &answer{changed: make(chan struct{})}
		if _, err := s.converse(t.Context(), a, 1, fmt.Sprint("source:", id), []core.Message{{Role: "system", Text: "x"}, {Role: "user", Text: "6 mal 7?"}}, false); err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := run(fakeModel(t, func(n int, body map[string]any) (int, string) {
		if n == 1 {
			return 200, wish
		}
		list := body["messages"].([]any)
		if last := list[len(list)-1].(map[string]any); last["role"] != "tool" || last["content"] != "42" || last["tool_call_id"] != "c1" {
			t.Errorf("the result did not arrive: %v", last)
		}
		return 200, say("Es sind 42.")
	}))
	if a.text.String() != "Es sind 42." || len(a.steps) != 1 || a.steps[0].Text != "6*7 = 42" {
		t.Errorf("%q %+v", a.text.String(), a.steps)
	}
	a = run(fakeModel(t, func(_ int, body map[string]any) (int, string) {
		if body["tools"] != nil {
			return 400, ""
		}
		return 200, say("ohne")
	}))
	if a.text.String() != "ohne" {
		t.Error("a model without tools must still answer")
	}
	full := fakeModel(t, func(int, map[string]any) (int, string) {
		return 200, `{"choices":[{"delta":{"content":"halb"},"finish_reason":"length"}]}`
	})
	s.Store.DB.Exec("INSERT INTO sources (id,kind,name,url,model,secret,hint) VALUES (99,'compatible','x',?,'m',?,'')", full.URL, s.Secrets.Seal("", full.URL))
	cutOff := &answer{changed: make(chan struct{})}
	if _, err := s.converse(t.Context(), cutOff, 1, "source:99", []core.Message{{Role: "system", Text: "x"}, {Role: "user", Text: "x"}}, false); err != core.ErrCutOff || cutOff.text.String() != "halb" {
		t.Errorf("the person must hear that something is missing: %v %q", err, cutOff.text.String())
	}
	asked := 0
	a = run(fakeModel(t, func(n int, _ map[string]any) (int, string) { asked = n; return 200, wish }))
	if asked != maxLooks+2 || len(a.steps) != maxLooks {
		t.Errorf("a model that never ends is stopped: %d requests, %d steps", asked, len(a.steps))
	}
	const one = `{"index":%d,"id":"c%d","function":{"name":"calculate","arguments":"{\"formula\":\"1+1\"}"}},`
	var calls strings.Builder
	for i := range maxPerRound + 2 {
		fmt.Fprintf(&calls, one, i, i)
	}
	a = run(fakeModel(t, func(n int, body map[string]any) (int, string) {
		if n == 1 {
			return 200, `{"choices":[{"delta":{"tool_calls":[` + strings.TrimSuffix(calls.String(), ",") + `]}}]}`
		}
		list := body["messages"].([]any)
		if last := list[len(list)-1].(map[string]any); last["content"] != later {
			t.Errorf("too much at once is not the end of all questions: %v", last)
		}
		return 200, say("fertig")
	}))
	if len(a.steps) != maxPerRound || a.text.String() != "fertig" {
		t.Errorf("%d steps, %q", len(a.steps), a.text.String())
	}
}
