package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kiserver/internal/core"
)

// servicePainter is a painter in a service of its own.
type servicePainter struct {
	slowPainter
	asked, ended atomic.Int32
}

func (p *servicePainter) Ready(context.Context) error { p.asked.Add(1); return nil }
func (p *servicePainter) End(context.Context) error   { p.ended.Add(1); return nil }

func stateOf(t *testing.T, s *Server) (x core.State) {
	t.Helper()
	if err := json.Unmarshal(s.Backend.JSON(), &x); err != nil {
		t.Fatal(err)
	}
	return x
}

func TestSwitchingPicturesOff(t *testing.T) {
	s, _ := newServer(t, true)
	p := &servicePainter{slowPainter: slowPainter{next: make(chan error)}}
	s.Painter, s.PictureDir = p, filepath.Join(t.TempDir(), "bilder")
	h := s.Handler()
	enter := func(name string) *client {
		c := &client{t: t, h: h}
		c.want("login", 200, c.do("POST", "/api/v1/login", `{"name":"`+name+`","password":"`+password+`"}`))
		return c
	}
	bert, admin, stranger := enter("bert"), enter("admin"), &client{t: t, h: h}
	list := func() []picture {
		var a struct{ List []picture }
		if err := json.Unmarshal(bert.do("GET", "/api/v1/pictures", "").Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		return a.List
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for range 300 {
			if ok() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("never happened: ", what)
	}
	const module, off = "/api/v1/modules/bilder", `{"on":false}`
	stranger.want("list without login", 401, stranger.do("GET", "/api/v1/modules", ""))
	stranger.want("switch without login", 401, stranger.do("PUT", module, off))
	bert.want("not an admin", 403, bert.do("PUT", module, off))
	admin.want("unknown", 404, admin.do("PUT", "/api/v1/modules/unbekannt", off))
	admin.want("says nothing", 400, admin.do("PUT", module, "{}"))
	admin.want("card", 200, admin.do("PUT", "/api/v1/pictures/card", `{"card":"gpu2"}`))
	bert.want("order", 200, bert.do("POST", "/api/v1/pictures", `{"wish":"Eine Katze","format":"wide","count":2}`))
	until("work begins", func() bool { return list()[1].State == "working" })
	p.next <- nil
	until("the second begins", func() bool { l := list(); return l[1].State == "done" && l[0].State == "working" })

	if w := admin.do("PUT", module, off); w.Code != 409 || !strings.Contains(w.Body.String(), "needs_confirm") || list()[0].State != "working" {
		t.Fatal("it has to ask first", w.Code, w.Body)
	}
	admin.want("off", 200, admin.do("PUT", module, `{"on":false,"confirm":true}`))
	if p.ended.Load() != 1 {
		t.Error("the service has to end")
	}
	until("the machine forgets the painter", func() bool { return stateOf(t, s).Painter == nil })
	x := stateOf(t, s)
	if x.Paint != nil || x.Machine.Cards[1].Reserved {
		t.Error("the cards have to be free")
	}
	for _, a := range []string{"GET /pictures", "POST /pictures", "DELETE /pictures/1", "GET /pictures/1/file", "PUT /pictures/card"} {
		method, path, _ := strings.Cut(a, " ")
		if w := admin.do(method, "/api/v1"+path, "{}"); w.Code != 404 || !strings.Contains(w.Body.String(), "module_off") {
			t.Error(a, w.Code, w.Body)
		}
		stranger.want(a, 401, stranger.do(method, "/api/v1"+path, "{}"))
	}
	bert.want("the right counts first", 403, bert.do("PUT", "/api/v1/pictures/card", "{}"))
	if b := bert.do("GET", "/api/v1/modules", "").Body.String(); strings.TrimSpace(b) != "[]" {
		t.Error("others only see what they can use", b)
	}
	if b := admin.do("GET", "/api/v1/modules", "").Body.String(); strings.Count(b, `"on":false,"ready":null`) != 2 {
		t.Error(b)
	}
	if b := bert.do("GET", "/api/v1/info", "").Body.String(); !strings.Contains(b, `"hidden":["pictures","voice"]`) {
		t.Error(b)
	}
	if b := stranger.do("GET", "/api/v1/info", "").Body.String(); strings.Contains(b, "hidden") {
		t.Error("strangers learn nothing", b)
	}

	// The computer starts again.
	asked := p.asked.Load()
	again := &servicePainter{slowPainter: slowPainter{next: make(chan error)}}
	s2 := &Server{Backend: s.Backend, Auth: s.Auth, Store: s.Store, Web: s.Web, Hosts: s.Hosts, Painter: again, PictureDir: s.PictureDir}
	h = s2.Handler()
	bert.h, admin.h = h, h
	bert.want("still off", 404, bert.do("GET", "/api/v1/pictures", ""))
	time.Sleep(50 * time.Millisecond)
	if again.asked.Load() != 0 || p.asked.Load() != asked {
		t.Error("a question would start the service")
	}

	admin.want("on", 200, admin.do("PUT", module, `{"on":true}`))
	admin.want("on twice", 200, admin.do("PUT", module, `{"on":true}`))
	until("the interrupted picture begins again", func() bool { return list()[0].State == "working" })
	if !stateOf(t, s2).Machine.Cards[1].Reserved {
		t.Error("the card is kept again")
	}
	bert.want("the picture is still there", 200, bert.do("GET", "/api/v1/pictures/1/file", ""))
	again.next <- nil
	until("it is finished", func() bool { return list()[0].State == "done" })
	admin.want("nothing to ask", 200, admin.do("PUT", module, off))
	entries, err := s.Store.Entries(0)
	if err != nil {
		t.Fatal(err)
	}
	var log []string
	for _, e := range entries {
		if strings.HasPrefix(e.Action, "module_") {
			log = append(log, e.Action+" "+e.Target+" "+e.User)
		}
	}
	if strings.Join(log, ",") != "module_off bilder admin,module_on bilder admin,module_off bilder admin" {
		t.Error(log)
	}
}

// A model that is stopped while it describes a wish must not leave the bare
// wish behind as if it were the description.
func TestInterruptedDescriptionIsWrittenAgain(t *testing.T) {
	s, _ := newServer(t, true)
	if _, err := s.Store.DB.Exec("INSERT INTO pictures (id,user_id,created_at,batch,state,wish,writer,safety,width,height,seed) VALUES (1,2,0,7,'working','Katze','muse',0,1280,720,1)"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.paintOne(ctx, picture{ID: 1, Wish: "Katze", Writer: "muse"}, 2, 7, 1, func() {}); err == nil {
		t.Fatal("it was stopped")
	}
	var prompt string
	if err := s.Store.DB.QueryRow("SELECT prompt FROM pictures").Scan(&prompt); err != nil || prompt != "" {
		t.Errorf("%q %v", prompt, err)
	}
}
