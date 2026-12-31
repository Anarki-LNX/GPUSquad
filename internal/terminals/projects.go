package terminals

// Projects and agent tools, carried out under the account of the person.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"

	"kiserver/internal/core"
	"kiserver/internal/projects"
)

// known are the errors that travel between service and server.
var known = []error{core.ErrNotFound, core.ErrBadRequest, core.ErrNameTaken, core.ErrNoSandbox, core.ErrBusy, core.ErrEngine, projects.ErrConflict, projects.ErrChanged}

func remoteError(body io.Reader) error {
	text, _ := io.ReadAll(io.LimitReader(body, 200)) // unreadable means unknown
	for _, e := range known {
		if e.Error() == string(text) || e.Error()+"\n" == string(text) {
			return e
		}
	}
	return core.ErrEngine
}

// ProjectRequest is what the server asks for.
type ProjectRequest struct {
	Name    string            `json:"name"`
	Goal    string            `json:"goal"`
	Summary string            `json:"summary"`
	Who     string            `json:"who"`
	By      string            `json:"by"`
	Path    string            `json:"path"`
	Text    string            `json:"text"`
	Before  string            `json:"before"` // what the person has seen before the change
	Status  string            `json:"status"`
	Tool    projects.ToolCall `json:"tool"`
}

func (s *Service) projectRoutes(mux *http.ServeMux) {
	p := s.projects
	handle := func(pattern string, do func(r *http.Request, in ProjectRequest) (any, error)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			var in ProjectRequest
			if r.Method == "POST" && json.NewDecoder(r.Body).Decode(&in) != nil {
				http.Error(w, core.ErrBadRequest.Error(), http.StatusBadRequest)
				return
			}
			out, err := do(r, in)
			if err != nil {
				message := core.ErrEngine.Error()
				for _, e := range known {
					if errors.Is(err, e) {
						message = e.Error()
					}
				}
				if message == core.ErrEngine.Error() {
					log.Printf("project: %v", err)
				}
				http.Error(w, message, http.StatusConflict)
				return
			}
			json.NewEncoder(w).Encode(out)
		})
	}
	handle("GET /projects", func(r *http.Request, _ ProjectRequest) (any, error) { return p.List(r.Context()) })
	handle("POST /projects", func(r *http.Request, in ProjectRequest) (any, error) {
		return p.Create(r.Context(), in.Name, in.Goal, in.Who)
	})
	handle("GET /projects/{id}/files", func(r *http.Request, _ ProjectRequest) (any, error) {
		return p.Files(r.PathValue("id"), r.URL.Query().Get("path"))
	})
	handle("GET /projects/{id}/timeline", func(r *http.Request, _ ProjectRequest) (any, error) {
		return p.Timeline(r.Context(), r.PathValue("id"), r.URL.Query().Get("busy") != "")
	})
	handle("GET /projects/{id}/diff/{rev}", func(r *http.Request, _ ProjectRequest) (any, error) {
		text, err := p.Diff(r.Context(), r.PathValue("id"), r.PathValue("rev"))
		return map[string]string{"text": text}, err
	})
	handle("POST /projects/{id}/undo/{rev}", func(r *http.Request, in ProjectRequest) (any, error) {
		return map[string]bool{"ok": true}, p.Undo(r.Context(), r.PathValue("id"), r.PathValue("rev"), in.Who)
	})
	ok := map[string]bool{"ok": true}
	handle("GET /projects/{id}/text", func(r *http.Request, _ ProjectRequest) (any, error) {
		return p.Read(r.PathValue("id"), r.URL.Query().Get("path"))
	})
	handle("GET /projects/{id}/raw", func(r *http.Request, _ ProjectRequest) (any, error) {
		return p.Raw(r.PathValue("id"), r.URL.Query().Get("path"))
	})
	handle("GET /projects/{id}/context", func(r *http.Request, _ ProjectRequest) (any, error) {
		text, err := p.Context(r.PathValue("id"), cmp.Or(r.URL.Query().Get("role"), "FACHAGENT"))
		return map[string]string{"text": text}, err
	})
	handle("POST /projects/{id}/text", func(r *http.Request, in ProjectRequest) (any, error) {
		return ok, p.SetText(r.Context(), r.PathValue("id"), in.Path, in.Text, in.Before, in.Who)
	})
	handle("POST /projects/{id}/status", func(r *http.Request, in ProjectRequest) (any, error) {
		return ok, p.SetStatus(r.Context(), r.PathValue("id"), in.Status, in.Who)
	})
	// Not below /projects: the name of a project could be the same.
	handle("GET /workspace", func(r *http.Request, _ ProjectRequest) (any, error) { return p.Shared(r.Context()) })
	handle("POST /workspace", func(r *http.Request, in ProjectRequest) (any, error) {
		return ok, p.SetShared(r.Context(), in.Path, in.Text, in.Before, in.Who)
	})
	handle("POST /projects/{id}/commit", func(r *http.Request, in ProjectRequest) (any, error) {
		rev, err := p.Commit(r.Context(), r.PathValue("id"), in.Summary, in.Who, in.By)
		return map[string]string{"text": rev}, err
	})
	handle("POST /projects/{id}/tool", func(r *http.Request, in ProjectRequest) (any, error) {
		text, err := p.Tool(r.Context(), r.PathValue("id"), in.Tool)
		return map[string]string{"text": text}, err
	})
}

// Project asks the service about projects; path begins behind /projects.
func (c Client) Project(ctx context.Context, method, path string, in ProjectRequest, out any) error {
	return c.do(ctx, method, "/projects"+path, in, out)
}

// Workspace reads or changes the texts that belong to no project.
func (c Client) Workspace(ctx context.Context, method string, in ProjectRequest, out any) error {
	return c.do(ctx, method, "/workspace", in, out)
}

// Part makes a piece of an address safe.
func Part(s string) string { return "/" + url.PathEscape(s) }
