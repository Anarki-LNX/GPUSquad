// Package providers talks to language models in the two usual forms: OpenAI
// (also llama-server and many others) and Anthropic. Both appear the same to
// the rest of the program.
package providers

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"kiserver/internal/core"
)

var (
	// ErrWrongKey means that the provider refuses the key.
	ErrWrongKey = errors.New("wrong_key")
	// ErrLimit means too many requests, or no credit.
	ErrLimit = errors.New("provider_limit")
	// ErrRefused means that the provider does not accept the request.
	ErrRefused = errors.New("provider_refused")
)

// Refusal is an error with the words of the provider. People need them: only
// the provider knows whether credit, a permission or a model is missing.
type Refusal struct {
	Kind   error
	Detail string
}

func (r *Refusal) Error() string { return r.Kind.Error() + ": " + r.Detail }

// Unwrap lets errors.Is find the kind.
func (r *Refusal) Unwrap() error { return r.Kind }

var likeKey = regexp.MustCompile(`\b(sk|key)-[\w*.-]+`)

// Refuse reads the message out of an answer. Parts of keys are removed.
func Refuse(kind error, status string, body []byte) error {
	var a struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
	}
	text := status
	if json.Unmarshal(body, &a) == nil {
		var inner struct{ Message string }
		if json.Unmarshal(a.Error, &inner) == nil && inner.Message != "" {
			text = inner.Message
		} else if a.Message != "" {
			text = a.Message
		}
	}
	r := []rune(likeKey.ReplaceAllString(strings.Join(strings.Fields(text), " "), "…"))
	return &Refusal{kind, string(r[:min(len(r), 400)])}
}

// Tool describes something the model may ask for. Schema is JSON Schema.
type Tool struct {
	Name, Description string
	Schema            map[string]any
}

// Call is a wish of the model.
type Call struct {
	ID, Name string
	Input    json.RawMessage
}

// Turn is one entry of the conversation: text, wishes or the result of one.
type Turn struct {
	Role     string // system, user, assistant, tool
	Text     string
	Calls    []Call
	ResultOf string // for role tool: the ID of the call
}

// Mind answers a conversation.
type Mind interface {
	Next(ctx context.Context, turns []Turn, tools []Tool) (Turn, error)
}

// Local uses a model on this computer.
type Local struct {
	Model  string
	Engine core.Completer
}

// Room is how many tokens a conversation may have, 0: unknown.
func (l Local) Room() int {
	if e, ok := l.Engine.(interface{ Room(string) int }); ok {
		return e.Room(l.Model)
	}
	return 0
}

// Next implements Mind.
func (l Local) Next(ctx context.Context, turns []Turn, tools []Tool) (Turn, error) {
	body := openAI(turns, tools)
	body["stream"] = true
	// The card chooses the next token itself, instead of sending a number for
	// every word of the vocabulary. An engine that cannot do that ignores it.
	body["backend_sampling"] = true
	res, err := l.Engine.Complete(ctx, l.Model, body)
	if err != nil {
		return Turn{}, err
	}
	defer res.Body.Close()
	return fromStream(res.Body, func(string, string) {}, &Usage{})
}

// Request is a conversation in the form of OpenAI, for a model on this computer.
func Request(turns []Turn, tools []Tool) map[string]any {
	body := openAI(turns, tools)
	body["stream"] = true
	body["backend_sampling"] = true // see Local.Next
	return body
}

// Answer reads the streamed answer to such a request.
func Answer(body io.Reader, out func(kind, text string)) (Turn, Usage, error) {
	var use Usage
	turn, err := fromStream(body, out, &use)
	return turn, use, err
}

// Usage is what a request has cost, and what the provider says is left.
type Usage struct {
	In, Out     int64   // tokens
	Left, Limit int64   // tokens of the current time window, 0: unknown
	CutOff      bool    // there was no room for the whole answer
	Speed       float64 // tokens per second, 0 when the other side does not measure
}

// left reads the limits from the headers that providers send.
func (u *Usage) left(h http.Header) {
	read := func(names ...string) int64 {
		for _, n := range names {
			if v, err := strconv.ParseInt(h.Get(n), 10, 64); err == nil {
				return v
			}
		}
		return 0
	}
	u.Left = read("anthropic-ratelimit-tokens-remaining", "x-ratelimit-remaining-tokens")
	u.Limit = read("anthropic-ratelimit-tokens-limit", "x-ratelimit-limit-tokens")
}

// Remote is an external provider.
type Remote struct {
	Kind, URL, Key, Model string
	// Used hears the usage of every call of Next, nil: nobody listens.
	Used func(Usage, error)
	// Piece hears every piece of an answer of Next while it is written, nil: nobody.
	Piece func()
}

// CheckURL refuses addresses that cannot be a provider. Only admins may enter
// them, because the server then connects to this address.
func CheckURL(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Scheme != "https" && u.Scheme != "http" {
		return core.ErrBadRequest
	}
	return nil
}

// client never follows redirects: the key must not travel to another address.
var client = &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Model is one that a provider offers for a key.
type Model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type offer struct {
	ID, Name    string
	DisplayName string `json:"display_name"`
	Created     int64  // missing at Anthropic, which sorts itself
}

// notForText are the models of OpenAI that do not answer in a conversation.
var notForText = regexp.MustCompile(`embedding|tts|whisper|dall-e|image|audio|realtime|moderation|transcribe|sora|davinci|babbage`)

// Models asks what may be used with the key, the newest first where the
// provider says so.
func (r Remote) Models(ctx context.Context) ([]Model, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	path := "/models"
	if r.Kind == "anthropic" {
		path += "?limit=1000"
	}
	res, err := r.ask(ctx, "GET", path, nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var a struct {
		Data []offer
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(&a); err != nil {
		return nil, fmt.Errorf("%w: %v", core.ErrUnreachable, err)
	}
	slices.SortStableFunc(a.Data, func(x, y offer) int { return cmp.Compare(y.Created, x.Created) })
	list := []Model{}
	for _, m := range a.Data {
		if m.ID != "" && (r.Kind != "openai" || !notForText.MatchString(m.ID)) {
			list = append(list, Model{m.ID, cmp.Or(m.DisplayName, m.Name, m.ID)})
		}
	}
	return list, nil
}

func (r Remote) send(ctx context.Context, path string, body any) (*http.Response, error) {
	return r.ask(ctx, "POST", path, body)
}

func (r Remote) ask(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var content io.Reader // OpenAI refuses a GET with a body, even an empty one
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		content = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(r.URL, "/")+path, content)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if r.Kind == "anthropic" {
		req.Header.Set("x-api-key", r.Key)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else if r.Key != "" {
		req.Header.Set("Authorization", "Bearer "+r.Key)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", core.ErrUnreachable, err)
	}
	if res.StatusCode == http.StatusOK {
		return res, nil
	}
	defer res.Body.Close()
	text, _ := io.ReadAll(io.LimitReader(res.Body, 16<<10)) // only for the message
	kind := ErrRefused
	switch {
	case res.StatusCode == 401:
		kind = ErrWrongKey
	case res.StatusCode == 402 || res.StatusCode == 429:
		kind = ErrLimit
	case res.StatusCode >= 500 || res.StatusCode < 400: // also a redirect, which is never followed
		kind = core.ErrUnreachable
	}
	return nil, Refuse(kind, res.Status, text)
}

// Next implements Mind.
func (r Remote) Next(ctx context.Context, turns []Turn, tools []Tool) (Turn, error) {
	turn, use, err := r.Talk(ctx, turns, tools, func(string, string) {
		if r.Piece != nil {
			r.Piece()
		}
	})
	if r.Used != nil {
		r.Used(use, err)
	}
	return turn, err
}

// Talk answers a conversation piece by piece. out gets thinking and text, and an
// empty kind while a wish is written. The whole answer comes at the end.
func (r Remote) Talk(ctx context.Context, turns []Turn, tools []Tool, out func(kind, text string)) (Turn, Usage, error) {
	path, body, parse := "/chat/completions", openAI(turns, tools), fromOpenAI
	if r.Kind == "anthropic" {
		path, body, parse = "/messages", anthropic(turns, tools), fromAnthropic
	}
	body["model"], body["stream"] = r.Model, true
	if r.Kind == "openai" { // others count without being asked, or refuse the field
		body["stream_options"] = object{"include_usage": true}
	}
	var use Usage
	res, err := r.send(ctx, path, body)
	if err != nil {
		return Turn{}, use, err
	}
	defer res.Body.Close()
	use.left(res.Header)
	// Some compatible providers name the wrong type, so the first letter decides.
	in := bufio.NewReader(res.Body)
	if first, err := in.Peek(1); err == nil && first[0] != '{' {
		var turn Turn
		if r.Kind == "anthropic" {
			turn, err = fromAnthropicStream(in, out, &use)
		} else {
			turn, err = fromStream(in, out, &use)
		}
		return turn, use, err
	}
	// Others answer in one piece all the same.
	// The usage has the same place in both forms, only other names.
	var counted struct {
		Usage struct {
			In   int64 `json:"input_tokens"`
			Out  int64 `json:"output_tokens"`
			In2  int64 `json:"prompt_tokens"`
			Out2 int64 `json:"completion_tokens"`
		} `json:"usage"`
	}
	b, err := io.ReadAll(io.LimitReader(in, maxAnswer))
	if err != nil {
		return Turn{}, use, fmt.Errorf("%w: %v", core.ErrUnreachable, err)
	}
	if json.Unmarshal(b, &counted) == nil {
		use.In, use.Out = counted.Usage.In+counted.Usage.In2, counted.Usage.Out+counted.Usage.Out2
	}
	turn, err := parse(bytes.NewReader(b))
	if err == nil && turn.Text != "" {
		out("text", turn.Text)
	}
	return turn, use, err
}

// Test asks for a very short answer.
func (r Remote) Test(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err := r.Next(ctx, []Turn{{Role: "user", Text: "Antworte nur mit: ok"}}, nil)
	return err
}

type object = map[string]any

func openAI(turns []Turn, tools []Tool) object {
	messages := []object{}
	for _, t := range turns {
		m := object{"role": t.Role, "content": t.Text}
		if t.ResultOf != "" {
			m["tool_call_id"] = t.ResultOf
		}
		var calls []object
		for _, c := range t.Calls {
			calls = append(calls, object{"id": c.ID, "type": "function", "function": object{"name": c.Name, "arguments": string(c.Input)}})
		}
		if calls != nil {
			m["tool_calls"] = calls
		}
		messages = append(messages, m)
	}
	body := object{"messages": messages}
	if len(tools) > 0 {
		list := []object{}
		for _, t := range tools {
			list = append(list, object{"type": "function", "function": object{"name": t.Name, "description": t.Description, "parameters": t.Schema}})
		}
		body["tools"] = list
	}
	return body
}

const maxAnswer = 16 << 20

func fromOpenAI(body io.Reader) (Turn, error) {
	var a struct {
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(body, maxAnswer)).Decode(&a); err != nil || len(a.Choices) == 0 {
		return Turn{}, fmt.Errorf("%w: unexpected answer", core.ErrEngine)
	}
	m := a.Choices[0].Message
	t := Turn{Role: "assistant", Text: m.Content}
	for i, c := range m.ToolCalls {
		id := c.ID
		if id == "" {
			id = fmt.Sprintf("call_%d", i)
		}
		t.Calls = append(t.Calls, Call{id, c.Function.Name, json.RawMessage(c.Function.Arguments)})
	}
	return t, nil
}

func anthropic(turns []Turn, tools []Tool) object {
	messages := []object{}
	var system []string
	add := func(role string, part object) { // neighbours with the same role belong together
		if n := len(messages); n > 0 && messages[n-1]["role"] == role {
			messages[n-1]["content"] = append(messages[n-1]["content"].([]object), part)
			return
		}
		messages = append(messages, object{"role": role, "content": []object{part}})
	}
	for _, t := range turns {
		switch t.Role {
		case "system":
			system = append(system, t.Text)
		case "tool":
			add("user", object{"type": "tool_result", "tool_use_id": t.ResultOf, "content": t.Text})
		default:
			if t.Text != "" {
				add(t.Role, object{"type": "text", "text": t.Text})
			}
			for _, c := range t.Calls {
				input := c.Input
				if !json.Valid(input) {
					input = json.RawMessage("{}")
				}
				add(t.Role, object{"type": "tool_use", "id": c.ID, "name": c.Name, "input": input})
			}
		}
	}
	body := object{"messages": messages, "max_tokens": 8192}
	if system != nil {
		body["system"] = strings.Join(system, "\n\n")
	}
	if len(tools) > 0 {
		list := []object{}
		for _, t := range tools {
			list = append(list, object{"name": t.Name, "description": t.Description, "input_schema": t.Schema})
		}
		body["tools"] = list
	}
	return body
}

func fromAnthropic(body io.Reader) (Turn, error) {
	var a struct {
		Content []struct {
			Type, Text, ID, Name string
			Input                json.RawMessage
		} `json:"content"`
	}
	if err := json.NewDecoder(io.LimitReader(body, maxAnswer)).Decode(&a); err != nil {
		return Turn{}, fmt.Errorf("%w: unexpected answer", core.ErrEngine)
	}
	t := Turn{Role: "assistant"}
	for _, c := range a.Content {
		switch c.Type {
		case "text":
			t.Text += c.Text
		case "tool_use":
			t.Calls = append(t.Calls, Call{c.ID, c.Name, c.Input})
		}
	}
	return t, nil
}
