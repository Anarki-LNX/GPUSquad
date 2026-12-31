package agent

import (
	"errors"
	"log"
	"strings"

	"kiserver/internal/core"
	"kiserver/internal/crash"
	"kiserver/internal/providers"
)

var (
	errSteps  = errors.New("too_many_steps")
	errOpen   = errors.New("not_closed") // said to be finished, but the server sees that it is not
	errNobody = errors.New("nobody")     // no model has this role
)

// key turns an error into the text key for the UI.
func key(err error) string {
	for _, e := range []error{errSteps, errOpen, errNobody, core.ErrLocalOnly, providers.ErrWrongKey, core.ErrNotLoaded, core.ErrTooLong, core.ErrCards, core.ErrUnreachable, core.ErrNoSandbox, core.ErrNotFound, core.ErrBadRequest, core.ErrEngine, crash.Err} {
		if errors.Is(err, e) {
			if e == core.ErrEngine || e == core.ErrUnreachable {
				log.Printf("agent: %v", err)
			}
			return e.Error()
		}
	}
	log.Printf("agent: %v", err)
	return "internal"
}

// first shortens a task to one line for the history.
func first(task string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(task), "\n")
	if r := []rune(line); len(r) > 100 {
		return string(r[:99]) + "…"
	}
	return line
}
