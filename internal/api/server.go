// Package api serves the versioned interface under /api/v1 and the web UI.
// The contract is docs/SCHNITTSTELLE.md. Every address names the right it
// needs; without one of the levels below it cannot be registered.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"kiserver/internal/auth"
	"kiserver/internal/brand"
	"kiserver/internal/chatgpt"
	"kiserver/internal/core"
	"kiserver/internal/crash"
	"kiserver/internal/events"
	"kiserver/internal/images"
	"kiserver/internal/netcards"
	"kiserver/internal/projects"
	"kiserver/internal/providers"
	"kiserver/internal/secret"
	"kiserver/internal/speech"
	"kiserver/internal/store"
	"kiserver/internal/terminals"
)

// level is the right that an address needs.
type level int

const (
	public level = iota
	user
	terminal // the right to use terminals, and a recent login
	admin
)

const cookie = "session"

// iconTypes are the types that Go only knows if the system has a list of them.
var iconTypes = map[string]string{".ico": "image/x-icon", ".webmanifest": "application/manifest+json"}

// Server holds everything the addresses need. Auth and Store are nil when a
// simulated machine runs without login.
type Server struct {
	Backend core.Backend
	Auth    *auth.Auth
	Store   *store.Store
	Web     fs.FS
	Hosts   func() []string // allowed host names, stops DNS rebinding
	Secure  bool            // connection is encrypted
	// Terminals returns the terminal service that belongs to a person, nil: none.
	Terminals func(auth.User) (terminals.Client, error)

	Secrets *secret.Box     // encrypts the keys of external providers
	Net     *netcards.List  // cards of other computers, nil: none possible
	ChatGPT *chatgpt.Client // replaced in tests

	// Power restarts or switches off the computer ("reboot", "poweroff"), nil: not here.
	Power func(ctx context.Context, what string) error

	// GiveAccount makes a Linux account for a person, nil: terminals need none here.
	GiveAccount func(ctx context.Context, userID int64) error
	// LastBackup says how the backup of the last night went, nil: there are none.
	LastBackup func() any

	Painter    images.Painter // nil: no pictures
	PictureDir string

	Speech speech.Engine // nil: nobody can speak here

	Search string // address of the search on this computer, empty: none

	mux     *http.ServeMux
	answers answers
	meter   meter
	plans   plans
	easel   easel
	mods    modules
	speech  talking

	previews previews
	bells    bells
}

type handler func(w http.ResponseWriter, r *http.Request, u auth.User) error

// Handler registers all addresses.
func (s *Server) Handler() http.Handler {
	s.mux = http.NewServeMux()
	s.account()
	s.modules()
	s.machine()
	s.library()
	s.chats()
	s.terminals()
	s.projects()
	s.sources()
	s.externals()
	s.pictures()
	s.speaking()
	s.programs()
	s.machines()
	s.fans()
	s.power()
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) { fail(w, core.ErrNotFound) })
	files := http.FileServerFS(s.Web)
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/assets/"): // names contain a hash
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		case strings.HasPrefix(r.URL.Path, "/icons/"): // same names after an update
			w.Header().Set("Cache-Control", "public, max-age=86400")
		default:
			w.Header().Set("Cache-Control", "no-cache")
		}
		if t := iconTypes[path.Ext(r.URL.Path)]; t != "" {
			w.Header().Set("Content-Type", t)
		}
		files.ServeHTTP(w, r)
	})

	protected := http.NewCrossOriginProtection().Handler(s.mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !slices.Contains(s.Hosts(), hostOf(r.Host)) {
			http.Error(w, "unknown host name", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		// No page gets the microphone unless a module that is switched on needs it.
		h.Set("Permissions-Policy", s.permissions())
		// Inline styles are needed by the docking and terminal libraries.
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		protected.ServeHTTP(w, r)
	})
}

// handle registers an address together with the right it needs.
func (s *Server) handle(pattern string, need level, do handler) {
	method, path, _ := strings.Cut(pattern, " ")
	s.mux.HandleFunc(method+" /api/v1"+path, func(w http.ResponseWriter, r *http.Request) {
		u, err := s.who(r)
		if need != public && err != nil {
			fail(w, err)
			return
		}
		switch {
		case need == admin && !u.Admin(), need == terminal && !u.Terminal:
			fail(w, core.ErrForbidden)
			return
		}
		if err := do(w, r, u); err != nil {
			fail(w, err)
		}
	})
}

// who finds the logged in user.
func (s *Server) who(r *http.Request) (auth.User, error) {
	if s.Auth == nil {
		return auth.User{ID: 1, Name: "Simulation", Role: "admin", Terminal: true}, nil
	}
	c, err := r.Cookie(cookie)
	if err != nil {
		return auth.User{}, core.ErrUnauthorized
	}
	return s.Auth.Check(c.Value)
}

// record writes to the log. A failing log must not stop the action, but it is reported.
func (s *Server) record(u auth.User, action, target, detail string) {
	if s.Store == nil {
		return
	}
	if err := s.Store.Log(u.Name, action, target, detail); err != nil {
		log.Printf("log entry %s was not written: %v", action, err)
	}
}

func whoIs(u auth.User) core.Who { return core.Who{ID: u.ID, Admin: u.Admin()} }

// machine registers state, events and the actions on models.
func (s *Server) machine() {
	b := s.Backend
	s.handle("GET /state", user, func(w http.ResponseWriter, _ *http.Request, _ auth.User) error {
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write(b.JSON())
		return ignore(err)
	})
	s.handle("GET /events", user, s.stream)
	if sim, ok := b.(interface{ SetScenario(string) error }); ok {
		s.handle("POST /scenario/{id}", user, func(w http.ResponseWriter, r *http.Request, _ auth.User) error {
			return done(w, sim.SetScenario(r.PathValue("id")))
		})
	}
	s.handle("POST /models/{id}/load", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var body struct {
			StartCard string `json:"startCard"`
			Confirm   bool   `json:"confirm"`
		}
		if err := read(w, r, &body); err != nil {
			return err
		}
		if err := b.Load(r.PathValue("id"), body.StartCard, body.Confirm, whoIs(u)); err != nil {
			return err
		}
		s.record(u, "model_load", r.PathValue("id"), "")
		return done(w, nil)
	})
	s.handle("POST /models/{id}/unload", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		if err := b.Unload(r.PathValue("id"), whoIs(u)); err != nil {
			return err
		}
		s.record(u, "model_unload", r.PathValue("id"), "")
		return done(w, nil)
	})
	s.handle("POST /models/{id}/ask", user, func(w http.ResponseWriter, r *http.Request, _ auth.User) error {
		return done(w, b.Ask(r.PathValue("id")))
	})
	s.handle("DELETE /jobs/{id}", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := number(r, "id")
		if err != nil {
			return err
		}
		return done(w, b.CancelJob(int(id), whoIs(u)))
	})
	s.handle("GET /log", admin, func(w http.ResponseWriter, r *http.Request, _ auth.User) error {
		if s.Store == nil {
			return reply(w, []store.Entry{})
		}
		before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64) // missing means newest
		entries, err := s.Store.Entries(before)
		if err != nil {
			return err
		}
		return reply(w, entries)
	})
}

// stream sends the complete state first and every change afterwards. The
// session is checked again regularly, so that a removed right ends the stream.
func (s *Server) stream(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ch, cancel := s.Backend.Events().Subscribe()
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	out := http.NewResponseController(w)
	fmt.Fprintf(w, "retry: 1000\nevent: modules\ndata: %s\n\nevent: state\ndata: %s\n\n", s.hiddenJSON(), s.Backend.JSON())
	out.Flush()
	checked := time.Now()
	for {
		var e events.Event
		var ok bool
		select {
		case <-r.Context().Done():
			return nil
		case e, ok = <-ch:
		}
		if !ok {
			return nil
		}
		if time.Since(checked) > 5*time.Second {
			if _, err := s.who(r); err != nil {
				return nil
			}
			checked = time.Now()
		}
		out.SetWriteDeadline(time.Now().Add(writeTime))
		if _, err := fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", e.Seq, e.Type, e.Data); err != nil {
			return nil
		}
		out.Flush()
		// The limit is for this event only, see eventWriter.
		out.SetWriteDeadline(time.Time{})
	}
}

func hostOf(hostport string) string {
	if host, _, err := net.SplitHostPort(hostport); err == nil {
		return strings.ToLower(host)
	}
	return strings.ToLower(strings.Trim(hostport, "[]"))
}

// number reads a numeric part of the path.
func number(r *http.Request, name string) (int64, error) {
	v, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		return 0, core.ErrNotFound
	}
	return v, nil
}

// read decodes the request body, at most 1 MiB.
func read(w http.ResponseWriter, r *http.Request, v any) error {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		return core.ErrBadRequest
	}
	return nil
}

func reply(w http.ResponseWriter, v any) error {
	w.Header().Set("Content-Type", "application/json")
	return ignore(json.NewEncoder(w).Encode(v))
}

func done(w http.ResponseWriter, err error) error {
	if err != nil {
		return err
	}
	return reply(w, map[string]bool{"ok": true})
}

// ignore drops errors of a connection that the browser has already closed.
func ignore(error) error { return nil }

// codes are the errors that a client may see, everything else is internal.
var codes = map[error]int{
	core.ErrNotFound: 404, core.ErrModuleOff: 404, core.ErrBadRequest: 400, core.ErrUnauthorized: 401, core.ErrForbidden: 403,
	core.ErrDoesNotFit: 409, core.ErrNeedsConfirm: 409, core.ErrBusy: 409, core.ErrAnswering: 409, errNoTeam: 502, images.ErrMissing: 409, images.ErrFailed: 502, errManyPictures: 429, crash.Err: 500, core.ErrCards: 502, core.ErrNotLoaded: 409, core.ErrAlreadyLoaded: 409,
	core.ErrEngine: 502, core.ErrCardLost: 502, core.ErrModel: 502, core.ErrPower: 502, core.ErrNoSpace: 507, core.ErrUnreachable: 502, core.ErrNoAccount: 409,
	speech.ErrMissing: 409, speech.ErrFailed: 502, core.ErrNoCard: 409, core.ErrNoMemory: 409,
	chatgpt.ErrAddress: 400, chatgpt.ErrDeclined: 409, chatgpt.ErrLogin: 409, chatgpt.ErrLimit: 429, chatgpt.ErrNotEligible: 409, auth.ErrWrongLogin: 401, core.ErrFan: 409, core.ErrStalled: 502, core.ErrPorts: 409, core.ErrNotYours: 403, netcards.ErrWrongServer: 409, netcards.ErrNoHelper: 409, netcards.ErrInUse: 409, providers.ErrWrongKey: 409, providers.ErrLimit: 429, providers.ErrRefused: 502, auth.ErrWrongCode: 401, auth.ErrTooMany: 429, auth.ErrWeakPassword: 400,
	core.ErrNameTaken: 409, core.ErrNoSandbox: 409, projects.ErrConflict: 409, projects.ErrChanged: 409, core.ErrLocalOnly: 409, core.ErrWorking: 409, core.ErrTooLong: 409, core.ErrCutOff: 409, core.ErrAccount: 502, auth.ErrLastAdmin: 409, auth.ErrSetupDone: 409,
}

var errManyPictures = errors.New("many_pictures")

// publicError returns the key of an error that a client may see.
func publicError(err error) string {
	for known := range codes {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	log.Printf("internal error: %v", err)
	return "internal"
}

func fail(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	for known, c := range codes {
		if errors.Is(err, known) {
			code = c
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": publicError(err)})
}

// nameAndVersion is the part of /info that never changes.
func nameAndVersion() map[string]any {
	return map[string]any{"name": brand.Title, "version": brand.Version}
}
