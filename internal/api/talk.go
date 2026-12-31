package api

// The conversation with the manager of a project. It is kept in the database,
// so that it survives a restart. What agents know is still only in the files:
// a new conversation or another model can go on at any time.

import (
	"cmp"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"kiserver/internal/agent"
	"kiserver/internal/auth"
	"kiserver/internal/core"
	"kiserver/internal/engines"
	"kiserver/internal/providers"
	"kiserver/internal/store"
)

const (
	talkShown = 500    // entries that the page gets
	talkPast  = 16_000 // characters of the conversation that the manager gets
	pastEntry = 3000
)

// bells tell open pages that a conversation has a new entry.
type bells struct {
	mu   sync.Mutex
	list map[string]chan struct{}
}

func (b *bells) wait(key string) <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.list == nil {
		b.list = map[string]chan struct{}{}
	}
	if b.list[key] == nil {
		b.list[key] = make(chan struct{})
	}
	return b.list[key]
}

func (b *bells) ring(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if ch := b.list[key]; ch != nil {
		close(ch)
		delete(b.list, key)
	}
}

type talkEntry struct {
	ID   int64           `json:"id"`
	At   int64           `json:"at"`
	Kind string          `json:"kind"`
	Data json.RawMessage `json:"data"`
}

func talkKey(u auth.User, project string) string {
	return strconv.FormatInt(u.ID, 10) + "/" + project
}

// say keeps an entry. A failing database must not stop the work of an agent.
func (s *Server) say(u auth.User, project, kind string, data map[string]any) {
	b, err := json.Marshal(data)
	if err == nil {
		_, err = s.Store.DB.Exec("INSERT INTO talk (user_id,project,at,kind,data) VALUES (?,?,?,?,?)", u.ID, project, time.Now().Unix(), kind, string(b))
	}
	if err != nil {
		log.Printf("talk entry %s was not written: %v", kind, err)
	}
	s.bells.ring(talkKey(u, project))
}

func (s *Server) entries(u auth.User, project string, after int64) ([]talkEntry, error) {
	return store.List(s.Store, func(scan func(...any) error) (e talkEntry, err error) {
		var data string
		err = scan(&e.ID, &e.At, &e.Kind, &data)
		e.Data = json.RawMessage(data)
		return e, err
	}, "SELECT id,at,kind,data FROM (SELECT * FROM talk WHERE user_id=? AND project=? AND id>? ORDER BY id DESC LIMIT ?) ORDER BY id", u.ID, project, after, talkShown)
}

// past is what the manager is told about the conversation so far. It is short
// on purpose: what counts is in the file.
func past(list []talkEntry) []providers.Turn {
	var turns []providers.Turn
	add := func(role, text string) {
		if r := []rune(text); len(r) > pastEntry {
			text = string(r[:pastEntry]) + "…"
		}
		if n := len(turns); n > 0 && turns[n-1].Role == role {
			turns[n-1].Text += "\n\n" + text
			return
		}
		turns = append(turns, providers.Turn{Role: role, Text: text})
	}
	for _, e := range list {
		var d struct {
			Text, Title, State, To string
			Role                   agent.Role
			Order                  int
		}
		if json.Unmarshal(e.Data, &d) != nil {
			continue
		}
		switch {
		case e.Kind == "cut":
			turns = nil
		case e.Kind == "user" && d.To == string(agent.Worker):
			add("user", "[Direkt an den Arbeiter] "+d.Text)
		case e.Kind == "user":
			add("user", d.Text)
		case e.Kind == "text" && d.Role == agent.Manager:
			add("assistant", d.Text)
		case e.Kind == "result" && d.State == "done":
			add("user", "[Vom Server: Auftrag "+strconv.Itoa(d.Order)+", „"+d.Title+"“, ist abgeschlossen]")
		case e.Kind == "result" && d.State == "unchecked":
			add("user", "[Vom Server: Auftrag "+strconv.Itoa(d.Order)+", „"+d.Title+"“, ist bearbeitet, aber von niemandem geprüft]")
		case e.Kind == "result" && d.State == "rejected":
			add("user", "[Vom Server: Auftrag "+strconv.Itoa(d.Order)+", „"+d.Title+"“, ist bearbeitet, hat aber die Prüfung nicht bestanden]")
		case e.Kind == "result":
			add("user", "[Vom Server: Auftrag "+strconv.Itoa(d.Order)+", „"+d.Title+"“, ist nicht fertig geworden]")
		}
	}
	size := 0
	for i := len(turns) - 1; i >= 0; i-- {
		if size += len(turns[i].Text); size > talkPast {
			turns = turns[i+1:]
			break
		}
	}
	for len(turns) > 0 && turns[0].Role != "user" { // a conversation begins with the person
		turns = turns[1:]
	}
	return turns
}

// local are the models of this computer that are ready to answer.
func (s *Server) local() []agent.Choice {
	var state struct {
		Models []engines.Model
		Loaded []struct{ ModelID string }
	}
	if err := json.Unmarshal(s.Backend.JSON(), &state); err != nil {
		log.Printf("state: %v", err)
	}
	list := []agent.Choice{}
	for _, l := range state.Loaded {
		name := l.ModelID
		for _, m := range state.Models {
			if m.ID == l.ModelID {
				name = m.Name
			}
		}
		list = append(list, agent.Choice{Brain: "model:" + l.ModelID, Name: name})
	}
	return list
}

func (s *Server) choices(u auth.User, project string) []agent.Choice {
	list := s.local()
	if open, err := s.mayLeave(u, project); err != nil || !open {
		return list
	}
	more, err := store.List(s.Store, func(scan func(...any) error) (c agent.Choice, err error) {
		var id int64
		err = scan(&id, &c.Name)
		c.Brain, c.External = "source:"+strconv.FormatInt(id, 10), true
		return c, err
	}, "SELECT id,name FROM sources ORDER BY name")
	if err != nil {
		log.Printf("sources: %v", err)
	}
	return append(list, more...)
}

// roles returns what is chosen, by project and role. Project "" is the choice
// for all projects that have none of their own.
func (s *Server) roles(u auth.User) (map[string]map[agent.Role]string, error) {
	type row struct {
		project, brain string
		role           agent.Role
	}
	rows, err := store.List(s.Store, func(scan func(...any) error) (r row, err error) {
		return r, scan(&r.project, &r.role, &r.brain)
	}, "SELECT project,role,brain FROM project_roles WHERE user_id=?", u.ID)
	out := map[string]map[agent.Role]string{"": {}}
	for _, r := range rows {
		if out[r.project] == nil {
			out[r.project] = map[agent.Role]string{}
		}
		out[r.project][r.role] = r.brain
	}
	return out, err
}

func (s *Server) assign(u auth.User, project string, role agent.Role, brain string) error {
	if brain == "" {
		_, err := s.Store.DB.Exec("DELETE FROM project_roles WHERE user_id=? AND project=? AND role=?", u.ID, project, role)
		return err
	}
	_, err := s.Store.DB.Exec("INSERT INTO project_roles (user_id,project,role,brain) VALUES (?,?,?,?) ON CONFLICT DO UPDATE SET brain=excluded.brain", u.ID, project, role, brain)
	return err
}

// mindFor finds the model of a role: chosen for the project, else for all
// projects, else a loaded one. It never changes to an external one by itself.
func (s *Server) mindFor(u auth.User, project string, role agent.Role) (providers.Mind, agent.Choice, error) {
	chosen, err := s.roles(u)
	if err != nil {
		return nil, agent.Choice{}, err
	}
	brain := cmp.Or(chosen[project][role], chosen[""][role])
	if brain == "" && role == agent.Reviewer || brain == agent.Nobody {
		return nil, agent.Choice{}, nil
	}
	local := s.local()
	if brain == "" {
		if len(local) == 0 {
			return nil, agent.Choice{}, core.ErrNotLoaded
		}
		brain = local[0].Brain
	}
	kind, id, _ := strings.Cut(brain, ":")
	if kind == "source" {
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return nil, agent.Choice{}, core.ErrBadRequest
		}
		choice := agent.Choice{Brain: brain, External: true}
		if err := s.Store.DB.QueryRow("SELECT name FROM sources WHERE id=?", n).Scan(&choice.Name); err != nil {
			return nil, choice, core.ErrNotFound
		}
		if open, err := s.mayLeave(u, project); err != nil {
			return nil, choice, err
		} else if !open { // the agent is given the whole file of the project
			return nil, choice, core.ErrLocalOnly
		}
		mind, _, err := s.mind(n, "")
		return mind, choice, err
	}
	i := slices.IndexFunc(local, func(c agent.Choice) bool { return c.Brain == brain })
	if i < 0 {
		return nil, agent.Choice{Brain: brain, Name: id}, core.ErrNotLoaded
	}
	mind, _, err := s.mind(0, id)
	return mind, local[i], err
}

func (s *Server) talk(runs *agent.Runs) {
	if s.Store == nil {
		return
	}
	db := s.Store.DB
	// Work that was cut off by a restart must not look as if it still went on.
	if _, err := db.Exec(`INSERT INTO talk (user_id,project,at,kind,data)
		SELECT user_id,project,?,'end','{"error":"interrupted"}' FROM talk t WHERE kind NOT IN ('end','cut') AND id=(SELECT MAX(id) FROM talk WHERE user_id=t.user_id AND project=t.project)`, time.Now().Unix()); err != nil {
		log.Printf("talk: %v", err)
	}

	// exists refuses names that are no project of the person.
	exists := func(ctx context.Context, u auth.User, project string) error {
		list, err := s.projectsOf(ctx, u)
		if err != nil {
			return err
		}
		for _, p := range list {
			if p.ID == project {
				return nil
			}
		}
		return core.ErrNotFound
	}
	start := func(ctx context.Context, u auth.User, project string, j agent.Job) (*agent.Run, error) {
		c, err := s.Terminals(u)
		if err != nil {
			return nil, err
		}
		if err := exists(ctx, u, project); err != nil {
			return nil, err
		}
		if runs.Active(u.Name, project) != nil {
			return nil, core.ErrWorking
		}
		first := j.To
		if first == "" {
			first = agent.Manager
		}
		_, choice, err := s.mindFor(u, project, first) // say it at once, not after the first step
		if err != nil {
			return nil, err
		}
		if choice.Brain == "" {
			return nil, core.ErrNotLoaded
		}
		list, err := s.entries(u, project, 0)
		if err != nil {
			return nil, err
		}
		if !j.Probe {
			j.Past = past(list)
		}
		j.User, j.Project, j.Client = u.Name, project, c
		j.Allowed = func() bool { return s.Auth == nil || s.Auth.MayUseTerminal(u.ID) }
		j.Mind = func(r agent.Role) (providers.Mind, agent.Choice, error) { return s.mindFor(u, project, r) }
		j.Choices = func() []agent.Choice { return s.choices(u, project) }
		j.Assign = func(r agent.Role, brain string) error { return s.assign(u, project, r, brain) }
		j.NextOrder = func() int {
			var n int
			if err := db.QueryRow("SELECT COUNT(*) FROM talk WHERE user_id=? AND project=? AND kind='order'", u.ID, project).Scan(&n); err != nil {
				log.Printf("talk: %v", err)
			}
			return n + 1
		}
		// The entry of the person comes first, whatever the agent is quick to say.
		ready := make(chan struct{})
		j.Log = func(kind string, data map[string]any) { <-ready; s.say(u, project, kind, data) }
		run, err := runs.Start(j)
		if err != nil {
			return nil, err
		}
		if j.Probe {
			s.say(u, project, "ask_probe", map[string]any{})
		} else {
			s.say(u, project, "user", map[string]any{"text": j.Task, "to": first})
		}
		close(ready)
		s.record(u, "agent_start", project, choice.Name)
		return run, nil
	}
	active := func(r *http.Request, u auth.User) (*agent.Run, error) {
		if run := runs.Active(u.Name, r.PathValue("id")); run != nil {
			return run, nil
		}
		return nil, core.ErrNotFound
	}

	s.handle("GET /projects/{id}/talk", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		project := r.PathValue("id")
		if err := exists(r.Context(), u, project); err != nil {
			return err
		}
		after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64) // missing means all
		send := eventWriter(w)
		for {
			bell := s.bells.wait(talkKey(u, project))
			list, err := s.entries(u, project, after)
			if err != nil {
				log.Printf("talk: %v", err)
				return nil
			}
			for _, e := range list {
				send("entry", e)
				after = e.ID
			}
			run := runs.Active(u.Name, project)
			send("state", map[string]any{"runId": run.ID()})
			select {
			case <-r.Context().Done():
				return nil
			case <-bell:
			case <-time.After(10 * time.Second):
			}
			if now, err := s.who(r); err != nil || !now.Terminal {
				return nil
			}
		}
	})
	s.handle("POST /projects/{id}/talk", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var in struct {
			Text string     `json:"text"`
			To   agent.Role `json:"to"`
		}
		if err := read(w, r, &in); err != nil {
			return err
		}
		in.Text = strings.TrimSpace(in.Text)
		if in.Text == "" || len(in.Text) > maxText || in.To != "" && in.To != agent.Manager && in.To != agent.Worker {
			return core.ErrBadRequest
		}
		run, err := start(r.Context(), u, r.PathValue("id"), agent.Job{Task: in.Text, To: in.To})
		if err != nil {
			return err
		}
		return reply(w, map[string]string{"runId": run.ID()})
	})
	s.handle("POST /projects/{id}/probe", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		run, err := start(r.Context(), u, r.PathValue("id"), agent.Job{Probe: true})
		if err != nil {
			return err
		}
		return reply(w, map[string]string{"runId": run.ID()})
	})
	s.handle("POST /projects/{id}/answer", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var in struct {
			Ask   string `json:"ask"`
			Allow bool   `json:"allow"`
		}
		if err := read(w, r, &in); err != nil {
			return err
		}
		run, err := active(r, u)
		if err != nil {
			return err
		}
		return done(w, run.Answer(in.Ask, in.Allow))
	})
	s.handle("POST /projects/{id}/stop", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		run, err := active(r, u)
		if err != nil {
			return err
		}
		run.Stop()
		s.record(u, "agent_stop", r.PathValue("id"), "")
		return done(w, nil)
	})
	// A new conversation begins after a mark; the old one stays readable.
	s.handle("POST /projects/{id}/fresh", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		project := r.PathValue("id")
		if err := exists(r.Context(), u, project); err != nil {
			return err
		}
		if runs.Active(u.Name, project) != nil {
			return core.ErrWorking
		}
		s.say(u, project, "cut", map[string]any{})
		return done(w, nil)
	})
	s.handle("GET /roles", terminal, func(w http.ResponseWriter, _ *http.Request, u auth.User) error {
		list, err := s.roles(u)
		if err != nil {
			return err
		}
		return reply(w, list)
	})
	s.handle("PUT /roles", terminal, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var in struct {
			Project string     `json:"project"` // empty: for all projects
			Role    agent.Role `json:"role"`
			Brain   string     `json:"brain"` // empty: as for all projects
		}
		if err := read(w, r, &in); err != nil {
			return err
		}
		kind, id, _ := strings.Cut(in.Brain, ":")
		fits := in.Brain == "" || in.Brain == agent.Nobody && in.Role == agent.Reviewer || (kind == "model" || kind == "source") && id != ""
		if !slices.Contains(agent.Roles, in.Role) || !fits || len(in.Brain) > 300 {
			return core.ErrBadRequest
		}
		if in.Project != "" {
			if err := exists(r.Context(), u, in.Project); err != nil {
				return err
			}
			if open, err := s.mayLeave(u, in.Project); err != nil {
				return err
			} else if kind == "source" && !open {
				return core.ErrLocalOnly
			}
		}
		if err := s.assign(u, in.Project, in.Role, in.Brain); err != nil {
			return err
		}
		s.record(u, "project_role", cmp.Or(in.Project, "*"), string(in.Role)+" "+in.Brain)
		return done(w, nil)
	})
}
