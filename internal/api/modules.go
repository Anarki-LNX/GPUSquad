package api

// Modules are functions that an admin can switch off. Then the addresses of a
// module answer module_off, its menu item goes and what it runs ends. What
// people have made with it stays.

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"slices"
	"sync"
	"time"

	"kiserver/internal/auth"
	"kiserver/internal/core"
	"kiserver/internal/module"
	"kiserver/internal/store"
)

// behind is what the program of the server does for a module.
type behind struct {
	ready func(ctx context.Context) bool // everything it needs is set up
	busy  func() (bool, error)           // something would be interrupted
	turn  func(ctx context.Context, on bool) error
}

type modules struct {
	turning sync.Mutex // one change at a time
	mu      sync.Mutex
	on      map[string]bool
	parts   map[string]behind
}

func (s *Server) isOn(id string) bool {
	s.mods.mu.Lock()
	defer s.mods.mu.Unlock()
	return s.mods.on[id]
}

// within registers addresses that only exist while a module is switched on.
func (s *Server) within(id string) func(pattern string, need level, do handler) {
	return func(pattern string, need level, do handler) {
		s.handle(pattern, need, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			if !s.isOn(id) {
				return core.ErrModuleOff
			}
			return do(w, r, u)
		})
	}
}

// hidden are the pages of the modules that are switched off.
func (s *Server) hidden() []string {
	pages := []string{}
	for _, m := range module.All() {
		if !s.isOn(m.ID) {
			pages = append(pages, m.Page)
		}
	}
	return pages
}

func (s *Server) hiddenJSON() []byte {
	b, err := json.Marshal(s.hidden())
	if err != nil {
		panic(err) // only plain values
	}
	return b
}

// permissions is what the browser may let our page use.
func (s *Server) permissions() string {
	who := ""
	for _, m := range module.All() {
		if slices.Contains(m.Uses, "mikrofon") && s.isOn(m.ID) {
			who = "self"
		}
	}
	return "microphone=(" + who + "), camera=(), geolocation=()"
}

// modules has to come before the parts of the modules.
func (s *Server) modules() {
	on := map[string]bool{}
	if s.Store == nil { // a simulation without login keeps nothing
		for _, m := range module.All() {
			on[m.ID] = true
		}
	} else {
		list, err := store.List(s.Store, func(scan func(...any) error) (id string, err error) { return id, scan(&id) }, "SELECT id FROM modules WHERE enabled=1")
		if err != nil {
			log.Printf("modules: %v", err) // then they stay switched off
		}
		for _, id := range list {
			on[id] = true
		}
	}
	s.mods.mu.Lock()
	s.mods.on, s.mods.parts = on, map[string]behind{}
	s.mods.mu.Unlock()

	s.handle("GET /modules", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		type part struct {
			Text    module.Text `json:"text"`
			License string      `json:"license"`
			Source  string      `json:"source"`
		}
		type entry struct {
			ID      string      `json:"id"`
			Version string      `json:"version"`
			License string      `json:"license"`
			Name    module.Text `json:"name"`
			Short   module.Text `json:"short"`
			Data    module.Text `json:"data"`
			Page    string      `json:"page"`
			Uses    []string    `json:"uses"`
			DiskMiB int64       `json:"diskMiB"`
			RAMMiB  *int64      `json:"ramMiB"`
			VRAMMiB *int64      `json:"vramMiB"`
			On      bool        `json:"on"`
			Ready   *bool       `json:"ready"` // nil: only known while it is switched on
			Parts   []part      `json:"parts"` // programs and models of others
		}
		list := []entry{}
		for _, m := range module.All() {
			e := entry{m.ID, m.Version, m.Licence, m.Name, m.Short, m.Data, m.Page, append([]string{}, m.Uses...), m.DiskMiB, m.RAMMiB, m.VRAMMiB, s.isOn(m.ID), nil, []part{}}
			for _, f := range m.Files {
				e.Parts = append(e.Parts, part{f.Credit, f.Licence, f.Source})
			}
			if !e.On && !u.Admin() {
				continue
			}
			if e.On {
				p, here := s.mods.parts[m.ID]
				ready := here && p.ready(r.Context())
				e.Ready = &ready
			}
			list = append(list, e)
		}
		return reply(w, list)
	})
	s.handle("PUT /modules/{id}", admin, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		m, known := module.Find(r.PathValue("id"))
		if !known {
			return core.ErrNotFound
		}
		var in struct {
			On      *bool `json:"on"`
			Confirm bool  `json:"confirm"`
		}
		if err := read(w, r, &in); err != nil {
			return err
		}
		if in.On == nil {
			return core.ErrBadRequest
		}
		return done(w, s.turnModule(r.Context(), u, m.ID, *in.On, in.Confirm))
	})
}

func (s *Server) turnModule(ctx context.Context, u auth.User, id string, on, confirm bool) error {
	s.mods.turning.Lock()
	defer s.mods.turning.Unlock()
	if s.isOn(id) == on {
		return nil
	}
	p, here := s.mods.parts[id]
	if here && !on && !confirm {
		busy, err := p.busy()
		if err != nil {
			return err
		}
		if busy {
			return core.ErrNeedsConfirm
		}
	}
	if s.Store != nil {
		if _, err := s.Store.DB.Exec("INSERT INTO modules (id,enabled) VALUES (?,?) ON CONFLICT (id) DO UPDATE SET enabled=excluded.enabled", id, on); err != nil {
			return err
		}
	}
	s.mods.mu.Lock()
	s.mods.on[id] = on
	s.mods.mu.Unlock()
	if on {
		s.record(u, "module_on", id, "")
	} else {
		s.record(u, "module_off", id, "")
	}
	s.Backend.Events().Publish("modules", s.hiddenJSON())
	if !here {
		return nil
	}
	// A browser that leaves now must not stop it half way.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := p.turn(ctx, on); err != nil { // the switch counts, what is left over ends by itself
		log.Printf("module %s: %v", id, err)
	}
	return nil
}

// turnPictures starts or ends everything that belongs to pictures. A picture
// that is being painted goes back into the queue.
func (s *Server) turnPictures(ctx context.Context, on bool) error {
	if canvas, ok := s.Backend.(Canvas); ok {
		defer canvas.Pictures(on)
	}
	if on {
		s.easel.call()
		return nil
	}
	s.easel.change(func() {
		if s.easel.cancel != nil {
			s.easel.cancel()
		}
	})
	for working := true; working; {
		s.easel.change(func() { working = s.easel.id != 0 })
		if working {
			select {
			case <-ctx.Done():
				return fmt.Errorf("the picture did not end: %w", ctx.Err())
			case <-time.After(20 * time.Millisecond):
			}
		}
	}
	s.easel.call() // so that the painter is no longer shown
	if service, ok := s.Painter.(interface{ End(context.Context) error }); ok {
		return service.End(ctx)
	}
	return nil
}
