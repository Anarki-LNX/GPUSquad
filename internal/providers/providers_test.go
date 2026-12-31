// Tests both forms against invented providers.
package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kiserver/internal/core"
)

func TestBothForms(t *testing.T) {
	var got string
	var header http.Header
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got, header = string(b), r.Header
		if r.URL.Path == "/messages" {
			io.WriteString(w, `{"content":[{"type":"text","text":"gut"},{"type":"tool_use","id":"t1","name":"read_file","input":{"path":"a"}}]}`)
		} else {
			io.WriteString(w, `{"choices":[{"message":{"content":"gut","tool_calls":[{"id":"t1","function":{"name":"read_file","arguments":"{\"path\":\"a\"}"}}]}}]}`)
		}
	}))
	defer s.Close()
	turns := []Turn{{Role: "system", Text: "sys"}, {Role: "user", Text: "hallo"}, {Role: "assistant", Calls: []Call{{"c1", "x", json.RawMessage(`{"a":1}`)}, {"c2", "y", json.RawMessage(`kaputt`)}}}, {Role: "tool", ResultOf: "c1", Text: "eins"}, {Role: "tool", ResultOf: "c2", Text: "zwei"}}
	for _, kind := range []string{"openai", "anthropic"} {
		a, err := Remote{Kind: kind, URL: s.URL + "/", Key: "geheim", Model: "m"}.Next(t.Context(), turns, []Tool{{Name: "read_file", Schema: map[string]any{"type": "object"}}})
		if err != nil || a.Text != "gut" || len(a.Calls) != 1 || a.Calls[0].Name != "read_file" || string(a.Calls[0].Input) != `{"path":"a"}` {
			t.Errorf("%s: %+v %v", kind, a, err)
		}
		if kind == "openai" && header.Get("Authorization") != "Bearer geheim" || kind == "anthropic" && (header.Get("x-api-key") != "geheim" || header.Get("Authorization") != "") {
			t.Errorf("%s: wrong header %v", kind, header)
		}
	}
	var body struct {
		System   string
		Messages []struct {
			Role    string
			Content []map[string]any
		}
	}
	json.Unmarshal([]byte(got), &body)
	if body.System != "sys" || len(body.Messages) != 3 || len(body.Messages[2].Content) != 2 {
		t.Errorf("results of one step belong in one message: %s", got)
	}
}

func TestStream(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/messages" {
			io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"hm\"}}\n\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"gut\"}}\n\ndata: {\"type\":\"message_stop\"}\n\n")
		} else {
			io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"hm\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"gut\"}}]}\n\ndata: [DONE]\n\n")
		}
	}))
	defer s.Close()
	for _, kind := range []string{"compatible", "anthropic"} {
		got := ""
		if _, _, err := (Remote{Kind: kind, URL: s.URL}).Talk(t.Context(), []Turn{{Role: "user", Text: "x"}}, nil, func(k, text string) {
			if k != "" {
				got += k + ":" + text + " "
			}
		}); err != nil || got != "thinking:hm text:gut " {
			t.Errorf("%s: %q %v", kind, got, err)
		}
	}
}

func TestKeyDoesNotTravel(t *testing.T) {
	leaked := false
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { leaked = true }))
	defer other.Close()
	s := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	defer s.Close()
	if _, err := (Remote{URL: s.URL, Key: "geheim"}).Next(t.Context(), nil, nil); !errors.Is(err, core.ErrUnreachable) || leaked {
		t.Error("a redirect was followed", err)
	}
	for _, bad := range []string{"file:///etc/passwd", "https://", "https://a:b@c", "gopher://x", "https://x/?a=b"} {
		if CheckURL(bad) == nil {
			t.Error("accepted", bad)
		}
	}
	denied := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "geheim", 401) }))
	defer denied.Close()
	if err := (Remote{URL: denied.URL, Key: "geheim"}).Test(t.Context()); !errors.Is(err, ErrWrongKey) || strings.Contains(err.Error(), "geheim") {
		t.Error(err)
	}
}

type engine struct {
	asked  map[string]any
	answer string
}

func (e *engine) Complete(_ context.Context, _ string, body map[string]any) (*http.Response, error) {
	e.asked = body
	return &http.Response{Body: io.NopCloser(strings.NewReader(e.answer))}, nil
}

func TestLocalStream(t *testing.T) {
	e := &engine{answer: `data: {"choices":[{"delta":{"role":"assistant","content":null}}]}

data: {"choices":[{"delta":{"content":"Ich "}}]}

data: {"choices":[{"delta":{"content":"schreibe."}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"write_file","arguments":"{\"path\":"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"x\"}"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":1,"function":{"name":"list_files","arguments":"{}"}}]}}]}

data: [DONE]

`}
	turn, err := Local{"m", e}.Next(t.Context(), []Turn{{Role: "user", Text: "x"}}, nil)
	if err != nil || e.asked["stream"] != true || turn.Text != "Ich schreibe." || len(turn.Calls) != 2 || string(turn.Calls[0].Input) != `{"path":"x"}` || turn.Calls[0].ID != "a" || turn.Calls[1].Name != "list_files" || turn.Calls[1].ID == "" {
		t.Errorf("%+v %v", turn, err)
	}
	if _, err := (Local{"m", &engine{answer: "data: {\"choices\":[]}\n\n"}}).Next(t.Context(), nil, nil); err == nil {
		t.Error("an answer that breaks off is not complete")
	}
}

func TestExternalStreams(t *testing.T) {
	const openai = `data: {"choices":[{"delta":{"content":"gut"}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"t1","function":{"name":"read_file","arguments":"{\"path\":\"a\"}"}}]}}]}

data: {"choices":[],"usage":{"prompt_tokens":7,"completion_tokens":3}}

data: [DONE]

`
	const claude = `event: message_start
data: {"type":"message_start","message":{"usage":{"input_tokens":7}}}

data: {"type":"content_block_start","index":0,"content_block":{"type":"text"}}

data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"gut"}}

data: {"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"t1","name":"read_file"}}

data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"path\":"}}

data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"\"a\"}"}}

data: {"type":"message_delta","usage":{"output_tokens":3}}

data: {"type":"message_stop"}

`
	for kind, answer := range map[string]string{"openai": openai, "anthropic": claude} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
			io.WriteString(w, answer)
		}))
		pieces := 0
		var used Usage
		a, err := Remote{Kind: kind, URL: s.URL, Piece: func() { pieces++ }, Used: func(u Usage, _ error) { used = u }}.Next(t.Context(), []Turn{{Role: "user", Text: "x"}}, nil)
		if err != nil || a.Text != "gut" || len(a.Calls) != 1 || a.Calls[0].ID != "t1" || string(a.Calls[0].Input) != `{"path":"a"}` || pieces < 2 || used.In != 7 || used.Out != 3 {
			t.Errorf("%s: %+v %v, %d pieces, %+v", kind, a, err, pieces, used)
		}
		s.Close()
	}
}
