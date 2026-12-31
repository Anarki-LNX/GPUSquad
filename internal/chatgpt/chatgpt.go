// Package chatgpt lets a person use the own ChatGPT plan instead of an API key,
// with OpenAI's "Sign in with ChatGPT" for open source programs:
// https://developers.openai.com/siwc/token-sharing-open-source.md
//
// The browser usually runs on another computer than this server. OpenAI only
// returns to 127.0.0.1, so the person copies that address back by hand.
package chatgpt

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/motor"
	"kiserver/internal/providers"
)

// Errors that a person can do something about.
var (
	ErrAddress     = errors.New("chatgpt_address")      // the pasted address does not belong to this attempt
	ErrDeclined    = errors.New("chatgpt_declined")     // no permission to use the plan
	ErrLogin       = errors.New("chatgpt_login")        // signed out, a new sign-in is needed
	ErrLimit       = errors.New("chatgpt_limit")        // the plan or the limit for this program is used up
	ErrNotEligible = errors.New("chatgpt_not_eligible") // this plan or region cannot be used here
)

const (
	redirect  = "http://127.0.0.1:1455/auth/callback"
	useScope  = "chatgpt.tokens.use.direct"
	scopes    = "openid profile email offline_access resource.invoke " + useScope
	newClient = "dynamic_agent_client"
	attempts  = 15 * time.Minute
)

// Client talks to OpenAI. The addresses are replaced in tests.
type Client struct {
	Issuer, API string
	HTTP        *http.Client
}

// New returns the client for the real addresses.
func New() *Client {
	return &Client{Issuer: "https://auth.openai.com", API: "https://api.openai.com/v1",
		HTTP: &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Tokens are the secrets of one signed in account.
type Tokens struct {
	ClientID, Subject, Email string
	ID, Access, Refresh      string
	Expires                  int64 // of Access, Unix seconds
}

// Attempt is a sign-in that waits for the person to come back.
type Attempt struct {
	state, nonce, verifier string
	known                  Tokens // empty for a new account
	until                  time.Time
}

// NewHost returns the name under which OpenAI sees this installation.
func NewHost() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// Begin returns the address that the person opens in the browser.
func (c *Client) Begin(host, program string, known Tokens) (*Attempt, string) {
	a := &Attempt{state: rand.Text(), nonce: rand.Text(), verifier: rand.Text() + rand.Text(), known: known, until: time.Now().Add(attempts)}
	sum := sha256.Sum256([]byte(a.verifier))
	q := url.Values{"client_id": {newClient}, "ext_agent_host_id": {host}, "response_type": {"code"}, "redirect_uri": {redirect}, "scope": {scopes},
		"resource": {c.API}, "state": {a.state}, "nonce": {a.nonce}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}}
	if known.ClientID == "" {
		q.Set("agent_name_hint", program)
	} else {
		q.Set("client_id", known.ClientID)
		q.Set("login_hint", known.Email)
		if known.ID != "" {
			q.Set("id_token_hint", known.ID)
		}
	}
	return a, c.Issuer + "/api/accounts/authorize?" + q.Encode()
}

// Finish takes the address at which the browser has ended.
func (c *Client) Finish(ctx context.Context, a *Attempt, address string) (Tokens, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || a == nil || time.Now().After(a.until) {
		return Tokens{}, ErrAddress
	}
	q := u.Query()
	if u.Scheme+"://"+u.Host+u.Path != redirect || q.Get("state") != a.state || q.Get("iss") != "" && q.Get("iss") != c.Issuer {
		return Tokens{}, ErrAddress
	}
	if q.Get("error") != "" {
		return Tokens{}, ErrDeclined
	}
	client := a.known.ClientID
	if given := q.Get("client_id"); client == "" {
		client = given
	} else if given != "" && given != client {
		return Tokens{}, ErrAddress
	}
	if client == "" || client == newClient || q.Get("code") == "" {
		return Tokens{}, ErrAddress
	}
	t, scope, err := c.token(ctx, url.Values{"grant_type": {"authorization_code"}, "client_id": {client}, "code": {q.Get("code")}, "code_verifier": {a.verifier}, "redirect_uri": {redirect}, "resource": {c.API}})
	if errors.Is(err, ErrLogin) {
		return Tokens{}, ErrAddress // the code is used up or too old
	}
	if err != nil {
		return Tokens{}, err
	}
	t.ClientID = client
	if t.Subject, t.Email, err = c.identity(ctx, t.ID, client, a.nonce); err != nil {
		return Tokens{}, err
	}
	if a.known.Subject != "" && a.known.Subject != t.Subject {
		return Tokens{}, ErrAddress // somebody else has signed in
	}
	if !slices.Contains(strings.Fields(scope), useScope) {
		return Tokens{}, ErrDeclined
	}
	return t, nil
}

// Refresh exchanges the tokens for new ones. The old ones are invalid afterwards.
func (c *Client) Refresh(ctx context.Context, old Tokens) (Tokens, error) {
	t, _, err := c.token(ctx, url.Values{"grant_type": {"refresh_token"}, "client_id": {old.ClientID}, "refresh_token": {old.Refresh}, "resource": {c.API}})
	if err != nil {
		return old, err
	}
	t.ClientID, t.Subject, t.Email = old.ClientID, old.Subject, old.Email
	if t.Refresh == "" {
		t.Refresh = old.Refresh
	}
	if t.ID == "" {
		t.ID = old.ID
	}
	return t, nil
}

// Revoke signs out at OpenAI.
func (c *Client) Revoke(ctx context.Context, t Tokens) error {
	res, err := c.form(ctx, "/api/accounts/oauth/revoke", url.Values{"token": {t.Refresh}, "token_type_hint": {"refresh_token"}, "client_id": {t.ClientID}})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("%w: %s", core.ErrUnreachable, res.Status)
	}
	return nil
}

func (c *Client) form(ctx context.Context, path string, v url.Values) (*http.Response, error) {
	r, err := http.NewRequestWithContext(ctx, "POST", c.Issuer+path, strings.NewReader(v.Encode()))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.HTTP.Do(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", core.ErrUnreachable, err)
	}
	return res, nil
}

func (c *Client) token(ctx context.Context, v url.Values) (t Tokens, scope string, err error) {
	res, err := c.form(ctx, "/api/accounts/oauth/token", v)
	if err != nil {
		return t, "", err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return t, "", fmt.Errorf("%w: %v", core.ErrUnreachable, err)
	}
	if res.StatusCode != 200 {
		// The message can name the problem but never contains a token.
		if res.StatusCode == 400 || res.StatusCode == 401 {
			return t, "", fmt.Errorf("%w: %.200s", ErrLogin, body)
		}
		return t, "", fmt.Errorf("%w: %s", core.ErrUnreachable, res.Status)
	}
	var a struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		ID      string `json:"id_token"`
		Expires int64  `json:"expires_in"`
		Scope   string `json:"scope"`
	}
	if json.Unmarshal(body, &a) != nil || a.Access == "" {
		return t, "", fmt.Errorf("%w: unexpected token answer", core.ErrUnreachable)
	}
	return Tokens{ID: a.ID, Access: a.Access, Refresh: a.Refresh, Expires: time.Now().Unix() + a.Expires}, a.Scope, nil
}

// identity checks the signature and the content of an ID token.
func (c *Client) identity(ctx context.Context, token, client, nonce string) (subject, email string, err error) {
	bad := fmt.Errorf("%w: ID token is not valid", ErrAddress)
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", "", bad
	}
	part := func(i int) []byte {
		b, _ := base64.RawURLEncoding.DecodeString(parts[i]) // wrong text fails the checks below
		return b
	}
	var head struct{ Alg, Kid string }
	if json.Unmarshal(part(0), &head) != nil || head.Alg != "RS256" {
		return "", "", bad
	}
	key, err := c.key(ctx, head.Kid)
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], part(2)) != nil {
		return "", "", bad
	}
	var claims struct {
		Iss, Sub, Email, Nonce string
		Aud                    any
		Exp                    int64
	}
	if json.Unmarshal(part(1), &claims) != nil {
		return "", "", bad
	}
	audience := claims.Aud == client
	if list, ok := claims.Aud.([]any); ok {
		audience = slices.Contains(list, any(client))
	}
	if claims.Iss != c.Issuer || !audience || claims.Nonce != nonce || claims.Sub == "" || time.Now().Unix() > claims.Exp+60 {
		return "", "", bad
	}
	return claims.Sub, claims.Email, nil
}

func (c *Client) key(ctx context.Context, id string) (*rsa.PublicKey, error) {
	r, err := http.NewRequestWithContext(ctx, "GET", c.Issuer+"/.well-known/jwks.json", nil)
	if err != nil {
		return nil, err
	}
	res, err := c.HTTP.Do(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", core.ErrUnreachable, err)
	}
	defer res.Body.Close()
	var set struct {
		Keys []struct{ Kid, Kty, N, E string }
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&set); err != nil {
		return nil, fmt.Errorf("%w: %v", core.ErrUnreachable, err)
	}
	for _, k := range set.Keys {
		n, err1 := base64.RawURLEncoding.DecodeString(k.N)
		e, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if k.Kid == id && k.Kty == "RSA" && err1 == nil && err2 == nil && len(e) <= 4 && len(n) >= 256 {
			return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}, nil
		}
	}
	return nil, fmt.Errorf("%w: unknown key of the ID token", ErrAddress)
}

// Model can be chosen for a conversation.
type Model struct {
	Slug string `json:"slug"`
	Name string `json:"display_name"`
}

// Models asks what this account may use.
func (c *Client) Models(ctx context.Context, access string) ([]Model, error) {
	res, err := c.call(ctx, "GET", "/models", access, nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var a struct {
		Models []struct {
			Model
			Visibility string
		}
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&a); err != nil {
		return nil, fmt.Errorf("%w: %v", core.ErrUnreachable, err)
	}
	list := []Model{}
	for _, m := range a.Models {
		if m.Visibility == "list" {
			list = append(list, m.Model)
		}
	}
	return list, nil
}

func (c *Client) call(ctx context.Context, method, path, access string, body any) (*http.Response, error) {
	var content io.Reader // OpenAI refuses a GET with a body, even an empty one
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		content = bytes.NewReader(b)
	}
	r, err := http.NewRequestWithContext(ctx, method, c.API+path, content)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+access)
	res, err := c.HTTP.Do(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", core.ErrUnreachable, err)
	}
	if res.StatusCode == 200 {
		return res, nil
	}
	defer res.Body.Close()
	text, _ := io.ReadAll(io.LimitReader(res.Body, 2000)) // only for the message
	var a struct{ Error struct{ Code string } }
	json.Unmarshal(text, &a) // some answers have another form, then only the status counts
	return nil, problem(a.Error.Code, res.StatusCode, string(text))
}

// problem translates the codes of OpenAI.
func problem(code string, status int, text string) error {
	kind := core.ErrUnreachable
	switch {
	case code == "subscription_sharing_usage_limit_exceeded" || status == 429:
		kind = ErrLimit
	case code == "subscription_sharing_user_not_eligible" || status == 403:
		kind = ErrNotEligible
	case code == "subscription_sharing_invalid_user" || status == 401:
		kind = ErrLogin
	}
	if text == "" {
		text = strings.TrimSpace(fmt.Sprint(code, " ", status))
	}
	return providers.Refuse(kind, text, []byte(text))
}

// Talk answers a conversation piece by piece, see providers.Remote.Talk.
func (c *Client) Talk(ctx context.Context, access, model string, turns []providers.Turn, tools []providers.Tool, out func(kind, text string)) (providers.Turn, providers.Usage, error) {
	var use providers.Usage
	turn := providers.Turn{Role: "assistant"}
	input, instructions := []map[string]any{}, []string{}
	for _, t := range turns {
		switch t.Role {
		case "system": // not accepted as a message here
			instructions = append(instructions, t.Text)
			continue
		case "tool":
			input = append(input, map[string]any{"type": "function_call_output", "call_id": t.ResultOf, "output": t.Text})
			continue
		}
		if t.Text != "" {
			input = append(input, map[string]any{"role": t.Role, "content": t.Text})
		}
		for _, w := range t.Calls {
			input = append(input, map[string]any{"type": "function_call", "call_id": w.ID, "name": w.Name, "arguments": string(w.Input)})
		}
	}
	body := map[string]any{"model": model, "instructions": strings.Join(instructions, "\n\n"), "input": input, "store": false, "stream": true}
	if len(tools) > 0 {
		list := []map[string]any{}
		for _, t := range tools {
			list = append(list, map[string]any{"type": "function", "name": t.Name, "description": t.Description, "parameters": t.Schema})
		}
		body["tools"] = list
	}
	res, err := c.call(ctx, "POST", "/responses", access, body)
	if err != nil {
		return turn, use, err
	}
	defer res.Body.Close()
	err = motor.Lines(res.Body, func(data []byte) (bool, error) {
		var e struct {
			Type, Delta, Code, Message string
			Item                       struct {
				Type, Name, Arguments string
				CallID                string `json:"call_id"`
			}
			Response struct {
				Error struct{ Code, Message string }
				Usage struct {
					In  int64 `json:"input_tokens"`
					Out int64 `json:"output_tokens"`
				}
			}
		}
		if string(data) == "[DONE]" {
			return true, nil
		}
		if err := json.Unmarshal(data, &e); err != nil {
			return true, fmt.Errorf("%w: %v", core.ErrUnreachable, err)
		}
		if e.Response.Usage.Out > 0 {
			use.In, use.Out = e.Response.Usage.In, e.Response.Usage.Out
		}
		switch e.Type {
		case "response.output_text.delta":
			turn.Text += e.Delta
			out("text", e.Delta)
		case "response.reasoning_summary_text.delta":
			out("thinking", e.Delta)
		case "response.output_item.done":
			if e.Item.Type == "function_call" {
				turn.Calls = append(turn.Calls, providers.Call{ID: e.Item.CallID, Name: e.Item.Name, Input: json.RawMessage(e.Item.Arguments)})
			}
		case "response.completed":
			return true, nil
		case "response.failed":
			return true, problem(e.Response.Error.Code, 0, e.Response.Error.Message)
		case "response.incomplete":
			return true, fmt.Errorf("%w: incomplete answer", core.ErrUnreachable)
		case "error":
			return true, problem(e.Code, 0, e.Message)
		}
		return false, nil
	})
	return turn, use, err
}
