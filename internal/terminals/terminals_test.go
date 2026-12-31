// Tests with a real shell that everything survives a lost connection.
package terminals

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

type screen struct {
	t      *testing.T
	c      *websocket.Conn
	text   string
	writer bool
}

func connect(t *testing.T, c Client, id string) *screen {
	t.Helper()
	conn, err := c.Dial(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return &screen{t: t, c: conn}
}

func (s *screen) until(what string, ok func() bool) {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(s.t.Context(), 8*time.Second)
	defer cancel()
	for !ok() {
		kind, data, err := s.c.Read(ctx)
		if err != nil {
			s.t.Fatalf("%s: %v, screen: %q", what, err, s.text)
		}
		if kind == websocket.MessageBinary {
			s.text += string(data)
			continue
		}
		var m struct {
			Type   string
			Writer bool
		}
		json.Unmarshal(data, &m)
		if m.Type == "status" {
			s.writer = m.Writer
		} else {
			s.text += "[" + m.Type + "]"
		}
	}
}

func (s *screen) has(text string) {
	s.t.Helper()
	s.until(text, func() bool { return strings.Contains(s.text, text) })
}
func (s *screen) typ(text string) { s.c.Write(s.t.Context(), websocket.MessageBinary, []byte(text)) }

func TestSessionSurvivesAndHasOneWriter(t *testing.T) {
	shellOf = func() (string, string, string) { return "/bin/sh", "/", "test" }
	t.Setenv("KISERVER_SECRET", "geheim")
	dir, err := os.MkdirTemp("", "ki") // t.TempDir is too long for a socket
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	c := Client{Socket: filepath.Join(dir, "s.sock"), UID: uint32(os.Getuid())}
	go Serve(t.Context(), c.Socket, dir, nil)
	for range 100 {
		if _, err := c.List(t.Context()); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := (Client{Socket: c.Socket, UID: 12345}).List(t.Context()); err == nil {
		t.Error("a service of another account must be refused")
	}
	id, err := c.Create(t.Context(), Options{Name: "a\x1b[31mb", Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	a := connect(t, c, id)
	a.until("writer", func() bool { return a.writer })
	a.typ("echo eins$((1+1)); echo \"[$KISERVER_SECRET]\"\n")
	a.has("eins2")
	a.has("[]")
	a.c.CloseNow()

	b := connect(t, c, id) // later, from another device
	b.has("eins2")
	b.until("writer", func() bool { return b.writer })
	watcher := connect(t, c, id)
	watcher.has("eins2")
	watcher.typ("echo verbo''ten\n")
	b.typ("echo erl''aubt\n")
	watcher.has("erlaubt")
	if strings.Contains(watcher.text, "verboten") || strings.Contains(watcher.text, "verbo''ten") {
		t.Error("a watcher could type")
	}
	watcher.c.Write(t.Context(), websocket.MessageText, []byte(`{"type":"take"}`))
	watcher.until("take", func() bool { return watcher.writer })
	b.until("no longer writer", func() bool { return !b.writer })
	watcher.c.Write(t.Context(), websocket.MessageText, []byte(`{"type":"resize","cols":101,"rows":31}`))
	watcher.typ("stty size\n")
	watcher.has("31 101")
	if list, _ := c.List(t.Context()); len(list) != 1 || list[0].Name != "a[31mb" || list[0].Viewers != 2 {
		t.Errorf("%+v", list)
	}
	watcher.typ("exit 3\n")
	b.has("[exit]")
	time.Sleep(50 * time.Millisecond)
	if list, _ := c.List(t.Context()); len(list) != 0 {
		t.Errorf("ended sessions must disappear: %+v", list)
	}
}
