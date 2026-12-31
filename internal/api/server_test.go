// Tests who may do what. Every address is tried without login.
package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"kiserver/internal/auth"
	"kiserver/internal/simulation"
	"kiserver/internal/store"
)

const password = "ein langes Passwort"

type client struct {
	t      *testing.T
	h      http.Handler
	cookie *http.Cookie
}

func newServer(t *testing.T, login bool) (*Server, http.Handler) {
	t.Helper()
	sim, err := simulation.New("five", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Backend: sim, Web: fstest.MapFS{"index.html": {Data: []byte("ui")}}, Hosts: func() []string { return []string{"localhost", "127.0.0.1"} }}
	if login {
		if s.Store, err = store.Open(filepath.Join(t.TempDir(), "a.db")); err != nil {
			t.Fatal(err)
		}
		s.Auth = auth.New(s.Store, time.Now)
		s.Auth.Create("admin", password, "admin", true)
		s.Auth.Create("bert", password, "user", false)
	}
	return s, s.Handler()
}

func (c *client) do(method, path, body string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = "127.0.0.1:8090"
	for i := 0; i+1 < len(header); i += 2 {
		if header[i] == "Host" {
			r.Host = header[i+1]
		}
		r.Header.Set(header[i], header[i+1])
	}
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	for _, k := range w.Result().Cookies() {
		c.cookie = k
	}
	return w
}

func (c *client) want(name string, code int, w *httptest.ResponseRecorder) {
	c.t.Helper()
	if w.Code != code {
		c.t.Errorf("%s: got %d, want %d (%s)", name, w.Code, code, w.Body)
	}
}

func TestSimulationWithoutLogin(t *testing.T) {
	_, h := newServer(t, false)
	c := &client{t: t, h: h}
	const load = "/api/v1/models/muse/load"
	c.want("state", 200, c.do("GET", "/api/v1/state", ""))
	c.want("ui", 200, c.do("GET", "/", ""))
	c.want("foreign host name", 403, c.do("GET", "/api/v1/state", "", "Host", "evil.example"))
	c.want("other website", 403, c.do("POST", load, "{}", "Sec-Fetch-Site", "cross-site"))
	c.want("broken body", 400, c.do("POST", load, "{"))
	c.want("unknown model", 404, c.do("POST", "/api/v1/models/x/load", "{}"))
	c.want("unknown path", 404, c.do("GET", "/api/v1/nothing", ""))
	c.want("load", 200, c.do("POST", load, "{}"))
}

func TestNothingWithoutLogin(t *testing.T) {
	s, h := newServer(t, true)
	c := &client{t: t, h: h}
	for _, a := range []string{"GET /state", "GET /events", "GET /log", "GET /users", "POST /users", "DELETE /users/1", "POST /models/muse/load", "POST /models/muse/unload", "DELETE /jobs/1", "POST /scenario/one"} {
		method, path, _ := strings.Cut(a, " ")
		c.want(a, 401, c.do(method, "/api/v1"+path, "{}"))
	}
	c.want("info is public", 200, c.do("GET", "/api/v1/info", ""))
	c.want("wrong password", 401, c.do("POST", "/api/v1/login", `{"name":"bert","password":"falsch"}`))
	if e, _ := s.Store.Entries(0); len(e) != 1 || strings.Contains(e[0].Target+e[0].Detail, "bert") {
		t.Errorf("failed login must be logged without the typed name: %+v", e)
	}
}

func TestLoginLasts(t *testing.T) {
	_, h := newServer(t, true)
	c := &client{t: t, h: h}
	if w := c.do("GET", "/api/v1/info", ""); len(w.Result().Cookies()) != 0 {
		t.Error("strangers get no cookie")
	}
	c.want("login", 200, c.do("POST", "/api/v1/login", `{"name":"bert","password":"`+password+`"}`))
	k := c.do("GET", "/api/v1/info", "").Result().Cookies()
	if len(k) != 1 || k[0].MaxAge != 400*24*3600 || !k[0].HttpOnly {
		t.Errorf("a visit must renew the cookie: %+v", k)
	}
	c.want("logout", 200, c.do("POST", "/api/v1/logout", "{}"))
	if w := c.do("GET", "/api/v1/info", ""); strings.Contains(w.Body.String(), "bert") {
		t.Error("logout must end the login")
	}
}

func TestRights(t *testing.T) {
	_, h := newServer(t, true)
	bert, boss := &client{t: t, h: h}, &client{t: t, h: h}
	bert.want("login", 200, bert.do("POST", "/api/v1/login", `{"name":"bert","password":"`+password+`"}`))
	if !bert.cookie.HttpOnly || bert.cookie.SameSite != http.SameSiteStrictMode {
		t.Error("the cookie must not be readable for scripts or sent by other sites")
	}
	bert.want("state", 200, bert.do("GET", "/api/v1/state", ""))
	bert.want("users", 403, bert.do("GET", "/api/v1/users", ""))
	bert.want("log", 403, bert.do("GET", "/api/v1/log", ""))
	boss.want("login", 200, boss.do("POST", "/api/v1/login", `{"name":"admin","password":"`+password+`"}`))
	boss.want("delete oneself", 403, boss.do("DELETE", "/api/v1/users/1", ""))
	boss.want("delete bert", 200, boss.do("DELETE", "/api/v1/users/2", ""))
	bert.want("a deleted user is out at once", 401, bert.do("GET", "/api/v1/state", ""))
	boss.want("logout", 200, boss.do("POST", "/api/v1/logout", ""))
	boss.want("after logout", 401, boss.do("GET", "/api/v1/state", ""))
}
