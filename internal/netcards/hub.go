package netcards

import (
	"bufio"
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/hardware"
	"kiserver/internal/motor"
)

// Errors that the UI translates by their text.
var (
	ErrWrongServer = errors.New("wrong_server") // address and code do not belong together
	ErrNoHelper    = errors.New("no_helper")    // nothing answers there
	ErrInUse       = errors.New("card_in_use")
)

type link struct {
	id            int64
	name, address string
	key, check    string
	http          *http.Client
	cancel        context.CancelFunc
	seen          time.Time
	cards         []hardware.Card
}

// Machine is a computer with cards and what is needed to reach it.
type Machine struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Code    string `json:"code"`
}

// State is what a hub knows about the cards at this moment.
type State struct {
	Cards    []hardware.Card   `json:"cards"`
	Machines []core.NetMachine `json:"machines"`
	Ports    map[string]string `json:"ports"` // card id → where the engine finds it
	// Open are the connections of the engine to each card, nil: not known now.
	Open  map[string][]int64 `json:"wires"`
	Moved int64              `json:"moved"` // bytes that went to all cards and back
}

// Hub holds the connections to the cards. After installation it runs in a
// service of its own, so that models go on while the server is updated.
type Hub struct {
	dir   string // where the engine waits for connections
	ctx   context.Context
	mu    sync.Mutex
	links map[int64]*link
	slots []slot             // the ports at the engine
	open  map[string][]int64 // connections of the engine to each card
	last  int64              // number of the newest connection
	moved atomic.Int64
}

// slot is a port at the engine and the card it belongs to, "" when it is free.
type slot struct {
	card string
	stop context.CancelFunc
}

// NewHub knows no computers yet. dir is the folder of the engine.
func NewHub(ctx context.Context, dir string) *Hub {
	return &Hub{dir: dir, ctx: ctx, links: map[int64]*link{}, open: map[string][]int64{}, last: time.Now().UnixMilli()}
}

// Sync makes the hub know exactly these computers. Connections of those that stay
// are not touched.
func (l *Hub) Sync(_ context.Context, list []Machine) error {
	l.mu.Lock()
	for id, n := range l.links {
		if !slices.ContainsFunc(list, func(m Machine) bool {
			return m.ID == id && m.Address == n.address && m.Name == n.name && plain(m.Code) == n.key+n.check
		}) {
			l.drop(id, n)
		}
	}
	var fresh []Machine
	for _, m := range list {
		if l.links[m.ID] == nil {
			fresh = append(fresh, m)
		}
	}
	l.mu.Unlock()
	for _, m := range fresh {
		n, err := newLink(m.Name, m.Address, m.Code)
		if err != nil {
			log.Printf("%s: %v", m.Name, err)
			continue
		}
		l.follow(m.ID, n)
	}
	return nil
}

func (l *Hub) drop(id int64, n *link) {
	n.cancel()
	delete(l.links, id)
	for i, s := range l.slots {
		if strings.HasPrefix(s.card, cardID(id, "")) {
			s.stop()
			l.slots[i] = slot{}
		}
	}
}

// Probe asks a computer whether it fits its code.
func (l *Hub) Probe(ctx context.Context, m Machine) error {
	n, err := newLink(m.Name, m.Address, m.Code)
	if err != nil {
		return err
	}
	if _, err = n.read(ctx); err == nil || errors.Is(err, ErrWrongServer) {
		return err
	}
	log.Printf("%s: %v", m.Name, err)
	return ErrNoHelper
}

func plain(code string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "", "\n", "").Replace(code))
}

func newLink(name, address, code string) (*link, error) {
	code = plain(code)
	address = strings.TrimSpace(address)
	if _, _, err := net.SplitHostPort(address); err != nil {
		address = net.JoinHostPort(strings.Trim(address, "[]"), "50052")
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil || host == "" || strings.ContainsAny(address, "/@?# ") || len(code) != 2*half {
		return nil, core.ErrBadRequest
	}
	n := &link{name: name, address: address, key: code[:half], check: code[half:]}
	n.http = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DialTLSContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return n.dial(ctx) }},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return n, nil
}

// dial reaches the helper and makes sure that it is the right one.
func (n *link) dial(ctx context.Context) (net.Conn, error) {
	d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 4 * time.Second, KeepAliveConfig: net.KeepAliveConfig{Enable: true, Idle: 5 * time.Second, Interval: 3 * time.Second, Count: 3}},
		Config: &tls.Config{MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"}, InsecureSkipVerify: true, // the check below replaces it
			VerifyConnection: func(s tls.ConnectionState) error {
				if len(s.PeerCertificates) != 1 || short(s.PeerCertificates[0].Raw) != n.check {
					return ErrWrongServer
				}
				return nil
			}}}
	c, err := d.DialContext(ctx, "tcp", n.address)
	if err != nil && !errors.Is(err, ErrWrongServer) {
		return nil, fmt.Errorf("%w: %v", ErrNoHelper, err)
	}
	return c, err
}

func (n *link) request(ctx context.Context, method, path string) (*http.Request, error) {
	r, err := http.NewRequestWithContext(ctx, method, "https://"+n.address+path, nil)
	if err == nil {
		r.Header.Set("Authorization", "Bearer "+n.key)
	}
	return r, err
}

func (n *link) read(ctx context.Context) ([]hardware.Card, error) {
	r, err := n.request(ctx, "GET", statePath)
	if err != nil {
		return nil, err
	}
	res, err := n.http.Do(r)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, ErrWrongServer
	}
	var cards []hardware.Card
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&cards); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoHelper, err)
	}
	return cards, nil
}

// compute opens a connection to the compute program of a card.
func (n *link) compute(ctx context.Context, card string) (net.Conn, error) {
	limited, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	c, err := n.dial(limited)
	if err != nil {
		return nil, err
	}
	c.SetDeadline(time.Now().Add(20 * time.Second))
	r, err := n.request(ctx, "POST", computePath+"?karte="+url.QueryEscape(card))
	if err == nil {
		err = r.Write(c)
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	in := bufio.NewReaderSize(c, 256<<10)
	res, err := http.ReadResponse(in, r)
	if err == nil && res.StatusCode != http.StatusSwitchingProtocols {
		err = fmt.Errorf("%w: %s", ErrNoHelper, res.Status)
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	c.SetDeadline(time.Time{})
	return &early{c, in}, nil
}

const (
	every  = time.Second
	silent = 6 * time.Second // longer means that the computer is gone
)

// follow reads the values of one computer again and again.
func (l *Hub) follow(id int64, n *link) {
	ctx, cancel := context.WithCancel(l.ctx)
	n.id, n.cancel = id, cancel
	l.mu.Lock()
	l.links[id] = n
	l.mu.Unlock()
	go func() {
		for ctx.Err() == nil {
			cards, err := n.read(ctx)
			l.mu.Lock()
			if err == nil {
				n.seen, n.cards = time.Now(), cards
				l.vacate(n)
				for _, c := range cards {
					l.slot(ctx, n, c.ID)
				}
			}
			l.mu.Unlock()
			select {
			case <-ctx.Done():
			case <-time.After(every):
			}
		}
	}()
}

func cardID(link int64, card string) string {
	return "net:" + strconv.FormatInt(link, 10) + ":" + card
}

// slot gives a card its port at the engine and keeps a connection waiting there.
// Call it locked.
func (l *Hub) slot(ctx context.Context, n *link, card string) {
	id := cardID(n.id, card)
	if slices.ContainsFunc(l.slots, func(s slot) bool { return s.card == id }) {
		return
	}
	i := slices.IndexFunc(l.slots, func(s slot) bool { return s.card == "" }) // left by a removed card
	if i < 0 {
		if i = len(l.slots); i == motor.CardPorts {
			return
		}
		l.slots = append(l.slots, slot{})
	}
	ctx, cancel := context.WithCancel(ctx)
	l.slots[i] = slot{id, cancel}
	go motor.OfferCard(ctx, l.dir, i, func(engine net.Conn) {
		way, err := n.compute(ctx, card)
		if err != nil {
			log.Printf("%s: %v", n.name, err)
			engine.Close()
			return
		}
		stop := context.AfterFunc(ctx, func() { way.Close() })
		defer stop()
		defer l.wire(id)()
		Join(counted{engine, &l.moved}, way)
	})
}

// vacate frees the ports of cards that their computer no longer has. While a
// model is still connected, the port stays. Call it locked.
func (l *Hub) vacate(n *link) {
	for i, s := range l.slots {
		card, own := strings.CutPrefix(s.card, cardID(n.id, ""))
		if own && len(l.open[s.card]) == 0 && !slices.ContainsFunc(n.cards, func(c hardware.Card) bool { return c.ID == card }) {
			s.stop()
			l.slots[i] = slot{}
		}
	}
}

// wire remembers a connection to a card until the returned function is called.
func (l *Hub) wire(id string) func() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.last++
	number := l.last
	l.open[id] = append(l.open[id], number)
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.open[id] = slices.DeleteFunc(l.open[id], func(x int64) bool { return x == number })
	}
}

// counted adds up what passes through a connection.
type counted struct {
	net.Conn
	bytes *atomic.Int64
}

func (c counted) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.bytes.Add(int64(n))
	return n, err
}

func (c counted) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	c.bytes.Add(int64(n))
	return n, err
}

// Revoke makes the code of a computer invalid there. Helpers from before cannot
// do that and answer with an error.
func (l *Hub) Revoke(ctx context.Context, m Machine) error {
	n, err := newLink(m.Name, m.Address, m.Code)
	if err != nil {
		return err
	}
	r, err := n.request(ctx, "POST", revokePath)
	if err != nil {
		return err
	}
	res, err := n.http.Do(r)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s", ErrNoHelper, res.Status)
	}
	return nil
}

// SetFan passes the wish for the fans on to the computer of the card.
func (l *Hub) SetFan(ctx context.Context, id string, percent int) error {
	number, card, _ := strings.Cut(strings.TrimPrefix(id, "net:"), ":")
	key, _ := strconv.ParseInt(number, 10, 64) // 0 is never a computer
	l.mu.Lock()
	n := l.links[key]
	l.mu.Unlock()
	if n == nil {
		return core.ErrNotFound
	}
	r, err := n.request(ctx, "POST", fanPath+"?karte="+url.QueryEscape(card)+"&prozent="+strconv.Itoa(percent))
	if err != nil {
		return err
	}
	res, err := n.http.Do(r)
	if err != nil {
		return ErrNoHelper
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return core.ErrFan
	}
	return nil
}

func (l *Hub) sorted() []*link {
	list := []*link{}
	for _, n := range l.links {
		list = append(list, n)
	}
	slices.SortFunc(list, func(a, b *link) int { return cmp.Compare(a.id, b.id) })
	return list
}

// Now implements Cards.
func (l *Hub) Now(context.Context) State { return l.State() }

// State shows the cards of all computers. Those of one that is gone stay visible
// without readings, old ones must not look alive.
func (l *Hub) State() State {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := State{Cards: []hardware.Card{}, Machines: []core.NetMachine{}, Ports: map[string]string{}, Open: map[string][]int64{}, Moved: l.moved.Load()}
	for _, n := range l.sorted() {
		away := time.Since(n.seen) > silent
		m := core.NetMachine{ID: n.id, Name: n.name, Address: n.address, Online: !away, Cards: []string{}}
		for _, c := range n.cards {
			m.Cards = append(m.Cards, c.Name)
			c.ID, c.Place, c.Net, c.Away, c.Reserved = cardID(n.id, c.ID), n.name, true, away, false
			if away {
				c.VRAMUsed, c.TempC, c.PowerW, c.LoadPct, c.VoltageV, c.FanRPM = nil, nil, nil, nil, nil, nil
			}
			s.Cards = append(s.Cards, c)
		}
		s.Machines = append(s.Machines, m)
	}
	for i, x := range l.slots {
		if x.card != "" {
			s.Ports[x.card], s.Open[x.card] = motor.CardAddress(i), slices.Clone(l.open[x.card])
		}
	}
	return s
}
