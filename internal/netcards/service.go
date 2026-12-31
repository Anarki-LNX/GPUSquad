package netcards

// The hub as a service of its own: the server talks to it through a socket that
// only its own account can open.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/hardware"
)

// passed are errors that keep their meaning on the way through the socket.
var passed = []error{ErrWrongServer, ErrNoHelper, ErrInUse, core.ErrNotFound, core.ErrFan, core.ErrBadRequest}

// ServeHub answers on l until ctx ends.
func ServeHub(ctx context.Context, l net.Listener, h *Hub) error {
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, err error) {
		if err == nil {
			return
		}
		text := "internal"
		for _, known := range passed {
			if errors.Is(err, known) {
				text = known.Error()
			}
		}
		if text == "internal" {
			log.Print(err)
		}
		http.Error(w, text, http.StatusConflict)
	}
	read := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
			answer(w, core.ErrBadRequest)
			return false
		}
		return true
	}
	mux.HandleFunc("GET /state", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(h.State()) // a lost connection is the problem of the other side
	})
	mux.HandleFunc("PUT /machines", func(w http.ResponseWriter, r *http.Request) {
		var list []Machine
		if read(w, r, &list) {
			answer(w, h.Sync(r.Context(), list))
		}
	})
	mux.HandleFunc("POST /probe", func(w http.ResponseWriter, r *http.Request) {
		var m Machine
		if read(w, r, &m) {
			answer(w, h.Probe(r.Context(), m))
		}
	})
	mux.HandleFunc("POST /revoke", func(w http.ResponseWriter, r *http.Request) {
		var m Machine
		if read(w, r, &m) {
			answer(w, h.Revoke(r.Context(), m))
		}
	})
	mux.HandleFunc("PUT /fan", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Card    string
			Percent int
		}
		if read(w, r, &in) {
			answer(w, h.SetFan(r.Context(), in.Card, in.Percent))
		}
	})
	s := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	stop := context.AfterFunc(ctx, func() { s.Close() })
	defer stop()
	if err := s.Serve(l); err != http.ErrServerClosed {
		return err
	}
	return nil
}

// Client is a Hub in another service.
type Client struct {
	http *http.Client
	mu   sync.Mutex
	last State
	seen time.Time
}

// Dial reaches the hub behind a socket and reads its state again and again.
func Dial(ctx context.Context, socket string) *Client {
	c := &Client{http: &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}}}
	c.refresh(ctx) // so that a model on such a card is recognised at once
	go func() {
		for ctx.Err() == nil {
			select {
			case <-ctx.Done():
			case <-time.After(700 * time.Millisecond):
				c.refresh(ctx)
			}
		}
	}()
	return c
}

func (c *Client) refresh(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var s State
	if err := c.ask(ctx, "GET", "/state", nil, &s); err != nil {
		return // State notices that nothing comes any more
	}
	c.mu.Lock()
	c.last, c.seen = s, time.Now()
	c.mu.Unlock()
}

func (c *Client) ask(ctx context.Context, method, path string, in, out any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, method, "http://karten"+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	res, err := c.http.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		text, _ := io.ReadAll(io.LimitReader(res.Body, 1000)) // only for the comparison
		for _, known := range passed {
			if string(bytes.TrimSpace(text)) == known.Error() {
				return known
			}
		}
		return errors.New("the service for cards: " + string(bytes.TrimSpace(text)))
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// State implements Cards with what was read last.
func (c *Client) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.seen) > silent {
		// The ports stay known: a model there has lost its connection.
		s := State{Cards: []hardware.Card{}, Machines: []core.NetMachine{}, Ports: c.last.Ports}
		for _, card := range c.last.Cards {
			card.Away, card.VRAMUsed, card.TempC, card.PowerW, card.LoadPct, card.VoltageV, card.FanRPM = true, nil, nil, nil, nil, nil, nil
			s.Cards = append(s.Cards, card)
		}
		return s
	}
	return c.last
}

// Now implements Cards.
func (c *Client) Now(ctx context.Context) State {
	c.refresh(ctx)
	return c.State()
}

// Sync implements Cards.
func (c *Client) Sync(ctx context.Context, list []Machine) error {
	err := c.ask(ctx, "PUT", "/machines", list, nil)
	c.refresh(ctx)
	return err
}

// Probe implements Cards.
func (c *Client) Probe(ctx context.Context, m Machine) error {
	return c.ask(ctx, "POST", "/probe", m, nil)
}

// Revoke implements Cards.
func (c *Client) Revoke(ctx context.Context, m Machine) error {
	return c.ask(ctx, "POST", "/revoke", m, nil)
}

// SetFan implements Cards.
func (c *Client) SetFan(ctx context.Context, card string, percent int) error {
	return c.ask(ctx, "PUT", "/fan", map[string]any{"Card": card, "Percent": percent}, nil)
}
