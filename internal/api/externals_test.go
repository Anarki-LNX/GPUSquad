package api

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"kiserver/internal/chatgpt"
	"kiserver/internal/secret"
)

// openAI plays the part of OpenAI, strict where the real one is.
type openAI struct {
	*httptest.Server
	t                   *testing.T
	key                 *rsa.PrivateKey
	challenge, nonce    string // of the last sign-in
	refresh             string // the only valid one
	seconds             int
	scope, access, fail string
	refreshes           int
}

func newOpenAI(t *testing.T) *openAI {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	o := &openAI{t: t, key: key, seconds: 3600, scope: "openid email offline_access chatgpt.tokens.use.direct"}
	b64 := base64.RawURLEncoding.EncodeToString
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/jwks.json", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{"kid": "k1", "kty": "RSA", "n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes())}}})
	})
	mux.HandleFunc("POST /api/accounts/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		switch {
		case r.Form.Get("client_id") != "oaiapp_1",
			r.Form.Get("grant_type") == "authorization_code" && (r.Form.Get("code") != "good" || b64(sum[:]) != o.challenge),
			r.Form.Get("grant_type") == "refresh_token" && r.Form.Get("refresh_token") != o.refresh:
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":"invalid_grant"}`)
			return
		}
		if r.Form.Get("grant_type") == "refresh_token" {
			o.refreshes++
		}
		o.refresh, o.access = "r-"+rand.Text(), "a-"+rand.Text()
		head := b64([]byte(`{"alg":"RS256","kid":"k1"}`)) + "." + b64(fmt.Appendf(nil, `{"iss":%q,"aud":"oaiapp_1","sub":"user-1","email":"bert@example.com","nonce":%q,"exp":%d}`, o.URL, o.nonce, time.Now().Unix()+600))
		digest := sha256.Sum256([]byte(head))
		sig, _ := rsa.SignPKCS1v15(nil, key, crypto.SHA256, digest[:])
		json.NewEncoder(w).Encode(map[string]any{"access_token": o.access, "refresh_token": o.refresh, "id_token": head + "." + b64(sig), "expires_in": o.seconds, "scope": o.scope})
	})
	mux.HandleFunc("POST /api/accounts/oauth/revoke", func(http.ResponseWriter, *http.Request) { _ = o })
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength != 0 { // like the real one
			w.WriteHeader(400)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+o.access {
			w.WriteHeader(401)
			return
		}
		fmt.Fprint(w, `{"models":[{"slug":"gpt-x","display_name":"GPT X","visibility":"list"},{"slug":"old","display_name":"Old","visibility":"hide"}]}`)
	})
	mux.HandleFunc("POST /v1/responses", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "Bearer "+o.access || !strings.Contains(string(b), `"store":false`) || strings.Contains(string(b), `"role":"system"`) {
			w.WriteHeader(401)
			return
		}
		if o.fail != "" {
			fmt.Fprintf(w, "data: {\"type\":\"response.failed\",\"response\":{\"error\":{\"code\":%q}}}\n\n", o.fail)
			return
		}
		fmt.Fprint(w, "event: x\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"Hallo \"}\n\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"Bert\"}\n\ndata: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":12,\"output_tokens\":3}}}\n\n")
	})
	o.Server = httptest.NewServer(mux)
	t.Cleanup(o.Close)
	return o
}

func TestChatGPTPlan(t *testing.T) {
	o := newOpenAI(t)
	s, _ := newServer(t, true)
	box, err := secret.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.Secrets, s.ChatGPT = box, &chatgpt.Client{Issuer: o.URL, API: o.URL + "/v1", HTTP: o.Client()}
	h := s.Handler()
	c, other := &client{t: t, h: h}, &client{t: t, h: h}
	c.want("login", 200, c.do("POST", "/api/v1/login", `{"name":"bert","password":"`+password+`"}`))
	other.want("login", 200, other.do("POST", "/api/v1/login", `{"name":"admin","password":"`+password+`"}`))

	begin := func(body string) url.Values {
		var a struct{ URL string }
		json.Unmarshal(c.do("POST", "/api/v1/chatgpt/login", body).Body.Bytes(), &a)
		u, err := url.Parse(a.URL)
		if err != nil || !strings.HasPrefix(a.URL, o.URL+"/api/accounts/authorize?") {
			t.Fatal(a.URL, err)
		}
		o.challenge, o.nonce = u.Query().Get("code_challenge"), u.Query().Get("nonce")
		return u.Query()
	}
	finish := func(name string, code int, address string) {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"address": address})
		c.want(name, code, c.do("POST", "/api/v1/chatgpt/finish", string(b)))
	}
	back := "http://127.0.0.1:1455/auth/callback?client_id=oaiapp_1&code=good&state="

	finish("without a beginning", 400, back+"x")
	q := begin("{}")
	host := q.Get("ext_agent_host_id")
	if q.Get("client_id") != "dynamic_agent_client" || q.Get("agent_name_hint") != "kiserver" || !strings.HasPrefix(host, "urn:uuid:") || !strings.Contains(q.Get("scope"), "chatgpt.tokens.use.direct") {
		t.Errorf("wrong request: %v", q)
	}
	finish("foreign state", 400, back+"wrong")
	finish("foreign address", 400, "http://evil.example/auth/callback?client_id=oaiapp_1&code=good&state="+q.Get("state"))
	finish("declined", 409, "http://127.0.0.1:1455/auth/callback?error=access_denied&state="+q.Get("state"))
	good := o.nonce
	o.nonce = "another"
	finish("ID token of another sign-in", 400, back+q.Get("state"))
	o.nonce = good
	finish("good", 200, back+q.Get("state")+"\n")
	if b := c.do("GET", "/api/v1/chatgpt", "").Body.String(); !strings.Contains(b, "bert@example.com") || strings.Contains(b, o.refresh) || strings.Contains(b, o.access) {
		t.Errorf("the account without its secrets: %s", b)
	}
	if b := c.do("GET", "/api/v1/chatgpt/models", "").Body.String(); !strings.Contains(b, `"chatgpt:1:gpt-x"`) || strings.Contains(b, "old") {
		t.Errorf("only models meant for display: %s", b)
	}

	if b := c.do("POST", "/api/v1/chatgpt/1/test", "{}").Body.String(); !strings.Contains(b, `"ok":true`) {
		t.Errorf("test: %s", b)
	}
	other.want("testing a foreign account", 404, other.do("POST", "/api/v1/chatgpt/1/test", "{}"))

	ask := func(who *client, chat string) string {
		who.want("new", 200, who.do("POST", "/api/v1/chats", "{}"))
		return who.do("POST", "/api/v1/chats/"+chat+"/messages", `{"modelId":"chatgpt:1:gpt-x","text":"hallo"}`).Body.String()
	}
	if b := ask(c, "1"); !strings.Contains(b, "Hallo ") || !strings.Contains(b, "event: done") {
		t.Errorf("answer: %s", b)
	}
	if b := ask(other, "2"); !strings.Contains(b, "not_found") {
		t.Errorf("nobody else may use the plan, not even an admin: %s", b)
	}
	var list []external
	json.Unmarshal(c.do("GET", "/api/v1/externals", "").Body.Bytes(), &list)
	if len(list) != 1 || list[0].Today != (sum{1, 12, 3}) || list[0].Month != (sum{1, 12, 3}) || list[0].Running != 0 || list[0].At == 0 {
		t.Errorf("usage: %+v", list)
	}
	if b := other.do("GET", "/api/v1/externals", "").Body.String(); strings.Contains(b, "bert") {
		t.Errorf("accounts are private: %s", b)
	}

	o.fail = "subscription_sharing_usage_limit_exceeded"
	if b := c.do("POST", "/api/v1/chats/1/messages", `{"modelId":"chatgpt:1:gpt-x","text":"mehr"}`).Body.String(); !strings.Contains(b, "chatgpt_limit") {
		t.Errorf("limit: %s", b)
	}
	o.fail, o.seconds = "", 10 // nearly expired: every use has to renew
	q = begin(`{"id":1}`)
	if q.Get("client_id") != "oaiapp_1" || q.Get("ext_agent_host_id") != host || q.Get("id_token_hint") == "" || q.Get("agent_name_hint") != "" {
		t.Errorf("signing in again: %v", q)
	}
	finish("again", 200, "http://127.0.0.1:1455/auth/callback?code=good&state="+q.Get("state"))
	for range 2 {
		if b := c.do("POST", "/api/v1/chats/1/messages", `{"modelId":"chatgpt:1:gpt-x","text":"weiter"}`).Body.String(); !strings.Contains(b, "event: done") {
			t.Errorf("after renewing: %s", b)
		}
	}
	if o.refreshes != 2 {
		t.Errorf("%d renewals", o.refreshes)
	}
	o.refresh = "revoked elsewhere"
	if b := c.do("POST", "/api/v1/chats/1/messages", `{"modelId":"chatgpt:1:gpt-x","text":"weiter"}`).Body.String(); !strings.Contains(b, "chatgpt_login") {
		t.Errorf("signed out: %s", b)
	}
	if b := c.do("GET", "/api/v1/chatgpt", "").Body.String(); !strings.Contains(b, `"active":false`) {
		t.Errorf("must be shown as signed out: %s", b)
	}
	if b := c.do("POST", "/api/v1/chatgpt/1/test", "{}").Body.String(); !strings.Contains(b, "chatgpt_login") {
		t.Errorf("test while signed out: %s", b)
	}
	other.want("foreign account", 404, other.do("DELETE", "/api/v1/chatgpt/1", "{}"))
	c.want("delete", 200, c.do("DELETE", "/api/v1/chatgpt/1", "{}"))
	if b := c.do("GET", "/api/v1/externals", "").Body.String(); strings.TrimSpace(b) != "[]" {
		t.Errorf("nothing may stay: %s", b)
	}
}
