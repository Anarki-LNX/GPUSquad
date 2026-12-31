package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/images"
	"kiserver/internal/simulation"
)

type brokenChat struct{ *simulation.Sim }

func (brokenChat) Chat(context.Context, string, []core.Message, bool, func(int), func(kind, text string)) (float64, error) {
	panic("a mistake in the program")
}

type brokenPainter struct{ slowPainter }

func (*brokenPainter) Paint(context.Context, images.Job, func(int)) ([]byte, error) {
	panic("a mistake in the program")
}

// A mistake in the background must end neither the server nor what comes next.
func TestCrashInTheBackground(t *testing.T) {
	s, _ := newServer(t, true)
	s.Backend = brokenChat{s.Backend.(*simulation.Sim)}
	s.Painter, s.PictureDir = &brokenPainter{}, filepath.Join(t.TempDir(), "bilder")
	c := &client{t: t, h: s.Handler()}
	c.want("login", 200, c.do("POST", "/api/v1/login", `{"name":"bert","password":"`+password+`"}`))
	c.want("new", 200, c.do("POST", "/api/v1/chats", "{}"))
	for range 2 { // the conversation is free again afterwards
		w := c.do("POST", "/api/v1/chats/1/messages", `{"modelId":"muse","text":"x"}`)
		if !strings.Contains(w.Body.String(), `{"detail":"","error":"crashed"}`) {
			t.Fatal(w.Code, w.Body)
		}
	}
	c.want("order", 200, c.do("POST", "/api/v1/pictures", `{"wish":"x","format":"wide","count":2}`))
	for range 300 {
		var a struct{ List []picture }
		if err := json.Unmarshal(c.do("GET", "/api/v1/pictures", "").Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		if a.List[0].State == "failed" && a.List[1].State == "failed" && a.List[0].Error == "crashed" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("every picture has to show its end")
}
