package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kiserver/internal/auth"
	"kiserver/internal/terminals"
)

// The real account of an admin is something else than the account of projects:
// it needs root to be connected, and only an admin may use it.
func TestSystemTerminals(t *testing.T) {
	dir, err := os.MkdirTemp("", "ki")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	service := func(name string) terminals.Client {
		c := terminals.Client{Socket: filepath.Join(dir, name), UID: uint32(os.Getuid())}
		go terminals.Serve(t.Context(), c.Socket, filepath.Join(dir, "p"), nil)
		for range 100 {
			if _, err := c.List(t.Context()); err == nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		return c
	}
	projects, real := service("a"), service("b")
	s, _ := newServer(t, true)
	s.Terminals = func(u auth.User) (terminals.Client, error) {
		if u.Account == "carla" {
			return real, nil
		}
		return projects, nil
	}
	c := &client{t: t, h: s.Handler()}
	c.want("login", 200, c.do("POST", "/api/v1/login", `{"name":"admin","password":"`+password+`"}`))
	const open = `{"name":"x","cols":80,"rows":24,"system":true}`
	c.want("not connected", 403, c.do("POST", "/api/v1/terminals", open))
	if err := s.Auth.SetSystem("bert", "carla"); err == nil {
		t.Error("bert is no admin")
	}
	if err := s.Auth.SetSystem("admin", "carla"); err != nil {
		t.Fatal(err)
	}
	w := c.do("POST", "/api/v1/terminals", open)
	if w.Code != 200 || !strings.Contains(w.Body.String(), systemPrefix) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	c.want("projects", 200, c.do("POST", "/api/v1/terminals", `{"name":"y","cols":80,"rows":24}`))
	count := func(k terminals.Client) int { l, _ := k.List(t.Context()); return len(l) }
	if count(real) != 1 || count(projects) != 1 {
		t.Fatal("each in its own account", count(real), count(projects))
	}
	if b := c.do("GET", "/api/v1/terminals", "").Body.String(); strings.Count(b, `"system":true`) != 1 || strings.Count(b, `"system":false`) != 1 {
		t.Error(b)
	}
	users, _ := s.Auth.Users()
	for _, u := range users {
		if u.Name == "admin" {
			s.endTerminals(u, true)
		}
	}
	for range 100 {
		if count(real) == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if count(real) != 0 || count(projects) != 1 {
		t.Error("only the real account loses its terminals", count(real), count(projects))
	}
	if err := s.Auth.SetSystem("admin", ""); err != nil {
		t.Fatal(err)
	}
	c.want("switched off", 403, c.do("POST", "/api/v1/terminals", open))

	// Another admin sets a new password: they must not get into the real account.
	if err := s.Auth.SetSystem("admin", "carla"); err != nil {
		t.Fatal(err)
	}
	c.want("again", 200, c.do("POST", "/api/v1/terminals", open))
	if _, err := s.Auth.Create("second", password, "admin", false); err != nil {
		t.Fatal(err)
	}
	second := &client{t: t, h: s.Handler()}
	second.want("login", 200, second.do("POST", "/api/v1/login", `{"name":"second","password":"`+password+`"}`))
	second.want("new password", 200, second.do("PATCH", "/api/v1/users/1", `{"role":"admin","terminal":true,"password":"set by somebody else 1"}`))
	for range 600 { // a shell that has just begun takes its time to end
		if count(real) == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if u := s.person(1); u.System != "" || count(real) != 0 || count(projects) != 1 {
		t.Errorf("%+v, %d open", u, count(real))
	}
}
