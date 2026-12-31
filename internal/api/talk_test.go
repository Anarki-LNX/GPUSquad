package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"kiserver/internal/agent"
	"kiserver/internal/providers"
	"kiserver/internal/secret"
)

func TestTalkWithTheManager(t *testing.T) {
	s, c := withService(t)
	var err error
	if s.Secrets, err = secret.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	c.h = s.Handler() // sources need the secrets
	var mu sync.Mutex
	var asked []string
	hold := make(chan struct{})
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		asked = append(asked, string(b))
		mu.Unlock()
		if strings.Contains(string(b), "warte bitte") {
			<-hold
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"Gern."}}]}`)
	}))
	t.Cleanup(ai.Close)
	c.want("source", 200, c.do("POST", "/api/v1/sources", `{"kind":"compatible","name":"Fern","url":"`+ai.URL+`","key":"x","model":"m"}`))
	c.want("create", 200, c.do("POST", "/api/v1/projects", `{"name":"Probe","goal":"Testen"}`))
	c.want("open", 200, c.do("PATCH", "/api/v1/projects/probe", `{"external":true}`))
	c.want("manager", 200, c.do("PUT", "/api/v1/roles", `{"project":"probe","role":"manager","brain":"source:1"}`))
	const talk = "/api/v1/projects/probe/talk"

	// listen reads the conversation until it has seen a number of ends.
	listen := func(ends int) (kinds []string) {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Host = "127.0.0.1:8090"
			c.h.ServeHTTP(w, r)
		}))
		defer server.Close()
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, "GET", server.URL+talk, nil)
		req.AddCookie(c.cookie)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var rest string
		buffer := make([]byte, 4096)
		for {
			n, err := res.Body.Read(buffer)
			rest += string(buffer[:n])
			for {
				event, more, ok := strings.Cut(rest, "\n\n")
				if !ok {
					break
				}
				rest = more
				if data, ok := strings.CutPrefix(event, "event: entry\ndata: "); ok {
					var e talkEntry
					if err := json.Unmarshal([]byte(data), &e); err != nil {
						t.Fatal(err)
					}
					kinds = append(kinds, e.Kind)
					if e.Kind == "end" {
						if ends--; ends == 0 {
							return kinds
						}
					}
				}
			}
			if err != nil {
				t.Fatalf("ended after %v: %v", kinds, err)
			}
		}
	}
	c.want("first", 200, c.do("POST", talk, `{"text":"Hallo, ich bin Anna"}`))
	if got := strings.Join(listen(1), " "); got != "user text end" {
		t.Errorf("entries: %s", got)
	}
	c.want("second", 200, c.do("POST", talk, `{"text":"warte bitte"}`))
	c.want("busy", 409, c.do("POST", talk, `{"text":"noch etwas"}`))
	c.want("not now", 409, c.do("POST", "/api/v1/projects/probe/fresh", ""))
	if w := c.do("GET", "/api/v1/projects", ""); !strings.Contains(w.Body.String(), `"waiting":false`) || strings.Contains(w.Body.String(), `"runId":""`) {
		t.Errorf("the page must see the work: %s", w.Body)
	}
	close(hold)
	listen(2)
	mu.Lock()
	if last := asked[len(asked)-1]; !strings.Contains(last, "ich bin Anna") || !strings.Contains(last, `"content":"Gern."`) {
		t.Errorf("the manager must know the conversation: %s", last)
	}
	mu.Unlock()
	c.want("fresh", 200, c.do("POST", "/api/v1/projects/probe/fresh", ""))
	c.want("third", 200, c.do("POST", talk, `{"text":"Neu"}`))
	listen(3)
	mu.Lock()
	if last := asked[len(asked)-1]; strings.Contains(last, "Anna") {
		t.Errorf("a new conversation begins empty: %s", last)
	}
	mu.Unlock()
	c.want("nothing to stop", 404, c.do("POST", "/api/v1/projects/probe/stop", ""))

	// After a restart nothing may look as if it still went on.
	s.Store.DB.Exec("INSERT INTO talk (user_id,project,at,kind,data) VALUES (1,'probe',1,'order','{}')")
	s.Handler()
	var kind, data string
	if err := s.Store.DB.QueryRow("SELECT kind,data FROM talk ORDER BY id DESC LIMIT 1").Scan(&kind, &data); err != nil || kind != "end" || !strings.Contains(data, "interrupted") {
		t.Errorf("%s %s %v", kind, data, err)
	}
	other := &client{t: t, h: c.h}
	c.want("bert has no right", 200, other.do("POST", "/api/v1/login", `{"name":"bert","password":"`+password+`"}`))
	c.want("foreign", 403, other.do("GET", talk, ""))
}

func TestPastIsShort(t *testing.T) {
	entry := func(kind string, data map[string]any) talkEntry {
		b, _ := json.Marshal(data)
		return talkEntry{Kind: kind, Data: b}
	}
	list := []talkEntry{entry("user", map[string]any{"text": "alt"}), entry("cut", nil), entry("text", map[string]any{"text": "ohne Frage", "role": agent.Manager})}
	for range 20 {
		list = append(list, entry("user", map[string]any{"text": strings.Repeat("a", 5000)}), entry("text", map[string]any{"text": "vom Arbeiter", "role": agent.Worker, "order": 1}),
			entry("result", map[string]any{"order": 1, "title": "Seite", "state": "open"}), entry("text", map[string]any{"text": "gut", "role": agent.Manager}))
	}
	turns := past(list)
	size := 0
	for i, turn := range turns {
		size += len(turn.Text)
		if want := []string{"user", "assistant"}[i%2]; turn.Role != want {
			t.Fatalf("turn %d is %s", i, turn.Role)
		}
	}
	if size > talkPast || size < 9000 || !strings.Contains(turns[0].Text, "nicht fertig geworden") || strings.Contains(turns[0].Text, "Arbeiter") {
		t.Errorf("%d characters, %+v", size, turns[0])
	}
	if got := past(list[:3]); len(got) != 0 {
		t.Errorf("%+v", []providers.Turn(got))
	}
}
