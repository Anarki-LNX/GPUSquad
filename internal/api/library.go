package api

// Searching, downloading, deleting and measuring models.

import (
	"net/http"
	"strconv"

	"kiserver/internal/auth"
	"kiserver/internal/core"
	"kiserver/internal/store"
)

func (s *Server) library() {
	lib, ok := s.Backend.(core.Library)
	if !ok {
		return // a simulated machine has no files
	}
	s.handle("GET /search", user, func(w http.ResponseWriter, r *http.Request, _ auth.User) error {
		hits, err := lib.Search(r.Context(), r.URL.Query().Get("q"))
		if err != nil {
			return err
		}
		return reply(w, hits)
	})
	s.handle("GET /search/files", user, func(w http.ResponseWriter, r *http.Request, _ auth.User) error {
		files, err := lib.Files(r.Context(), r.URL.Query().Get("repo"))
		if err != nil {
			return err
		}
		return reply(w, files)
	})
	s.handle("POST /downloads", admin, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var body struct{ Repo, File string }
		if err := read(w, r, &body); err != nil {
			return err
		}
		id, err := lib.Download(body.Repo, body.File, whoIs(u))
		if err != nil {
			return err
		}
		s.record(u, "model_download", body.File, body.Repo)
		return reply(w, map[string]int{"jobId": id})
	})
	s.handle("DELETE /models/{id}", admin, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		if err := lib.Delete(r.PathValue("id")); err != nil {
			return err
		}
		s.record(u, "model_delete", r.PathValue("id"), "")
		return done(w, nil)
	})
	s.handle("POST /models/{id}/benchmark", user, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := lib.Benchmark(r.PathValue("id"), whoIs(u))
		if err != nil {
			return err
		}
		return reply(w, map[string]int{"jobId": id})
	})
	if b, ok := s.Backend.(interface{ SetAhead(string, int) error }); ok {
		s.handle("PUT /models/{id}/ahead", admin, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			var in struct{ Tokens int }
			if err := read(w, r, &in); err != nil {
				return err
			}
			if err := b.SetAhead(r.PathValue("id"), in.Tokens); err != nil {
				return err
			}
			s.record(u, "model_ahead", r.PathValue("id"), strconv.Itoa(in.Tokens))
			return done(w, nil)
		})
	}
	if b, ok := s.Backend.(interface{ SetHere(string, bool) error }); ok {
		s.handle("PUT /models/{id}/cards", admin, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			var in struct{ Here bool }
			if err := read(w, r, &in); err != nil {
				return err
			}
			if err := b.SetHere(r.PathValue("id"), in.Here); err != nil {
				return err
			}
			s.record(u, "model_cards", r.PathValue("id"), strconv.FormatBool(in.Here))
			return done(w, nil)
		})
	}
	s.handle("GET /benchmarks", user, func(w http.ResponseWriter, _ *http.Request, _ auth.User) error {
		type result struct {
			ModelID string  `json:"modelId"`
			At      int64   `json:"at"`
			Read    float64 `json:"readPerSecond"`
			Write   float64 `json:"writePerSecond"`
			Cards   int     `json:"cards"`
		}
		list, err := store.List(s.Store, func(scan func(...any) error) (b result, err error) {
			return b, scan(&b.ModelID, &b.At, &b.Read, &b.Write, &b.Cards)
		}, "SELECT model,at,read_tps,write_tps,cards FROM benchmarks ORDER BY id DESC LIMIT 200")
		if err != nil {
			return err
		}
		return reply(w, list)
	})
}
