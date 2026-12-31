package api

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"kiserver/internal/auth"
	"kiserver/internal/terminals"
)

// withService starts the service of a person and a server that uses it.
func withService(t *testing.T) (*Server, *client) {
	t.Helper()
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bubblewrap is not installed")
	}
	dir, err := os.MkdirTemp("", "ki") // short enough for a socket
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	service := terminals.Client{Socket: filepath.Join(dir, "s.sock"), UID: uint32(os.Getuid())}
	go terminals.Serve(t.Context(), service.Socket, filepath.Join(dir, "p"), nil)
	for range 100 {
		if _, err := service.List(t.Context()); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	s, _ := newServer(t, true)
	s.Terminals = func(auth.User) (terminals.Client, error) { return service, nil }
	c := &client{t: t, h: s.Handler()}
	c.want("login", 200, c.do("POST", "/api/v1/login", `{"name":"admin","password":"`+password+`"}`))
	return s, c
}

func TestProjectStaysHereUnlessAllowed(t *testing.T) {
	s, c := withService(t)
	c.want("create", 200, c.do("POST", "/api/v1/projects", `{"name":"Probe","goal":"Testen"}`))
	c.want("nobody thinks", 409, c.do("POST", "/api/v1/projects/probe/talk", `{"text":"x"}`))
	const roles = `{"project":"probe","role":"worker","brain":"source:7"}`
	if w := c.do("PUT", "/api/v1/roles", roles); w.Code != 409 || !strings.Contains(w.Body.String(), "local_only") {
		t.Errorf("an external model must not read it: %d %s", w.Code, w.Body)
	}
	// Chosen for all projects, it is still kept out of a project that stays here.
	c.want("for all", 200, c.do("PUT", "/api/v1/roles", `{"role":"worker","brain":"source:7"}`))
	s.Store.DB.Exec("INSERT INTO sources (id,kind,name,url,model,hint,secret) VALUES (7,'compatible','Fern','http://127.0.0.1:1','m','',x'')")
	if w := c.do("POST", "/api/v1/projects/probe/talk", `{"text":"x","to":"worker"}`); w.Code != 409 || !strings.Contains(w.Body.String(), "local_only") {
		t.Errorf("an external model must not read it: %d %s", w.Code, w.Body)
	}
	c.want("allow", 200, c.do("PATCH", "/api/v1/projects/probe", `{"external":true}`))
	c.want("now it may", 200, c.do("PUT", "/api/v1/roles", roles))
	c.want("no such role", 400, c.do("PUT", "/api/v1/roles", `{"role":"chef","brain":"source:7"}`))
	c.want("no such project", 404, c.do("PUT", "/api/v1/roles", `{"project":"fremd","role":"worker","brain":"model:x"}`))
	c.want("somebody has to work", 400, c.do("PUT", "/api/v1/roles", `{"role":"worker","brain":"none"}`))
	c.want("rest", 200, c.do("PATCH", "/api/v1/projects/probe", `{"status":"ruht","external":false}`))
	var list []struct {
		ID, Goal, Status, Short string
		External                bool
	}
	if err := json.Unmarshal(c.do("GET", "/api/v1/projects", "").Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].Status != "ruht" || list[0].External || list[0].Goal != "Testen" {
		t.Errorf("%+v %v", list, err)
	}
	c.want("write", 200, c.do("PUT", "/api/v1/projects/probe/text", `{"path":"seite.html","text":"<script>1</script>"}`))
	w := c.do("GET", "/api/v1/projects/probe/download?path=Arbeit/seite.html", "")
	if w.Code != 200 || w.Body.String() != "<script>1</script>" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") || w.Header().Get("Content-Type") != "application/octet-stream" {
		t.Errorf("a file must never run in the page: %d %v", w.Code, w.Header())
	}
	c.want("no way out", 404, c.do("GET", "/api/v1/projects/probe/download?path=../../START.md", ""))
	c.want("old text", 409, c.do("PUT", "/api/v1/workspace", `{"path":"01_Person/UEBER-MICH.md","text":"x","before":"falsch"}`))
}

func TestAccountComesWithTheRight(t *testing.T) {
	s, _ := newServer(t, true)
	var asked []int64
	problem := errors.New("no")
	s.GiveAccount = func(_ context.Context, id int64) error { asked = append(asked, id); return problem }
	c := &client{t: t, h: s.Handler()}
	c.want("login", 200, c.do("POST", "/api/v1/login", `{"name":"admin","password":"`+password+`"}`))
	c.want("only chat", 200, c.do("POST", "/api/v1/users", `{"name":"carla","password":"`+password+`","role":"user"}`))
	if len(asked) != 0 {
		t.Error("nobody needs an account for chatting")
	}
	c.want("with terminals", 200, c.do("POST", "/api/v1/users", `{"name":"mia","password":"`+password+`","role":"user","terminal":true}`))
	if len(asked) != 1 {
		t.Error("the account belongs to the right", asked)
	}
	users, _ := s.Auth.Users()
	for _, u := range users {
		if u.Name == "mia" {
			c.want("try again", 502, c.do("POST", "/api/v1/users/"+strconv.FormatInt(u.ID, 10)+"/account", ""))
			problem = nil
			c.want("it works", 200, c.do("POST", "/api/v1/users/"+strconv.FormatInt(u.ID, 10)+"/account", ""))
		}
	}
}

func TestPreviewIsLockedIn(t *testing.T) {
	_, c := withService(t)
	c.want("create", 200, c.do("POST", "/api/v1/projects", `{"name":"Probe","goal":"Testen"}`))
	c.want("page", 200, c.do("PUT", "/api/v1/projects/probe/text", `{"path":"index.html","text":"<h1>Hallo</h1>"}`))
	var got struct{ Address string }
	if err := json.Unmarshal(c.do("POST", "/api/v1/projects/probe/preview", "{}").Body.Bytes(), &got); err != nil || !strings.HasPrefix(got.Address, "/preview/") {
		t.Fatalf("%+v %v", got, err)
	}
	stranger := &client{t: t, h: c.h} // the sandbox sends no cookie
	w := stranger.do("GET", got.Address, "")
	policy := w.Header().Get("Content-Security-Policy")
	if w.Code != 200 || w.Body.String() != "<h1>Hallo</h1>" || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("%d %s %v", w.Code, w.Body, w.Header())
	}
	if !strings.HasPrefix(policy, "sandbox allow-scripts allow-forms;") || strings.Contains(policy, "allow-same-origin") || !strings.Contains(policy, "default-src 'none'") {
		t.Errorf("policy: %s", policy)
	}
	for _, p := range []string{"../START.md", "%2e%2e/START.md", "..%2fSTART.md", "x/..%2f..%2fSTART.md"} {
		if w := stranger.do("GET", got.Address+p, ""); w.Code == 200 {
			t.Errorf("%s leads out of the folder", p)
		}
	}
	c.want("guessed", 404, stranger.do("GET", "/preview/abc/", ""))
	c.want("needs a login", 401, stranger.do("POST", "/api/v1/projects/probe/preview", "{}"))
	c.want("logout", 200, c.do("POST", "/api/v1/logout", ""))
	c.want("ends with the login", 404, stranger.do("GET", got.Address, ""))
}
