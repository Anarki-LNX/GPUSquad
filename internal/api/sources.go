package api

// External providers and the keys for other programs, together with the
// interface that those programs use (/v1, in the usual OpenAI form).

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"kiserver/internal/auth"
	"kiserver/internal/core"
	"kiserver/internal/providers"
	"kiserver/internal/store"
)

type source struct {
	ID    int64  `json:"id"`
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	Model string `json:"model"`
	Hint  string `json:"keyHint"`
	Key   string `json:"key,omitempty"` // only in requests
}

// standard are the addresses of the known providers; nobody has to type them.
var standard = map[string]string{"openai": "https://api.openai.com/v1", "anthropic": "https://api.anthropic.com/v1"}

func hint(key string) string {
	if len(key) < 12 {
		return ""
	}
	return key[len(key)-4:]
}

func (s *Server) sources() {
	if s.Store == nil || s.Secrets == nil {
		return
	}
	db := s.Store.DB
	s.handle("GET /sources", user, func(w http.ResponseWriter, _ *http.Request, _ auth.User) error {
		list, err := store.List(s.Store, func(scan func(...any) error) (x source, err error) {
			return x, scan(&x.ID, &x.Kind, &x.Name, &x.URL, &x.Model, &x.Hint)
		}, "SELECT id,kind,name,url,model,hint FROM sources ORDER BY name")
		if err != nil {
			return err
		}
		return reply(w, list)
	})
	s.handle("POST /sources", admin, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var x source
		if err := read(w, r, &x); err != nil {
			return err
		}
		if fixed := standard[x.Kind]; fixed != "" {
			x.URL = fixed
		} else if x.Kind != "compatible" {
			return core.ErrBadRequest
		}
		x.Name, x.Model, x.Key = shorten(x.Name, 60), strings.TrimSpace(x.Model), strings.TrimSpace(x.Key)
		if err := providers.CheckURL(x.URL); err != nil || x.Name == "" || x.Model == "" || strings.ContainsAny(x.Key, "\r\n") {
			return core.ErrBadRequest
		}
		x.Hint = hint(x.Key)
		// Bound to the address: with changed data the key cannot be sent elsewhere.
		res, err := db.Exec("INSERT INTO sources (kind,name,url,model,secret,hint) VALUES (?,?,?,?,?,?)", x.Kind, x.Name, x.URL, x.Model, s.Secrets.Seal(x.Key, x.URL), x.Hint)
		if err != nil {
			return err
		}
		if x.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		x.Key = ""
		s.record(u, "source_create", x.Name, x.URL)
		return reply(w, x)
	})
	// What the key may use, before anything is stored.
	s.handle("POST /sources/models", admin, func(w http.ResponseWriter, r *http.Request, _ auth.User) error {
		var x source
		if err := read(w, r, &x); err != nil {
			return err
		}
		if fixed := standard[x.Kind]; fixed != "" {
			x.URL = fixed
		} else if x.Kind != "compatible" {
			return core.ErrBadRequest
		}
		x.Key = strings.TrimSpace(x.Key)
		if err := providers.CheckURL(x.URL); err != nil || strings.ContainsAny(x.Key, "\r\n") {
			return core.ErrBadRequest
		}
		list, err := providers.Remote{Kind: x.Kind, URL: x.URL, Key: x.Key}.Models(r.Context())
		if err != nil {
			log.Printf("models of a provider: %v", err)
			return err
		}
		return reply(w, list)
	})
	s.handle("DELETE /sources/{id}", admin, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := number(r, "id")
		if err != nil {
			return err
		}
		if _, err := db.Exec("DELETE FROM sources WHERE id=?", id); err != nil {
			return err
		}
		if err := s.forget("source:" + strconv.FormatInt(id, 10)); err != nil {
			return err
		}
		s.record(u, "source_delete", r.PathValue("id"), "")
		return done(w, nil)
	})
	s.handle("POST /sources/{id}/test", admin, func(w http.ResponseWriter, r *http.Request, _ auth.User) error {
		id, err := number(r, "id")
		if err != nil {
			return err
		}
		x, err := s.remote(id)
		if err != nil {
			return err
		}
		x.Used = func(u providers.Usage, err error) { s.used("source:"+strconv.FormatInt(id, 10), u, err) }
		if err := x.Test(r.Context()); err != nil {
			return reply(w, map[string]any{"ok": false, "error": publicError(err)})
		}
		return reply(w, map[string]any{"ok": true, "error": ""})
	})
}

func (s *Server) remote(id int64) (providers.Remote, error) {
	var x providers.Remote
	var sealed []byte
	if s.Store == nil || s.Secrets == nil {
		return x, core.ErrNotFound
	}
	err := s.Store.DB.QueryRow("SELECT kind,url,model,secret FROM sources WHERE id=?", id).Scan(&x.Kind, &x.URL, &x.Model, &sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return x, core.ErrNotFound
	}
	if err != nil {
		return x, err
	}
	x.Key, err = s.Secrets.Open(sealed, x.URL)
	if err != nil {
		return x, errors.Join(providers.ErrWrongKey, err)
	}
	return x, nil
}

// mind chooses who thinks for an agent: an external source or a local model.
func (s *Server) mind(sourceID int64, modelID string) (providers.Mind, string, error) {
	if sourceID != 0 {
		x, err := s.remote(sourceID)
		return watched{x, s, "source:" + strconv.FormatInt(sourceID, 10)}, x.Model, err
	}
	engine, ok := s.Backend.(core.Completer)
	if !ok {
		return nil, "", core.ErrNotLoaded
	}
	return providers.Local{Model: modelID, Engine: engine}, modelID, nil
}

// programs registers keys and the interface for other programs.
func (s *Server) programs() {
	engine, ok := s.Backend.(core.Completer)
	if !ok || s.Store == nil {
		return
	}
	db := s.Store.DB
	type key struct {
		ID        int64  `json:"id"`
		Name      string `json:"name"`
		Hint      string `json:"keyHint"`
		CreatedAt int64  `json:"createdAt"`
		UsedAt    *int64 `json:"usedAt"`
		Key       string `json:"key,omitempty"` // exactly once, when it is created
	}
	s.handle("GET /keys", user, func(w http.ResponseWriter, _ *http.Request, u auth.User) error {
		list, err := store.List(s.Store, func(scan func(...any) error) (k key, err error) {
			return k, scan(&k.ID, &k.Name, &k.Hint, &k.CreatedAt, &k.UsedAt)
		}, "SELECT id,name,hint,created_at,used_at FROM keys WHERE user_id=? ORDER BY name", u.ID)
		if err != nil {
			return err
		}
		return reply(w, list)
	})
	s.handle("POST /keys", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var k key
		if err := read(w, r, &k); err != nil {
			return err
		}
		k.Name = shorten(k.Name, 60)
		if k.Name == "" {
			return core.ErrBadRequest
		}
		k.Key = "ki-" + rand.Text() + rand.Text()
		k.Hint, k.CreatedAt = hint(k.Key), time.Now().Unix()
		sum := sha256.Sum256([]byte(k.Key))
		res, err := db.Exec("INSERT INTO keys (name,hash,hint,user_id,created_at) VALUES (?,?,?,?,?)", k.Name, sum[:], k.Hint, u.ID, k.CreatedAt)
		if err != nil {
			return err
		}
		if k.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		s.record(u, "key_create", k.Name, "")
		return reply(w, k)
	})
	s.handle("DELETE /keys/{id}", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := number(r, "id")
		if err != nil {
			return err
		}
		if _, err := db.Exec("DELETE FROM keys WHERE id=? AND user_id=?", id, u.ID); err != nil {
			return err
		}
		s.record(u, "key_delete", r.PathValue("id"), "")
		return done(w, nil)
	})

	// The usual interface has its own form of errors, so it does not use handle.
	allowed := func(w http.ResponseWriter, r *http.Request) bool {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		sum := sha256.Sum256([]byte(token))
		var id int64
		if ok && db.QueryRow("SELECT id FROM keys WHERE hash=?", sum[:]).Scan(&id) == nil {
			_, err := db.Exec("UPDATE keys SET used_at=? WHERE id=? AND (used_at IS NULL OR used_at<?)", time.Now().Unix(), id, time.Now().Unix()-60)
			return err == nil
		}
		openAIError(w, http.StatusUnauthorized, "invalid key")
		return false
	}
	s.mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(w, r) {
			return
		}
		var state core.State
		if err := json.Unmarshal(s.Backend.JSON(), &state); err != nil {
			openAIError(w, 500, "internal")
			return
		}
		list := []map[string]any{}
		for _, l := range state.Loaded {
			list = append(list, map[string]any{"id": l.ModelID, "object": "model", "owned_by": "local"})
		}
		reply(w, map[string]any{"object": "list", "data": list})
	})
	s.mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(w, r) {
			return
		}
		var body map[string]any
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20)).Decode(&body) != nil {
			openAIError(w, 400, "invalid JSON")
			return
		}
		model, _ := body["model"].(string)
		res, err := engine.Complete(r.Context(), model, body)
		if errors.Is(err, core.ErrNotLoaded) {
			openAIError(w, 404, "model is not loaded")
			return
		}
		if err != nil {
			openAIError(w, 502, publicError(err))
			return
		}
		defer res.Body.Close()
		w.Header().Set("Content-Type", res.Header.Get("Content-Type"))
		out := http.NewResponseController(w)
		buf := make([]byte, 32<<10)
		for {
			n, err := res.Body.Read(buf)
			if n > 0 {
				if _, err := w.Write(buf[:n]); err != nil {
					return
				}
				out.Flush()
			}
			if err != nil {
				if err != io.EOF {
					panic(http.ErrAbortHandler) // show the client that the answer is incomplete
				}
				return
			}
		}
	})
}

func openAIError(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"message": message, "type": "invalid_request_error"}})
}
