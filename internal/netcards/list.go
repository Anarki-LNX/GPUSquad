package netcards

import (
	"cmp"
	"context"
	"log"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/crash"
	"kiserver/internal/hardware"
	"kiserver/internal/secret"
	"kiserver/internal/store"
)

// Cards is a Hub, here or in the service.
type Cards interface {
	State() State
	Now(ctx context.Context) State // the same, but never some moments old
	Sync(ctx context.Context, list []Machine) error
	Probe(ctx context.Context, m Machine) error
	Revoke(ctx context.Context, m Machine) error
	SetFan(ctx context.Context, card string, percent int) error
}

// List remembers the computers with cards and tells the hub about them. Use New.
type List struct {
	store   *store.Store
	secrets *secret.Box
	hub     Cards
	mu      sync.Mutex // one change of the list at a time
	sealed  atomic.Pointer[[]core.NetMachine]
}

// New keeps the hub up to date until ctx ends.
func New(ctx context.Context, s *store.Store, box *secret.Box, hub Cards) (*List, error) {
	l := &List{store: s, secrets: box, hub: hub}
	l.sealed.Store(&[]core.NetMachine{})
	if _, err := l.known(); err != nil {
		return nil, err
	}
	go func() {
		told := ""
		for ctx.Err() == nil {
			trouble := ""
			if err := l.look(ctx); err != nil && ctx.Err() == nil {
				trouble = err.Error()
			}
			if trouble != told && trouble != "" {
				log.Printf("cards of other computers: %s", trouble)
			}
			told = trouble
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
		}
	}()
	return l, nil
}

func (l *List) look(ctx context.Context) (err error) {
	defer crash.Catch("cards of other computers", &err)
	return l.sync(ctx)
}

// known returns the computers whose code can be read. The others stay visible as
// sealed ones, so that they can be removed or entered again.
func (l *List) known() ([]Machine, error) {
	type row struct {
		Machine
		sealed []byte
	}
	rows, err := store.List(l.store, func(scan func(...any) error) (r row, err error) {
		return r, scan(&r.ID, &r.Name, &r.Address, &r.sealed)
	}, "SELECT id,name,address,secret FROM net_machines ORDER BY id")
	list, sealed := []Machine{}, []core.NetMachine{}
	defer func() { l.sealed.Store(&sealed) }()
	for _, r := range rows {
		code, err := l.secrets.Open(r.sealed, r.Address)
		if err != nil { // after moving to other hardware, it has to be connected again
			sealed = append(sealed, core.NetMachine{ID: r.ID, Name: r.Name, Address: r.Address, Sealed: true, Cards: []string{}})
			continue
		}
		r.Code = code
		list = append(list, r.Machine)
	}
	return list, err
}

// sync tells the hub about the computers when it knows others, for example
// after its service has started again.
func (l *List) sync(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	list, err := l.known()
	if err != nil {
		return err
	}
	there := l.hub.State().Machines
	if slices.EqualFunc(list, there, func(a Machine, b core.NetMachine) bool {
		return a.ID == b.ID && a.Name == b.Name && a.Address == b.Address
	}) {
		return nil
	}
	return l.hub.Sync(ctx, list)
}

// Cards lists the cards of all computers.
func (l *List) Cards() []hardware.Card { return l.hub.State().Cards }

// Machines describes the computers for the UI.
func (l *List) Machines() []core.NetMachine {
	return slices.Concat([]core.NetMachine{}, l.hub.State().Machines, *l.sealed.Load())
}

// Endpoint is where the engine finds a card.
func (l *List) Endpoint(id string) (string, bool) {
	address, ok := l.hub.State().Ports[id]
	return address, ok
}

// Open are the connections of the engine to a card.
func (l *List) Open(id string) []int64 { return l.hub.State().Open[id] }

// Moved is how many bytes have gone to all cards and back.
func (l *List) Moved() int64 { return l.hub.State().Moved }

// SetFan passes the wish for the fans on to the computer of the card.
func (l *List) SetFan(ctx context.Context, id string, percent int) error {
	return l.hub.SetFan(ctx, id, percent)
}

// Add connects a computer after it has proved that it fits the code.
func (l *List) Add(ctx context.Context, name, address, code string) (core.NetMachine, error) {
	name = strings.TrimSpace(name)
	n, err := newLink(name, address, code)
	if err != nil || name == "" || len([]rune(name)) > 40 {
		return core.NetMachine{}, core.ErrBadRequest
	}
	m := Machine{Name: name, Address: n.address, Code: n.key + n.check}
	if err := l.hub.Probe(ctx, m); err != nil {
		return core.NetMachine{}, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	list, err := l.known()
	if err != nil {
		return core.NetMachine{}, err
	}
	if slices.ContainsFunc(list, func(x Machine) bool { return x.Address == m.Address }) {
		return core.NetMachine{}, core.ErrNameTaken
	}
	// An entry that nobody can read any more gives its address free.
	for _, x := range *l.sealed.Load() {
		if x.Address == m.Address {
			if _, err := l.store.DB.Exec("DELETE FROM net_machines WHERE id=?", x.ID); err != nil {
				return core.NetMachine{}, err
			}
		}
	}
	r, err := l.store.DB.Exec("INSERT INTO net_machines (name,address,secret) VALUES (?,?,?)", name, m.Address, l.secrets.Seal(m.Code, m.Address))
	if err != nil {
		return core.NetMachine{}, err
	}
	if m.ID, err = r.LastInsertId(); err != nil {
		return core.NetMachine{}, err
	}
	if list, err = l.known(); err != nil {
		return core.NetMachine{}, err
	}
	return core.NetMachine{ID: m.ID, Name: name, Address: m.Address, Online: true, Cards: []string{}}, l.hub.Sync(ctx, list)
}

// Remove forgets a computer and makes its code invalid there. It refuses while a
// model still lies on its cards, or when that is not known. revoked is false when
// the computer is off or its helper too old: then the code still counts there.
func (l *List) Remove(ctx context.Context, id int64) (revoked bool, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	list, err := l.known()
	if err != nil {
		return false, err
	}
	if i := slices.IndexFunc(list, func(m Machine) bool { return m.ID == id }); i >= 0 {
		now := l.hub.Now(ctx)
		if now.Open == nil {
			return false, core.ErrEngine
		}
		for card, open := range now.Open {
			if len(open) > 0 && strings.HasPrefix(card, cardID(id, "")) {
				return false, ErrInUse
			}
		}
		if err := l.hub.Revoke(ctx, list[i]); err != nil {
			log.Printf("%s: the code still counts there: %v", list[i].Name, err)
		} else {
			revoked = true
		}
	}
	r, err := l.store.DB.Exec("DELETE FROM net_machines WHERE id=?", id)
	if err != nil {
		return revoked, err
	}
	if n, err := r.RowsAffected(); err != nil || n == 0 {
		return revoked, cmp.Or(err, error(core.ErrNotFound))
	}
	list, err = l.known()
	if err != nil {
		return revoked, err
	}
	return revoked, l.hub.Sync(ctx, slices.DeleteFunc(list, func(m Machine) bool { return m.ID == id }))
}
