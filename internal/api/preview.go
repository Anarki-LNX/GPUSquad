package api

// Preview of web pages in a project. Such a page was written by a model, so it
// is treated like a stranger: it runs in a sandbox without the login of the
// person, may only load files of its own project, and reaches nothing else.

import (
	"crypto/rand"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"kiserver/internal/auth"
	"kiserver/internal/core"
	"kiserver/internal/terminals"
)

const (
	previewLife = time.Hour
	maxPreviews = 200
)

type preview struct {
	project string
	until   time.Time
	login   *http.Request // only its headers, to check the login again
}

// previews are the secret addresses that are valid right now.
type previews struct {
	mu   sync.Mutex
	open map[string]preview
}

func (p *previews) add(project string, r *http.Request) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	for token, v := range p.open {
		if now.After(v.until) {
			delete(p.open, token)
		}
	}
	if len(p.open) >= maxPreviews {
		return "", core.ErrBusy
	}
	if p.open == nil {
		p.open = map[string]preview{}
	}
	token := strings.ToLower(rand.Text())
	p.open[token] = preview{project, now.Add(previewLife), &http.Request{Header: r.Header.Clone()}}
	return token, nil
}

func (p *previews) find(token string) (preview, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	v, ok := p.open[token]
	return v, ok && time.Now().Before(v.until)
}

func (s *Server) preview() {
	s.handle("POST /projects/{id}/preview", terminal, func(w http.ResponseWriter, r *http.Request, _ auth.User) error {
		token, err := s.previews.add(r.PathValue("id"), r)
		if err != nil {
			return err
		}
		return reply(w, map[string]string{"address": "/preview/" + token + "/"})
	})
	// Without /api: relative links of the page must stay below its own address.
	s.mux.HandleFunc("GET /preview/{token}/{path...}", func(w http.ResponseWriter, r *http.Request) {
		v, ok := s.previews.find(r.PathValue("token"))
		if !ok {
			fail(w, core.ErrNotFound)
			return
		}
		u, err := s.who(v.login)
		if err != nil || !u.Terminal {
			fail(w, core.ErrNotFound)
			return
		}
		c, err := s.Terminals(u)
		if err != nil {
			fail(w, err)
			return
		}
		name := path.Clean("/" + r.PathValue("path"))
		if name == "/" || strings.HasSuffix(r.URL.Path, "/") {
			name = path.Join(name, "index.html")
		}
		var data []byte
		if err := c.Project(r.Context(), "GET", terminals.Part(v.project)+"/raw?path="+url.QueryEscape("Arbeit"+name), terminals.ProjectRequest{}, &data); err != nil {
			fail(w, err)
			return
		}
		kind := mime.TypeByExtension(strings.ToLower(path.Ext(name)))
		if kind == "" {
			kind = "text/plain; charset=utf-8"
		}
		scheme := "http://"
		if s.Secure {
			scheme = "https://"
		}
		own := scheme + r.Host + "/preview/" + r.PathValue("token") + "/"
		h := w.Header()
		h.Set("Content-Type", kind)
		h.Set("Cache-Control", "no-store")
		h.Set("Access-Control-Allow-Origin", "*") // the sandbox has no origin; the address itself is the secret
		h.Set("Content-Security-Policy", "sandbox allow-scripts allow-forms; default-src 'none'; script-src 'unsafe-inline' "+own+"; style-src 'unsafe-inline' "+own+
			"; img-src data: blob: "+own+"; font-src data: "+own+"; media-src data: blob: "+own+"; connect-src "+own+"; base-uri 'none'; form-action 'none'; frame-ancestors 'self'")
		w.Write(data)
	})
}
