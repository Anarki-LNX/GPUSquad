package providers

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestModelsOfAKey(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method != "GET" || r.URL.Path != "/models":
			w.WriteHeader(404)
		case r.ContentLength != 0: // like the real OpenAI
			w.WriteHeader(400)
		case r.Header.Get("x-api-key") == "good" && r.Header.Get("anthropic-version") != "":
			fmt.Fprint(w, `{"data":[{"id":"claude-b","display_name":"Claude B"},{"id":"claude-a","display_name":"Claude A"}]}`)
		case r.Header.Get("Authorization") == "Bearer good":
			fmt.Fprint(w, `{"data":[{"id":"old","created":1},{"id":"text-embedding-3","created":9},{"id":"new","created":5}]}`)
		default:
			w.WriteHeader(401)
		}
	}))
	defer s.Close()
	for kind, want := range map[string]string{"anthropic": "[{claude-b Claude B} {claude-a Claude A}]", "openai": "[{new new} {old old}]"} {
		if got, err := (Remote{Kind: kind, URL: s.URL, Key: "good"}).Models(t.Context()); err != nil || fmt.Sprint(got) != want {
			t.Errorf("%s: %v %v", kind, got, err)
		}
		if _, err := (Remote{Kind: kind, URL: s.URL, Key: "bad"}).Models(t.Context()); !errors.Is(err, ErrWrongKey) {
			t.Errorf("%s with a wrong key: %v", kind, err)
		}
	}
}
