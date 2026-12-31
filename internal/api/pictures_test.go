package api

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"kiserver/internal/images"
)

// slowPainter remembers what it was asked for and waits to be let go.
type slowPainter struct {
	mu   sync.Mutex
	jobs []images.Job
	next chan error
}

func (p *slowPainter) Ready(context.Context) error { return nil }
func (p *slowPainter) Paint(ctx context.Context, j images.Job, step func(int)) ([]byte, error) {
	p.mu.Lock()
	p.jobs = append(p.jobs, j)
	p.mu.Unlock()
	step(3)
	select {
	case err := <-p.next:
		return []byte("\x89PNG"), err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestPictures(t *testing.T) {
	s, _ := newServer(t, true)
	p := &slowPainter{next: make(chan error)}
	s.Painter, s.PictureDir = p, filepath.Join(t.TempDir(), "bilder")
	os.MkdirAll(s.PictureDir, 0o700)
	os.WriteFile(filepath.Join(s.PictureDir, "77.png"), []byte("of a newer database"), 0o600)
	h := s.Handler()
	bert, admin := &client{t: t, h: h}, &client{t: t, h: h}
	bert.want("login", 200, bert.do("POST", "/api/v1/login", `{"name":"bert","password":"`+password+`"}`))
	admin.want("login", 200, admin.do("POST", "/api/v1/login", `{"name":"admin","password":"`+password+`"}`))
	list := func(c *client) []picture {
		var a struct{ List []picture }
		if err := json.Unmarshal(c.do("GET", "/api/v1/pictures", "").Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		return a.List
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for range 200 {
			if ok() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("never happened: %s, %+v", what, list(bert))
	}

	bert.want("unknown format", 400, bert.do("POST", "/api/v1/pictures", `{"wish":"x","format":"huge","count":1}`))
	bert.want("too many", 400, bert.do("POST", "/api/v1/pictures", `{"wish":"x","format":"wide","count":5}`))
	bert.want("order", 200, bert.do("POST", "/api/v1/pictures", `{"wish":"Eine Katze","format":"wide","count":2,"writer":"not-loaded"}`))
	admin.want("order", 200, admin.do("POST", "/api/v1/pictures", `{"wish":"Dachdecker","format":"square","count":1,"safety":true}`))
	until("work begins", func() bool { l := list(bert); return l[1].State == "working" && l[1].Step == 3 })
	if l := list(admin); len(l) != 1 || l[0].Place != 3 || l[0].State != "queued" {
		t.Errorf("the queue is for all, the list only for one: %+v", l)
	}
	bert.want("not finished", 404, bert.do("GET", "/api/v1/pictures/1/file", ""))
	p.next <- nil
	until("the first is done", func() bool { return list(bert)[1].State == "done" })
	bert.want("own picture", 200, bert.do("GET", "/api/v1/pictures/1/file", ""))
	admin.want("not even an admin", 404, admin.do("GET", "/api/v1/pictures/1/file", ""))
	admin.want("nor deleting", 404, admin.do("DELETE", "/api/v1/pictures/1", "{}"))

	until("the second begins", func() bool { return list(bert)[0].State == "working" })
	bert.want("stop", 200, bert.do("DELETE", "/api/v1/pictures/2", "{}"))
	until("the third begins", func() bool { return list(admin)[0].State == "working" })
	p.next <- errors.Join(images.ErrFailed)
	until("failure is shown", func() bool { l := list(admin)[0]; return l.State == "failed" && l.Error == "paint_failed" })

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.jobs[0].Prompt != "Eine Katze" || p.jobs[0].Width != 1280 || p.jobs[0].Seed == p.jobs[1].Seed {
		t.Errorf("without an answering model the wish is painted, each time differently: %+v", p.jobs)
	}
	if strings.Contains(p.jobs[0].Prompt, "DGUV") || !strings.Contains(p.jobs[2].Prompt, "DGUV") {
		t.Errorf("safety only on request: %+v", p.jobs)
	}
	bert.want("delete", 200, bert.do("DELETE", "/api/v1/pictures/1", "{}"))
	if aside, _ := filepath.Glob(s.PictureDir + StrayPictures + "/*_77.png"); len(aside) != 1 {
		t.Error("a picture without an entry must be kept aside")
	}
	if left, _ := filepath.Glob(s.PictureDir + "/*"); len(left) != 0 {
		t.Errorf("files must go with their pictures: %v", left)
	}
}
