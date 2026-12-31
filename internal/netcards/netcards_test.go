// Tests with a real encrypted connection from the engine side to a pretended
// compute program on the other computer.
package netcards

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/hardware"
	"kiserver/internal/motor"
	"kiserver/internal/secret"
	"kiserver/internal/store"
)

// echo starts a compute program that sends everything back.
func echo(ended *atomic.Int32) func(context.Context, string) (io.ReadWriteCloser, error) {
	return func(_ context.Context, card string) (io.ReadWriteCloser, error) {
		if card != "a" {
			return nil, errors.New("unknown")
		}
		near, far := net.Pipe()
		go func() { io.Copy(far, far); far.Close(); ended.Add(1) }()
		return near, nil
	}
}

func helper(t *testing.T, ended *atomic.Int32) (*Identity, string, context.CancelFunc) {
	t.Helper()
	id, err := LoadIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	size, used := int64(16384), int64(1000)
	h := &Helper{Identity: id, Cards: func() []hardware.Card {
		return []hardware.Card{{ID: "a", Name: "RX", VRAMTotal: &size, VRAMUsed: &used}}
	}, Compute: echo(ended)}
	go h.Serve(ctx, l)
	return id, l.Addr().String(), stop
}

func list(t *testing.T, hub Cards) *List {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "daten.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.DB.Close() })
	box, err := secret.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l, err := New(t.Context(), s, box, hub)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("never happened: " + what)
}

func TestIdentityStays(t *testing.T) {
	dir := t.TempDir()
	a, err := LoadIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := LoadIdentity(dir); err != nil || a.Code() != b.Code() {
		t.Fatal("the code must survive a restart", err)
	}
}

func TestOnlyTheRightHelperAndCode(t *testing.T) {
	var ended atomic.Int32
	id, address, _ := helper(t, &ended)
	other, _, _ := helper(t, &ended)
	l := list(t, NewHub(t.Context(), t.TempDir()))
	code := strings.ReplaceAll(id.Code(), "-", "")
	for name, c := range map[string]struct {
		code string
		want error
	}{
		"another helper":  {other.Code(), ErrWrongServer},
		"wrong key":       {other.key + code[half:], ErrWrongServer},
		"wrong check":     {code[:half] + other.Code(), core.ErrBadRequest},
		"much too short":  {"ABC", core.ErrBadRequest},
		"foreign machine": {id.key + strings.ReplaceAll(other.Code(), "-", "")[half:], ErrWrongServer},
	} {
		if _, err := l.Add(t.Context(), "PC", address, c.code); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(l.Machines()) != 0 {
		t.Error("nothing may be stored")
	}
	if _, err := l.Add(t.Context(), "PC", "127.0.0.1:1", id.Code()); !errors.Is(err, ErrNoHelper) {
		t.Errorf("nobody there: %v", err)
	}
	if _, err := l.Add(t.Context(), "PC", address, strings.ToLower(id.Code())); err != nil {
		t.Error(err)
	}
	if _, err := l.Add(t.Context(), "PC", address, id.Code()); !errors.Is(err, core.ErrNameTaken) {
		t.Errorf("twice: %v", err)
	}
}

// service runs a hub behind a socket, as after the installation.
func service(t *testing.T, dir string) string {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "k.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	go ServeHub(t.Context(), l, NewHub(t.Context(), dir))
	return socket
}

func TestEngineReachesTheCard(t *testing.T) {
	t.Run("in one program", func(t *testing.T) {
		dir := t.TempDir()
		reach(t, dir, NewHub(t.Context(), dir))
	})
	t.Run("through the service", func(t *testing.T) {
		dir := t.TempDir()
		reach(t, dir, Dial(t.Context(), service(t, dir)))
	})
}

// An update of the server must not touch a model that is at work.
func TestConnectionOutlivesTheServer(t *testing.T) {
	dir := t.TempDir()
	go motor.ServeCards(t.Context(), dir, 0o600)
	var ended atomic.Int32
	id, address, _ := helper(t, &ended)
	socket := service(t, dir)
	first, stop := context.WithCancel(t.Context())
	l := list(t, Dial(first, socket))
	m, err := l.Add(t.Context(), "PC", address, id.Code())
	if err != nil {
		t.Fatal(err)
	}
	card, port := cardID(m.ID, "a"), ""
	until(t, "port", func() (ok bool) { port, ok = l.Endpoint(card); return ok })
	c, err := net.Dial("tcp", port)
	if err != nil {
		t.Fatal(err)
	}
	talk := func(text string) {
		t.Helper()
		got := make([]byte, len(text))
		c.SetDeadline(time.Now().Add(5 * time.Second))
		if _, err := io.WriteString(c, text); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(c, got); err != nil || string(got) != text {
			t.Fatalf("%q %v", got, err)
		}
	}
	talk("vorher")
	stop() // the old server is gone, a new one with the same database comes
	again, err := New(t.Context(), l.store, l.secrets, Dial(t.Context(), socket))
	if err != nil {
		t.Fatal(err)
	}
	if address, ok := again.Endpoint(card); !ok || address != port || len(again.Open(card)) != 1 {
		t.Error("the new server must know the connection at once")
	}
	talk("nachher")
	time.Sleep(2500 * time.Millisecond) // it compares its list with that of the hub
	talk("immer noch")
	if ended.Load() != 0 {
		t.Error("the compute program was started again")
	}
}

func reach(t *testing.T, dir string, hub Cards) {
	go motor.ServeCards(t.Context(), dir, 0o600)
	var ended atomic.Int32
	id, address, stop := helper(t, &ended)
	l := list(t, hub)
	m, err := l.Add(t.Context(), "PC", address, id.Code())
	if err != nil {
		t.Fatal(err)
	}
	card := cardID(m.ID, "a")
	var port string
	until(t, "port", func() (ok bool) { port, ok = l.Endpoint(card); return ok })

	// Two connections at the same time, as with two models.
	data := bytes.Repeat([]byte("0123456789abcdef"), 1<<16)
	var conns []net.Conn
	for range 2 {
		c, err := net.Dial("tcp", port)
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
		go c.Write(data)
		got := make([]byte, len(data))
		c.SetReadDeadline(time.Now().Add(10 * time.Second))
		if _, err := io.ReadFull(c, got); err != nil || !bytes.Equal(got, data) {
			t.Fatalf("data came back wrong: %v", err)
		}
	}
	until(t, "the connection counts", func() bool { return len(l.Open(card)) == 2 })
	if _, err := l.Remove(t.Context(), m.ID); !errors.Is(err, ErrInUse) {
		t.Errorf("a card in use was removed: %v", err)
	}
	conns[0].Close()
	until(t, "the program ends with its connection", func() bool { return ended.Load() == 1 })

	stop() // the computer is switched off
	conns[1].SetReadDeadline(time.Now().Add(10 * time.Second))
	if _, err := conns[1].Read(make([]byte, 1)); err == nil {
		t.Error("the engine must notice")
	}
	until(t, "not connected", func() bool { return len(l.Open(card)) == 0 })
	until(t, "away", func() bool {
		c := l.Cards()
		return len(c) == 1 && c[0].Away && c[0].VRAMUsed == nil && c[0].Place == "PC"
	})
	if l.Moved() < int64(2*2*len(data)) {
		t.Errorf("%d bytes counted", l.Moved())
	}
	if revoked, err := l.Remove(t.Context(), m.ID); err != nil || revoked || len(l.Cards()) != 0 {
		t.Error("removed, but its code still counts there", revoked, err)
	}
}

// Whoever is removed gets in no more, not even with an open connection.
func TestRemovedServerLosesItsCode(t *testing.T) {
	var ended atomic.Int32
	id, address, _ := helper(t, &ended)
	dir, code := t.TempDir(), id.Code()
	go motor.ServeCards(t.Context(), dir, 0o600)
	l := list(t, Dial(t.Context(), service(t, dir)))
	m, err := l.Add(t.Context(), "PC", address, code)
	if err != nil {
		t.Fatal(err)
	}
	// Somebody else who knows the code.
	thief, err := newLink("x", address, code)
	if err != nil {
		t.Fatal(err)
	}
	c, err := thief.compute(t.Context(), "a")
	if err != nil {
		t.Fatal(err)
	}
	if revoked, err := l.Remove(t.Context(), m.ID); err != nil || !revoked {
		t.Fatal(revoked, err)
	}
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Error("the open connection goes on", err)
	}
	if _, err := l.Add(t.Context(), "PC", address, code); !errors.Is(err, ErrWrongServer) {
		t.Errorf("the old code still counts: %v", err)
	}
	if id.Code() == code {
		t.Fatal("the code is the same")
	}
	if b, err := LoadIdentity(filepath.Dir(id.path)); err != nil || b.Code() != id.Code() {
		t.Error("the new code must survive a restart", err)
	}
	if _, err := l.Add(t.Context(), "PC", address, id.Code()); err != nil {
		t.Error(err)
	}
}

// After moving to other hardware the codes cannot be read. The entries must not
// block their addresses without being seen.
func TestUnreadableEntryIsVisible(t *testing.T) {
	var ended atomic.Int32
	id, address, _ := helper(t, &ended)
	l := list(t, NewHub(t.Context(), t.TempDir()))
	m, err := l.Add(t.Context(), "PC", address, id.Code())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.store.DB.Exec("UPDATE net_machines SET secret=x'00' WHERE id=?", m.ID); err != nil {
		t.Fatal(err)
	}
	until(t, "seen as sealed", func() bool { x := l.Machines(); return len(x) == 1 && x[0].Sealed && !x[0].Online })
	if _, err := l.Add(t.Context(), "PC", address, id.Code()); err != nil {
		t.Fatal(err)
	}
	if x := l.Machines(); len(x) != 1 || x[0].Sealed {
		t.Errorf("%+v", x)
	}
	l.store.DB.Exec("UPDATE net_machines SET secret=x'00'")
	until(t, "sealed again", func() bool { x := l.Machines(); return len(x) == 1 && x[0].Sealed })
	if _, err := l.Remove(t.Context(), l.Machines()[0].ID); err != nil || len(l.Machines()) != 0 {
		t.Error(err, l.Machines())
	}
}

func TestPortsOfVanishedCardsAreFree(t *testing.T) {
	h := NewHub(t.Context(), t.TempDir())
	n := &link{id: 1, cards: []hardware.Card{{ID: "b"}}}
	stopped := 0
	h.slots = []slot{{cardID(1, "a"), func() { stopped++ }}, {cardID(1, "b"), func() { stopped++ }}, {cardID(1, "c"), func() { stopped++ }}, {cardID(2, "a"), func() { stopped++ }}}
	h.open[cardID(1, "c")] = []int64{1}
	h.vacate(n)
	if stopped != 1 || h.slots[0].card != "" || h.slots[1].card == "" || h.slots[2].card == "" || h.slots[3].card == "" {
		t.Errorf("%d stopped, %+v", stopped, h.slots)
	}
}
