package api

import (
	"context"
	"net/http"
	"strconv"

	"kiserver/internal/auth"
)

// fans sets the least speed of the fans of a card, here or on another computer.
func (s *Server) fans() {
	b, ok := s.Backend.(interface {
		SetFan(ctx context.Context, card string, percent int) error
	})
	if !ok {
		return
	}
	s.handle("PUT /fans", admin, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var in struct {
			Card    string
			Percent int
		}
		if err := read(w, r, &in); err != nil {
			return err
		}
		if err := b.SetFan(r.Context(), in.Card, in.Percent); err != nil {
			return err
		}
		s.record(u, "fan_set", in.Card, strconv.Itoa(in.Percent))
		return done(w, nil)
	})
}
