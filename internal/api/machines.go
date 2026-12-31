package api

// Other computers in the home network that lend their graphics cards.

import (
	"net/http"

	"kiserver/internal/auth"
)

func (s *Server) machines() {
	if s.Net == nil {
		return
	}
	s.handle("POST /machines", admin, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var in struct{ Name, Address, Code string }
		if err := read(w, r, &in); err != nil {
			return err
		}
		m, err := s.Net.Add(r.Context(), in.Name, in.Address, in.Code)
		if err != nil {
			return err
		}
		s.record(u, "machine_add", m.Name, m.Address)
		return reply(w, m)
	})
	s.handle("DELETE /machines/{id}", admin, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := number(r, "id")
		if err != nil {
			return err
		}
		revoked, err := s.Net.Remove(r.Context(), id)
		if err != nil {
			return err
		}
		s.record(u, "machine_remove", r.PathValue("id"), "")
		return reply(w, map[string]bool{"revoked": revoked})
	})
}
