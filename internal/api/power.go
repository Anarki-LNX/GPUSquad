package api

import (
	"net/http"

	"kiserver/internal/auth"
	"kiserver/internal/core"
)

// power restarts or switches off the computer. Only admins may, and only where
// the installation has given the server this right.
func (s *Server) power() {
	if s.Power == nil {
		return
	}
	s.handle("POST /power/{what}", admin, func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		what := r.PathValue("what")
		switch what { // logged before, afterwards there is no time left
		case "reboot":
			s.record(u, "power_reboot", "", "")
		case "poweroff":
			s.record(u, "power_poweroff", "", "")
		default:
			return core.ErrBadRequest
		}
		if err := s.Power(r.Context(), what); err != nil {
			return err
		}
		return done(w, nil)
	})
}
