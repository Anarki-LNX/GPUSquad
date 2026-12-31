package api

// Setup, login and the administration of people.

import (
	"context"
	"log"
	"net/http"
	"time"

	"kiserver/internal/auth"
	"kiserver/internal/core"
)

func (s *Server) account() {
	s.handle("GET /info", public, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		info := nameAndVersion()
		_, info["simulated"] = s.Backend.(interface{ SetScenario(string) error })
		info["secure"], info["setupNeeded"], info["user"], info["power"], info["accounts"] = s.Secure, false, nil, s.Power != nil, s.GiveAccount != nil
		if u.ID != 0 {
			info["user"], info["hidden"] = u, s.hidden()
			// Every visit renews the cookie, so that a login lasts.
			if c, err := r.Cookie(cookie); err == nil && s.Auth != nil {
				s.remember(w, c.Value)
			}
		} else {
			code, err := s.Auth.SetupCode()
			if err != nil {
				return err
			}
			info["setupNeeded"] = code != ""
		}
		return reply(w, info)
	})
	if s.Auth == nil {
		s.handle("GET /users", admin, func(w http.ResponseWriter, _ *http.Request, u auth.User) error { return reply(w, []auth.User{u}) })
		return
	}
	type credentials struct {
		Code     string `json:"code"`
		Name     string `json:"name"`
		Password string `json:"password"`
		Role     string `json:"role"`
		Terminal bool   `json:"terminal"`
	}
	s.handle("POST /setup", public, func(w http.ResponseWriter, r *http.Request, _ auth.User) error {
		var c credentials
		if err := read(w, r, &c); err != nil {
			return err
		}
		u, err := s.Auth.Setup(hostOf(r.RemoteAddr), c.Code, c.Name, c.Password)
		if err != nil {
			return err
		}
		s.record(u, "setup", u.Name, "")
		return s.logIn(w, u)
	})
	s.handle("POST /login", public, func(w http.ResponseWriter, r *http.Request, _ auth.User) error {
		var c credentials
		if err := read(w, r, &c); err != nil {
			return err
		}
		u, err := s.Auth.Login(hostOf(r.RemoteAddr), c.Name, c.Password)
		if err != nil {
			// The typed name is not logged: people sometimes type their password there.
			s.record(auth.User{}, "login_failed", "", hostOf(r.RemoteAddr))
			return err
		}
		s.record(u, "login", "", hostOf(r.RemoteAddr))
		return s.logIn(w, u)
	})
	s.handle("POST /logout", public, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		if c, err := r.Cookie(cookie); err == nil {
			if err := s.Auth.EndSession(c.Value); err != nil {
				return err
			}
		}
		http.SetCookie(w, &http.Cookie{Name: cookie, Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.Secure, SameSite: http.SameSiteStrictMode})
		return done(w, nil)
	})
	s.handle("GET /users", admin, func(w http.ResponseWriter, _ *http.Request, _ auth.User) error {
		users, err := s.Auth.Users()
		if err != nil {
			return err
		}
		return reply(w, users)
	})
	s.handle("POST /users", admin, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var c credentials
		if err := read(w, r, &c); err != nil {
			return err
		}
		created, err := s.Auth.Create(c.Name, c.Password, c.Role, c.Terminal)
		if err != nil {
			return err
		}
		s.record(u, "user_create", created.Name, created.Role)
		if created.Terminal {
			s.makeAccount(r.Context(), u, created.ID)
		}
		return reply(w, created)
	})
	s.handle("PATCH /users/{id}", admin, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := number(r, "id")
		if err != nil {
			return err
		}
		var c credentials
		if err := read(w, r, &c); err != nil {
			return err
		}
		before := s.person(id) // afterwards the real account is no longer known
		if err := s.Auth.Update(u.ID, id, c.Role, c.Terminal, c.Password); err != nil {
			return err
		}
		if !c.Terminal {
			s.endTerminals(before, false)
		} else if c.Role != "admin" || c.Password != "" && id != u.ID {
			s.endTerminals(before, true)
		}
		s.record(u, "user_change", r.PathValue("id"), c.Role)
		if c.Terminal {
			s.makeAccount(r.Context(), u, id)
		}
		return done(w, nil)
	})
	s.handle("POST /users/{id}/account", admin, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := number(r, "id")
		if err != nil {
			return err
		}
		return done(w, s.makeAccount(r.Context(), u, id))
	})
	s.handle("GET /backup", admin, func(w http.ResponseWriter, _ *http.Request, _ auth.User) error {
		if s.LastBackup == nil {
			return core.ErrNotFound
		}
		return reply(w, s.LastBackup())
	})
	s.handle("DELETE /users/{id}", admin, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := number(r, "id")
		if err != nil {
			return err
		}
		if id == u.ID {
			return core.ErrForbidden // nobody should lock themselves out by accident
		}
		s.endTerminals(s.person(id), false)
		// What is being written for them ends first. Numbers are given out again,
		// the text would land in the conversation of somebody else.
		release, err := s.answers.still(id, 0)
		if err != nil {
			return err
		}
		defer release()
		pictures := s.picturesOf(id)
		if err := s.Auth.Delete(id); err != nil {
			return err
		}
		for _, p := range pictures {
			if err := s.removePicture(p); err != nil {
				log.Printf("picture %d: %v", p, err)
			}
		}
		s.record(u, "user_delete", r.PathValue("id"), "")
		return done(w, nil)
	})
}

// makeAccount makes the Linux account that belongs to the right for terminals. When
// it fails, the person is still there and the list offers to try again.
func (s *Server) makeAccount(ctx context.Context, u auth.User, id int64) error {
	if s.GiveAccount == nil {
		return nil
	}
	users, err := s.Auth.Users()
	if err != nil {
		return err
	}
	for _, p := range users {
		if p.ID == id && p.Account == "" && p.Terminal {
			if err := s.GiveAccount(ctx, id); err != nil {
				log.Printf("account for person %d: %v", id, err)
				return core.ErrAccount
			}
			s.record(u, "user_account", p.Name, "")
		}
	}
	return nil
}

// endTerminals stops all terminals of a person who has lost the right, or only
// those of the real account.
func (s *Server) endTerminals(u auth.User, onlySystem bool) {
	if s.Terminals == nil || u.ID == 0 {
		return
	}
	if u.System != "" {
		p := u
		p.Account = u.System
		s.killTerminals(p)
	}
	if !onlySystem {
		s.killTerminals(u)
	}
}

// person returns somebody with their accounts, an empty one when unknown.
func (s *Server) person(id int64) auth.User {
	users, err := s.Auth.Users()
	if err != nil {
		log.Printf("people: %v", err)
	}
	for _, u := range users {
		if u.ID == id {
			return u
		}
	}
	return auth.User{}
}

func (s *Server) killTerminals(u auth.User) {
	c, err := s.Terminals(u)
	if err != nil {
		return // no account, so there are no terminals
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	list, err := c.List(ctx)
	if err != nil {
		log.Printf("terminals of %s: %v", u.Name, err)
		return
	}
	for _, t := range list {
		if belongs(t, u) {
			if err := c.Kill(ctx, t.ID); err != nil {
				log.Printf("terminal %s of %s: %v", t.ID, u.Name, err)
			}
		}
	}
}

func (s *Server) logIn(w http.ResponseWriter, u auth.User) error {
	token, err := s.Auth.StartSession(u.ID)
	if err != nil {
		return err
	}
	s.remember(w, token)
	return reply(w, u)
}

// remember lets the browser keep the login.
func (s *Server) remember(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{Name: cookie, Value: token, Path: "/", MaxAge: int(auth.SessionLife.Seconds()), HttpOnly: true, Secure: s.Secure, SameSite: http.SameSiteStrictMode})
}
