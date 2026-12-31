package api

// Terminals in the browser. The shells live in the terminal service, this file
// checks rights and passes the bytes on.

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/coder/websocket"

	"kiserver/internal/auth"
	"kiserver/internal/core"
	"kiserver/internal/crash"
	"kiserver/internal/terminals"
)

var colorName = regexp.MustCompile(`^[a-z0-9-]{0,20}$`)

// belongs says whether a terminal is shown to a person. Those without a name
// were opened over SSH by the same system user.
func belongs(t terminals.Info, u auth.User) bool { return t.User == u.Name || t.User == "" }

// systemPrefix marks terminals that run under the real account of an admin.
const systemPrefix = "system-"

// mayUseSystem needs all three: admin, the right for terminals, and an account
// that root has connected at the machine itself.
func mayUseSystem(u auth.User) bool { return u.System != "" && u.Admin() && u.Terminal }

// terminalsOf returns the service for work in projects or, for system, the one
// of the real account. Agents and projects never get the second one.
func (s *Server) terminalsOf(u auth.User, system bool) (terminals.Client, error) {
	if system {
		if !mayUseSystem(u) {
			return terminals.Client{}, core.ErrForbidden
		}
		u.Account = u.System
	}
	return s.Terminals(u)
}

func (s *Server) terminals() {
	if s.Terminals == nil {
		return
	}
	// own finds a terminal only if it belongs to the user.
	own := func(r *http.Request, u auth.User) (terminals.Client, string, error) {
		id, system := strings.CutPrefix(r.PathValue("id"), systemPrefix)
		c, err := s.terminalsOf(u, system)
		if err != nil {
			return c, "", err
		}
		list, err := c.List(r.Context())
		if err != nil {
			return c, "", err
		}
		for _, t := range list {
			if t.ID == id && belongs(t, u) {
				return c, t.ID, nil
			}
		}
		return c, "", core.ErrNotFound
	}
	type entry struct {
		terminals.Info
		System bool `json:"system"`
	}
	s.handle("GET /terminals", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		mine := []entry{}
		var problem error
		for _, system := range []bool{false, true} {
			if system && !mayUseSystem(u) {
				continue
			}
			c, err := s.terminalsOf(u, system)
			if err == nil {
				var list []terminals.Info
				if list, err = c.List(r.Context()); err == nil {
					for _, t := range list {
						if belongs(t, u) {
							if system {
								t.ID = systemPrefix + t.ID
							}
							mine = append(mine, entry{t, system})
						}
					}
				}
			}
			// One of the two is enough to show the page.
			if err != nil && (!system || problem != nil) {
				problem = err
			} else if err == nil && system {
				problem = nil
			}
		}
		if problem != nil {
			return problem
		}
		return reply(w, mine)
	})
	s.handle("POST /terminals", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var in struct {
			terminals.Options
			System bool `json:"system"`
		}
		if err := read(w, r, &in); err != nil {
			return err
		}
		o := in.Options
		if !colorName.MatchString(o.Color) {
			return core.ErrBadRequest
		}
		c, err := s.terminalsOf(u, in.System)
		if err != nil {
			return err
		}
		o.User, o.Dir = u.Name, ""
		id, err := c.Create(r.Context(), o)
		if err != nil {
			return err
		}
		if in.System {
			id = systemPrefix + id
			s.record(u, "terminal_system", terminals.CleanName(o.Name), u.System)
		} else {
			s.record(u, "terminal_open", terminals.CleanName(o.Name), "")
		}
		return reply(w, map[string]string{"id": id})
	})
	s.handle("PATCH /terminals/{id}", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var o terminals.Options
		if err := read(w, r, &o); err != nil {
			return err
		}
		if !colorName.MatchString(o.Color) {
			return core.ErrBadRequest
		}
		c, id, err := own(r, u)
		if err != nil {
			return err
		}
		return done(w, c.Rename(r.Context(), id, o.Name, o.Color))
	})
	s.handle("DELETE /terminals/{id}", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		c, id, err := own(r, u)
		if err != nil {
			return err
		}
		if err := c.Kill(r.Context(), id); err != nil {
			return err
		}
		s.record(u, "terminal_close", id, "")
		return done(w, nil)
	})
	s.handle("GET /terminals/{id}/ws", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		c, id, err := own(r, u)
		if err != nil {
			return err
		}
		system := strings.HasPrefix(r.PathValue("id"), systemPrefix)
		shell, err := c.Dial(r.Context(), id)
		if err != nil {
			return err
		}
		defer shell.CloseNow()
		// Accept only takes connections of the own page: it compares Origin and Host.
		browser, err := websocket.Accept(w, r, nil)
		if err != nil {
			return nil // Accept has already answered
		}
		defer browser.CloseNow()
		browser.SetReadLimit(1 << 20)
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		go func() { // a removed right or a logout ends the connection
			defer cancel() // also after a crash: then nobody checks any more
			defer crash.Catch("terminal", nil)
			for {
				select {
				case <-ctx.Done():
					return
				case <-time.After(3 * time.Second):
					if now, err := s.who(r); err != nil || !now.Terminal || system && !mayUseSystem(now) {
						browser.Close(websocket.StatusPolicyViolation, "unauthorized")
						cancel()
						return
					}
				}
			}
		}()
		go func() {
			defer cancel()
			defer crash.Catch("terminal", nil)
			pass(ctx, browser, shell)
		}()
		pass(ctx, shell, browser)
		browser.Close(websocket.StatusNormalClosure, "")
		return nil
	})
}

// pass copies messages until one side ends.
func pass(ctx context.Context, from, to *websocket.Conn) {
	for {
		kind, data, err := from.Read(ctx)
		if err != nil {
			return
		}
		limit, cancel := context.WithTimeout(ctx, 10*time.Second)
		err = to.Write(limit, kind, data)
		cancel()
		if err != nil {
			return
		}
	}
}
