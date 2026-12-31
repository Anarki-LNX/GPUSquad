package api

// Projects. The work happens in the service of the person.

import (
	"context"
	"encoding/json"
	"mime"
	"net/http"
	"net/url"
	"path"

	"kiserver/internal/agent"
	"kiserver/internal/auth"
	"kiserver/internal/core"
	"kiserver/internal/projects"
	"kiserver/internal/terminals"
)

// mayLeave says whether external models may read a project. Unless the person
// has allowed it, a project stays on this computer.
func (s *Server) mayLeave(u auth.User, project string) (bool, error) {
	if s.Store == nil {
		return false, nil
	}
	var n int
	err := s.Store.DB.QueryRow("SELECT COUNT(*) FROM open_projects WHERE user_id=? AND project=?", u.ID, project).Scan(&n)
	return n > 0, err
}

func (s *Server) projectsOf(ctx context.Context, u auth.User) ([]projects.Project, error) {
	c, err := s.Terminals(u)
	if err != nil {
		return nil, err
	}
	var list []projects.Project
	err = c.Project(ctx, "GET", "", terminals.ProjectRequest{}, &list)
	return list, err
}

func (s *Server) projects() {
	if s.Terminals == nil {
		return
	}
	// forward asks the service and returns its answer unchanged.
	forward := func(w http.ResponseWriter, r *http.Request, u auth.User, method, path string, in terminals.ProjectRequest) error {
		c, err := s.Terminals(u)
		if err != nil {
			return err
		}
		in.Who = u.Name
		var out json.RawMessage
		if err := c.Project(r.Context(), method, path, in, &out); err != nil {
			return err
		}
		return reply(w, out)
	}
	s.preview()
	runs := agent.NewRuns()
	get := func(pattern, rest string) {
		s.handle("GET /projects"+pattern, terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			address := terminals.Part(r.PathValue("id")) + rest
			if rev := r.PathValue("commit"); rev != "" {
				address += terminals.Part(rev)
			}
			q := url.Values{}
			if p := r.URL.Query().Get("path"); p != "" {
				q.Set("path", p)
			}
			if runs.Active(u.Name, r.PathValue("id")) != nil {
				q.Set("busy", "1") // what the agent has changed so far is its own
			}
			return forward(w, r, u, "GET", address+"?"+q.Encode(), terminals.ProjectRequest{})
		})
	}
	// entry adds what only the server knows.
	type entry struct {
		projects.Project
		External bool   `json:"external"` // external models may read it
		RunID    string `json:"runId"`    // the work that is going on right now
		Waiting  bool   `json:"waiting"`  // it needs an answer of the person
	}
	s.handle("GET /projects", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		list, err := s.projectsOf(r.Context(), u)
		if err != nil {
			return err
		}
		out := []entry{}
		for _, p := range list {
			open, err := s.mayLeave(u, p.ID)
			if err != nil {
				return err
			}
			run := runs.Active(u.Name, p.ID)
			out = append(out, entry{p, open, run.ID(), run.Waiting()})
		}
		return reply(w, out)
	})
	get("/{id}/files", "/files")
	get("/{id}/text", "/text")
	get("/{id}/timeline", "/timeline")
	get("/{id}/diff/{commit}", "/diff")
	s.handle("GET /projects/{id}/download", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		c, err := s.Terminals(u)
		if err != nil {
			return err
		}
		name := r.URL.Query().Get("path")
		var data []byte
		if err := c.Project(r.Context(), "GET", terminals.Part(r.PathValue("id"))+"/raw?path="+url.QueryEscape(name), terminals.ProjectRequest{}, &data); err != nil {
			return err
		}
		// Never shown in the page: a file of an agent could be a web page.
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(name)}))
		_, err = w.Write(data)
		return ignore(err)
	})
	s.handle("PUT /projects/{id}/text", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var in struct{ Path, Text, Before string }
		if err := read(w, r, &in); err != nil {
			return err
		}
		return forward(w, r, u, "POST", terminals.Part(r.PathValue("id"))+"/text", terminals.ProjectRequest{Path: in.Path, Text: in.Text, Before: in.Before})
	})
	s.handle("PATCH /projects/{id}", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var in struct {
			Status   string `json:"status"`
			External *bool  `json:"external"`
		}
		if err := read(w, r, &in); err != nil {
			return err
		}
		id := r.PathValue("id")
		if in.Status != "" {
			c, err := s.Terminals(u)
			if err != nil {
				return err
			}
			if err := c.Project(r.Context(), "POST", terminals.Part(id)+"/status", terminals.ProjectRequest{Status: in.Status, Who: u.Name}, nil); err != nil {
				return err
			}
		}
		if in.External != nil {
			if s.Store == nil {
				return core.ErrBadRequest
			}
			query := "DELETE FROM open_projects WHERE user_id=? AND project=?"
			if *in.External {
				query = "INSERT OR IGNORE INTO open_projects (user_id,project) VALUES (?,?)"
			}
			if _, err := s.Store.DB.Exec(query, u.ID, id); err != nil {
				return err
			}
			if *in.External {
				s.record(u, "project_open", id, "")
			} else {
				s.record(u, "project_close", id, "")
			}
		}
		return done(w, nil)
	})
	s.handle("GET /workspace", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		c, err := s.Terminals(u)
		if err != nil {
			return err
		}
		var list []projects.Text
		if err := c.Workspace(r.Context(), "GET", terminals.ProjectRequest{}, &list); err != nil {
			return err
		}
		return reply(w, list)
	})
	s.handle("PUT /workspace", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var in struct{ Path, Text, Before string }
		if err := read(w, r, &in); err != nil {
			return err
		}
		c, err := s.Terminals(u)
		if err != nil {
			return err
		}
		return done(w, c.Workspace(r.Context(), "POST", terminals.ProjectRequest{Path: in.Path, Text: in.Text, Before: in.Before, Who: u.Name}, nil))
	})
	s.handle("POST /projects", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var in struct{ Name, Goal string }
		if err := read(w, r, &in); err != nil {
			return err
		}
		if err := forward(w, r, u, "POST", "", terminals.ProjectRequest{Name: in.Name, Goal: in.Goal}); err != nil {
			return err
		}
		s.record(u, "project_create", in.Name, "")
		return nil
	})
	s.handle("POST /projects/{id}/undo/{commit}", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		if err := forward(w, r, u, "POST", terminals.Part(r.PathValue("id"))+"/undo"+terminals.Part(r.PathValue("commit")), terminals.ProjectRequest{}); err != nil {
			return err
		}
		s.record(u, "project_undo", r.PathValue("id"), r.PathValue("commit"))
		return nil
	})
	s.talk(runs)
}
