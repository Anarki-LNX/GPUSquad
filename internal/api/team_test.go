package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kiserver/internal/secret"
)

// models plays several providers at once; the name of the model decides.
func models(t *testing.T, asked chan<- string) *httptest.Server {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		say := func(text string) {
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\ndata: [DONE]\n\n", text)
		}
		switch {
		case strings.Contains(string(b), "=== Antwort von"):
			asked <- string(b)
			say("Gemeinsam: 4. Uneinig: Beta sagt 5.")
		case strings.Contains(string(b), `"alpha"`):
			say("Es ist 4.")
		case strings.Contains(string(b), `"beta"`):
			say("Es ist 5.")
		case strings.Contains(string(b), `"slow"`):
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Anfang \"}}]}\n\n")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		default:
			w.WriteHeader(429)
			fmt.Fprint(w, `{"error":{"message":"You have no credit left, key sk-abc123 is fine."}}`)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func TestTeam(t *testing.T) {
	asked := make(chan string, 5)
	m := models(t, asked)
	s, _ := newServer(t, true)
	box, err := secret.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.Secrets = box
	h := s.Handler()
	c := &client{t: t, h: h}
	c.want("login", 200, c.do("POST", "/api/v1/login", `{"name":"admin","password":"`+password+`"}`))
	for _, name := range []string{"alpha", "beta", "broken", "slow"} { // source:1 to 4
		c.want(name, 200, c.do("POST", "/api/v1/sources", `{"kind":"compatible","name":"`+strings.ToUpper(name)+`","model":"`+name+`","url":"`+m.URL+`"}`))
	}
	ask := func(team string) string {
		b, _ := json.Marshal(map[string]string{"modelId": "team:" + team, "text": "2+2?"})
		return c.do("POST", "/api/v1/chats/1/messages", string(b)).Body.String()
	}
	stored := func() (v struct {
		Answering bool
		Messages  []chatMessage
	}) {
		if err := json.Unmarshal(c.do("GET", "/api/v1/chats/1", "").Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	c.want("new", 200, c.do("POST", "/api/v1/chats", "{}"))
	for _, bad := range []string{`["source:1","source:1"]`, `["source:1","source:1","source:1"]`, `["source:1","source:2","team:[]"]`, `x`} {
		if out := ask(bad); !strings.Contains(out, "bad_request") {
			t.Errorf("%s: %s", bad, out)
		}
	}

	out := ask(`["source:1","source:1","source:2","source:3"]`)
	for _, want := range []string{`"name":"BETA"`, "Es ist 4.", "Es ist 5.", `"done":true,"error":"provider_limit","detail":"You have no credit left, key … is fine."`, "Gemeinsam: 4", "event: done"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	if got := <-asked; !strings.Contains(got, "Antwort von ALPHA") || !strings.Contains(got, "Es ist 5.") || strings.Contains(got, "BROKEN") || !strings.Contains(got, "2+2?") {
		t.Errorf("the summary must read the question and all good answers: %s", got)
	}
	if v := stored().Messages; len(v) != 2 || len(v[1].Parts) != 3 || v[1].Parts[1].Text != "Es ist 5." || v[1].Parts[2].Error == "" || !strings.HasPrefix(v[1].Text, "Gemeinsam") {
		t.Errorf("stored: %+v", v)
	}

	// The reason of a failed answer stays, and later questions still work.
	c.want("second", 200, c.do("POST", "/api/v1/chats", "{}"))
	c.do("POST", "/api/v1/chats/2/messages", `{"modelId":"source:3","text":"x"}`)
	if b := c.do("GET", "/api/v1/chats/2", "").Body.String(); !strings.Contains(b, `"error":"provider_limit"`) || !strings.Contains(b, "no credit left") || !strings.Contains(b, `"model":"BROKEN"`) {
		t.Errorf("the reason must stay: %s", b)
	}
	if out := c.do("POST", "/api/v1/chats/2/messages", `{"modelId":"source:1","text":"x"}`).Body.String(); !strings.Contains(out, "Es ist 4.") {
		t.Errorf("after a failure: %s", out)
	}

	// One answer needs no summary, none is an error.
	if out := ask(`["source:2","source:1","source:3"]`); !strings.Contains(out, "event: text\ndata: {\"text\":\"Es ist 4.\"}") || len(asked) != 0 {
		t.Errorf("one good answer: %s", out)
	}
	if out := ask(`["source:1","source:3","source:99"]`); !strings.Contains(out, "no_team_answer") {
		t.Errorf("no good answer: %s", out)
	}

	// A stop keeps what the members have written.
	go ask(`["source:1","source:1","source:4"]`)
	for range 200 {
		if a := s.answers.of(1); a != nil {
			a.mu.Lock()
			ready := len(a.parts) == 2 && a.parts[1].Text != "" && len(a.ended) == 1
			a.mu.Unlock()
			if ready {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	c.want("stop", 200, c.do("POST", "/api/v1/chats/1/stop", "{}"))
	for range 100 {
		if !stored().Answering {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if v := stored().Messages; v[len(v)-1].Text != noSummary || v[len(v)-1].Parts[0].Text != "Es ist 4." || v[len(v)-1].Parts[1].Text != "Anfang " {
		t.Errorf("after a stop: %+v", v[len(v)-1])
	}
}
