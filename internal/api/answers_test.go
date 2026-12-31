package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/lookup"
	"kiserver/internal/providers"
	"kiserver/internal/secret"
)

// The database gives numbers out again. An answer for somebody who is deleted
// must never land in the conversation that gets the number next.
func TestAnswerStaysWithItsOwner(t *testing.T) {
	s, _ := newServer(t, true)
	var err error
	if s.Secrets, err = secret.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\n", say("geheim"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(slow.Close)
	if _, err := s.Store.DB.Exec("INSERT INTO sources (id,kind,name,url,model,secret,hint) VALUES (1,'compatible','x',?,'m',?,'')", slow.URL, s.Secrets.Seal("", slow.URL)); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	enter := func(name string) *client {
		c := &client{t: t, h: h}
		c.want("login", 200, c.do("POST", "/api/v1/login", `{"name":"`+name+`","password":"`+password+`"}`))
		return c
	}
	admin, bert := enter("admin"), enter("bert")
	begin := func() {
		bert.want("new", 200, bert.do("POST", "/api/v1/chats", "{}"))
		go bert.do("POST", "/api/v1/chats/1/messages", `{"modelId":"source:1","text":"x"}`)
		for range 400 {
			if a := s.answers.of(1); a != nil {
				a.mu.Lock()
				ready := a.text.Len() > 0
				a.mu.Unlock()
				if ready {
					return
				}
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("the answer never began")
	}
	messages := func(c *client) string {
		c.want("new", 200, c.do("POST", "/api/v1/chats", "{}"))
		var v struct{ Messages []chatMessage }
		b := c.do("GET", "/api/v1/chats/1", "").Body
		text := b.String()
		if err := json.Unmarshal([]byte(text), &v); err != nil || len(v.Messages) != 0 {
			t.Errorf("a new conversation is empty: %s %v", text, err)
		}
		return text
	}

	begin()
	bert.want("delete the conversation", 200, bert.do("DELETE", "/api/v1/chats/1", "{}"))
	if s.answers.of(1) != nil {
		t.Error("its answer has ended before")
	}
	messages(bert)
	bert.want("again", 200, bert.do("DELETE", "/api/v1/chats/1", "{}"))

	begin()
	admin.want("delete the person", 200, admin.do("DELETE", "/api/v1/users/2", "{}"))
	if s.answers.of(1) != nil {
		t.Error("the answer has ended before")
	}
	if strings.Contains(messages(admin), "geheim") {
		t.Error("somebody else reads it")
	}
	if len(s.answers.closed) != 0 {
		t.Error("deleted ones must not block anybody", s.answers.closed)
	}

	release, err := s.answers.still(1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if out := admin.do("POST", "/api/v1/chats/1/messages", `{"modelId":"source:1","text":"x"}`).Body.String(); !strings.Contains(out, core.ErrAnswering.Error()) {
		t.Errorf("nothing begins while a person is being deleted: %s", out)
	}
	release()
}

func TestDesk(t *testing.T) {
	const address = "https://example.org/"
	d := &desk{web: true, known: map[string]bool{address: true}, pages: map[string]lookup.Page{address: {Text: strings.Repeat("a", pageChars+5)}}}
	read := func(part string) string {
		out, _ := d.do(t.Context(), providers.Call{Name: "read_page", Input: []byte(`{"url":"` + address + `","part":` + part + `}`)})
		return out
	}
	for part, want := range map[string]string{"0": "Es geht weiter, mit part 2", "-1e300": "Es geht weiter, mit part 2", "2.0": "\naaaaa", "3": "kein weiterer", "1500000000000000": "kein weiterer", "1e300": "kein weiterer"} {
		if out := read(part); !strings.Contains(out, want) {
			t.Errorf("part %s: %.200s", part, out)
		}
	}
	sum := func(formula string) (string, *step) {
		b, _ := json.Marshal(map[string]string{"formula": formula})
		return d.do(t.Context(), providers.Call{Name: "calculate", Input: b})
	}
	if out, x := sum("9*10, 9*3, 1/0"); !strings.HasPrefix(out, "9*10 = 90\n9*3 = 27\n1/0: Fehler") || x.Bad {
		t.Errorf("%q %+v", out, x)
	}
	if out, x := sum("1,5+2"); !strings.Contains(out, "with a point") || !x.Bad {
		t.Errorf("%q %+v", out, x)
	}
	// The example must not be a hint for any question we test models with.
	if b, _ := json.Marshal(atHome); strings.Contains(string(b), "0.32") {
		t.Error("the formula of a test question")
	}
}
