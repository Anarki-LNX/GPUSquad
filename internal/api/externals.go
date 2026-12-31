package api

// What runs elsewhere: how busy each external access is and what it has used.
// Together with the sign-in to the own ChatGPT plan.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"kiserver/internal/auth"
	"kiserver/internal/brand"
	"kiserver/internal/chatgpt"
	"kiserver/internal/core"
	"kiserver/internal/providers"
	"kiserver/internal/store"
)

// gauge is the present state of one external access.
type gauge struct {
	Running int      `json:"running"`
	Speed   *float64 `json:"tokensPerSecond"` // of the newest answer while it is written
	Last    float64  `json:"lastPerSecond"`   // speed of the last answer, 0: unknown
	WaitMS  int64    `json:"waitMs"`          // until the first word, last time
	At      int64    `json:"at"`              // last use, 0: not since the start
	Error   string   `json:"error"`           // of the last use
	Left    int64    `json:"left"`            // tokens in the time window of the provider, 0: unknown
	Limit   int64    `json:"limit"`
}

type meter struct {
	mu   sync.Mutex
	list map[string]*gauge
}

func (m *meter) change(who string, do func(*gauge)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.list == nil {
		m.list = map[string]*gauge{}
	}
	g := m.list[who]
	if g == nil {
		g = &gauge{}
		m.list[who] = g
	}
	do(g)
}

// measure watches one streamed answer. The second function ends it and returns
// the speed in pieces per second, which is close to tokens per second.
func (s *Server) measure(who string, out func(kind, text string)) (func(kind, text string), func(providers.Usage, error) float64) {
	start := time.Now()
	var first time.Time
	pieces, speed := 0, 0.0
	s.meter.change(who, func(g *gauge) { g.Running++ })
	return func(kind, text string) {
			if pieces++; pieces == 1 {
				first = time.Now()
				s.meter.change(who, func(g *gauge) { g.WaitMS = first.Sub(start).Milliseconds() })
			} else if passed := time.Since(first).Seconds(); passed > 0.3 {
				speed = float64(pieces-1) / passed
				now := speed
				s.meter.change(who, func(g *gauge) { g.Speed = &now })
			}
			out(kind, text)
		}, func(u providers.Usage, err error) float64 {
			s.meter.change(who, func(g *gauge) {
				if g.Running--; g.Running == 0 {
					g.Speed = nil
				}
				if speed > 0 {
					g.Last = speed
				}
			})
			s.used(who, u, err)
			return speed
		}
}

// watched is an external model at work for an agent. Every step of it is measured
// like an answer in a conversation.
type watched struct {
	remote providers.Remote
	server *Server
	who    string
}

// Next implements providers.Mind.
func (x watched) Next(ctx context.Context, turns []providers.Turn, tools []providers.Tool) (providers.Turn, error) {
	piece, end := x.server.measure(x.who, func(string, string) {})
	x.remote.Piece = func() { piece("", "") }
	x.remote.Used = func(u providers.Usage, err error) { end(u, err) }
	return x.remote.Next(ctx, turns, tools)
}

// used adds up what a request has cost.
func (s *Server) used(who string, u providers.Usage, err error) {
	s.meter.change(who, func(g *gauge) {
		g.At, g.Error = time.Now().Unix(), ""
		if err != nil && !errors.Is(err, context.Canceled) {
			g.Error = publicError(err)
		}
		if u.Limit > 0 {
			g.Left, g.Limit = u.Left, u.Limit
		}
	})
	if _, err := s.Store.DB.Exec("INSERT INTO usage (who,day,requests,input,output) VALUES (?,?,1,?,?) ON CONFLICT (who,day) DO UPDATE SET requests=requests+1, input=input+excluded.input, output=output+excluded.output",
		who, time.Now().Format(time.DateOnly), u.In, u.Out); err != nil {
		log.Printf("usage of %s was not written: %v", who, err)
	}
}

func (s *Server) forget(who string) error {
	s.meter.mu.Lock()
	delete(s.meter.list, who)
	s.meter.mu.Unlock()
	_, err := s.Store.DB.Exec("DELETE FROM usage WHERE who=?", who) // ids are used again
	return err
}

type sum struct {
	Requests int64 `json:"requests"`
	Input    int64 `json:"input"`
	Output   int64 `json:"output"`
}

type external struct {
	ID    string `json:"id"` // as model of a conversation, for ChatGPT without the model
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Model string `json:"model"`
	Host  string `json:"host"`
	gauge
	Today sum `json:"today"`
	Month sum `json:"month"` // the last 30 days
}

// account is the ChatGPT plan of one person. Nobody else may use it.
type account struct {
	ID     int64  `json:"id"`
	Email  string `json:"email"`
	Active bool   `json:"active"` // false: signed out
}

type plans struct {
	mu      sync.Mutex // one renewal at a time: the old tokens become invalid
	pending map[int64]*chatgpt.Attempt
	models  map[int64]cachedModels
}

type cachedModels struct {
	at   time.Time
	list []chatgpt.Model
}

const modelsFor = 10 * time.Minute

func (s *Server) externals() {
	if s.Store == nil || s.Secrets == nil {
		return
	}
	db := s.Store.DB
	if s.ChatGPT == nil {
		s.ChatGPT = chatgpt.New()
	}
	s.handle("GET /externals", user, func(w http.ResponseWriter, _ *http.Request, u auth.User) error {
		list, err := store.List(s.Store, func(scan func(...any) error) (x external, err error) {
			var address string
			err = scan(&x.ID, &x.Kind, &x.Name, &x.Model, &address)
			if parsed, bad := url.Parse(address); bad == nil {
				x.Host = parsed.Host
			}
			return x, err
		}, `SELECT 'source:'||id,kind,name,model,url FROM sources
			UNION ALL SELECT 'chatgpt:'||id,'chatgpt','ChatGPT',email,'https://chatgpt.com' FROM chatgpt WHERE user_id=? ORDER BY 3,1`, u.ID)
		if err != nil {
			return err
		}
		now := time.Now()
		for i := range list {
			x := &list[i]
			s.meter.change(x.ID, func(g *gauge) { x.gauge = *g })
			if err := db.QueryRow(`SELECT COALESCE(SUM(requests) FILTER (WHERE day=?1),0),COALESCE(SUM(input) FILTER (WHERE day=?1),0),COALESCE(SUM(output) FILTER (WHERE day=?1),0),
				COALESCE(SUM(requests),0),COALESCE(SUM(input),0),COALESCE(SUM(output),0) FROM usage WHERE who=?2 AND day>?3`,
				now.Format(time.DateOnly), x.ID, now.AddDate(0, 0, -30).Format(time.DateOnly)).
				Scan(&x.Today.Requests, &x.Today.Input, &x.Today.Output, &x.Month.Requests, &x.Month.Input, &x.Month.Output); err != nil {
				return err
			}
		}
		return reply(w, list)
	})
	s.handle("GET /chatgpt", user, func(w http.ResponseWriter, _ *http.Request, u auth.User) error {
		list, err := s.accounts(u.ID)
		if err != nil {
			return err
		}
		return reply(w, list)
	})
	// Begins a sign-in; id names an account that was signed out.
	s.handle("POST /chatgpt/login", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var body struct{ ID int64 }
		if err := read(w, r, &body); err != nil {
			return err
		}
		var known chatgpt.Tokens
		if body.ID != 0 {
			var err error
			if known, err = s.tokens(body.ID, u.ID); err != nil {
				return err
			}
		}
		if _, err := db.Exec("INSERT INTO host (id) SELECT ? WHERE NOT EXISTS (SELECT 1 FROM host)", chatgpt.NewHost()); err != nil {
			return err
		}
		var host string
		if err := db.QueryRow("SELECT id FROM host").Scan(&host); err != nil {
			return err
		}
		attempt, address := s.ChatGPT.Begin(host, brand.Name, known)
		s.plans.mu.Lock()
		if s.plans.pending == nil {
			s.plans.pending = map[int64]*chatgpt.Attempt{}
		}
		s.plans.pending[u.ID] = attempt
		s.plans.mu.Unlock()
		return reply(w, map[string]string{"url": address})
	})
	s.handle("POST /chatgpt/finish", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var body struct{ Address string }
		if err := read(w, r, &body); err != nil {
			return err
		}
		s.plans.mu.Lock()
		attempt := s.plans.pending[u.ID]
		s.plans.mu.Unlock()
		if attempt == nil {
			return chatgpt.ErrAddress
		}
		t, err := s.ChatGPT.Finish(r.Context(), attempt, body.Address)
		if err != nil {
			return err
		}
		s.plans.mu.Lock()
		defer s.plans.mu.Unlock()
		delete(s.plans.pending, u.ID)
		b, err := json.Marshal(t)
		if err != nil {
			return err
		}
		if _, err := db.Exec("INSERT INTO chatgpt (user_id,client_id,email,secret,active,created_at) VALUES (?,?,?,?,1,?) ON CONFLICT (user_id,client_id) DO UPDATE SET email=excluded.email, secret=excluded.secret, active=1",
			u.ID, t.ClientID, t.Email, s.Secrets.Seal(string(b), planOf(u.ID)), time.Now().Unix()); err != nil {
			return err
		}
		s.record(u, "chatgpt_login", "", "")
		return done(w, nil)
	})
	s.handle("DELETE /chatgpt/{id}", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := number(r, "id")
		if err != nil {
			return err
		}
		s.plans.mu.Lock()
		defer s.plans.mu.Unlock()
		t, err := s.tokens(id, u.ID)
		if err != nil {
			return err
		}
		// Also without an answer from OpenAI the tokens leave this computer.
		revoked := t.Refresh == "" || s.ChatGPT.Revoke(r.Context(), t) == nil
		if _, err := db.Exec("DELETE FROM chatgpt WHERE id=? AND user_id=?", id, u.ID); err != nil {
			return err
		}
		delete(s.plans.models, id)
		if err := s.forget("chatgpt:" + strconv.FormatInt(id, 10)); err != nil {
			return err
		}
		s.record(u, "chatgpt_logout", "", "")
		return reply(w, map[string]bool{"revoked": revoked})
	})
	// Asks for the models again: that needs a valid sign-in and uses nothing up.
	s.handle("POST /chatgpt/{id}/test", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := number(r, "id")
		if err != nil {
			return err
		}
		if _, err := s.tokens(id, u.ID); err != nil { // before anything of a foreign account is touched
			return err
		}
		s.plans.mu.Lock()
		delete(s.plans.models, id)
		s.plans.mu.Unlock()
		if _, err := s.modelsOf(r.Context(), id, u.ID); err != nil {
			return reply(w, map[string]any{"ok": false, "error": publicError(err)})
		}
		return reply(w, map[string]any{"ok": true, "error": ""})
	})
	s.handle("GET /chatgpt/models", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		type choice struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		out := []choice{}
		list, err := s.accounts(u.ID)
		if err != nil {
			return err
		}
		for _, a := range list {
			if !a.Active {
				continue
			}
			models, err := s.modelsOf(r.Context(), a.ID, u.ID)
			if err != nil {
				log.Printf("models of a ChatGPT account: %v", err)
				continue
			}
			for _, m := range models {
				name := m.Name
				if len(list) > 1 {
					name += ", " + a.Email
				}
				out = append(out, choice{"chatgpt:" + strconv.FormatInt(a.ID, 10) + ":" + m.Slug, name})
			}
		}
		return reply(w, out)
	})
}

// planOf binds stored tokens to their owner: under another user they do not open.
func planOf(userID int64) string { return "chatgpt:" + strconv.FormatInt(userID, 10) }

func (s *Server) accounts(userID int64) ([]account, error) {
	return store.List(s.Store, func(scan func(...any) error) (a account, err error) {
		return a, scan(&a.ID, &a.Email, &a.Active)
	}, "SELECT id,email,active FROM chatgpt WHERE user_id=? ORDER BY email,id", userID)
}

func (s *Server) tokens(id, userID int64) (t chatgpt.Tokens, err error) {
	var sealed []byte
	err = s.Store.DB.QueryRow("SELECT secret FROM chatgpt WHERE id=? AND user_id=?", id, userID).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return t, core.ErrNotFound
	}
	if err != nil {
		return t, err
	}
	text, err := s.Secrets.Open(sealed, planOf(userID))
	if err != nil {
		return t, errors.Join(chatgpt.ErrLogin, err)
	}
	return t, json.Unmarshal([]byte(text), &t)
}

// access returns a valid token for the plan of a person and renews it in time.
func (s *Server) access(id, userID int64) (string, error) {
	s.plans.mu.Lock()
	defer s.plans.mu.Unlock()
	t, err := s.tokens(id, userID)
	if err != nil {
		return "", err
	}
	if t.Refresh == "" {
		return "", chatgpt.ErrLogin
	}
	if time.Now().Unix() < t.Expires-300 {
		return t.Access, nil
	}
	// Not with the context of a request: a lost answer would lose the account.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	t, err = s.ChatGPT.Refresh(ctx, t)
	active := true
	if errors.Is(err, chatgpt.ErrLogin) {
		t.Access, t.Refresh, active = "", "", false
	} else if err != nil {
		return "", err
	}
	b, bad := json.Marshal(t)
	if bad != nil {
		return "", bad
	}
	if _, bad := s.Store.DB.Exec("UPDATE chatgpt SET secret=?, active=? WHERE id=?", s.Secrets.Seal(string(b), planOf(userID)), active, id); bad != nil {
		return "", bad
	}
	return t.Access, err
}

func (s *Server) modelsOf(ctx context.Context, id, userID int64) ([]chatgpt.Model, error) {
	s.plans.mu.Lock()
	known, ok := s.plans.models[id]
	s.plans.mu.Unlock()
	if ok && time.Since(known.at) < modelsFor {
		return known.list, nil
	}
	key, err := s.access(id, userID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	list, err := s.ChatGPT.Models(ctx, key)
	if err != nil {
		return nil, err
	}
	s.plans.mu.Lock()
	defer s.plans.mu.Unlock()
	if s.plans.models == nil {
		s.plans.models = map[int64]cachedModels{}
	}
	s.plans.models[id] = cachedModels{time.Now(), list}
	return list, nil
}

// talkToChatGPT answers with the plan of the person who asks. model is id:slug.
func (s *Server) talkToChatGPT(ctx context.Context, userID int64, model string, turns []providers.Turn, tools []providers.Tool, out func(kind, text string)) (providers.Turn, float64, error) {
	account, slug, _ := strings.Cut(model, ":")
	id, _ := strconv.ParseInt(account, 10, 64) // 0 is never an account
	key, err := s.access(id, userID)
	if err != nil {
		return providers.Turn{}, 0, err
	}
	out, end := s.measure("chatgpt:"+account, out)
	turn, use, err := s.ChatGPT.Talk(ctx, key, slug, turns, tools, out)
	return turn, end(use, err), err
}
