package motor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"testing"

	"kiserver/internal/core"
)

// A card can fail while the engine still says that the model is loaded.
func TestCheckFindsFailedCards(t *testing.T) {
	dir, answer := t.TempDir(), ""
	l, err := net.Listen("unix", filepath.Join(dir, socketName))
	if err != nil {
		t.Fatal(err)
	}
	s := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, answer) })}
	go s.Serve(l) // ends with Close
	defer s.Close()
	m := client(dir, "")
	for _, c := range []struct {
		answer string
		ok     bool
	}{
		{"data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"}}]}\n\ndata: [DONE]\n\n", true},
		{"data: {\"error\":{\"code\":500,\"message\":\"Compute error.\"}}\n\n", false},
		{"", false}, // the process is gone
	} {
		answer = c.answer
		if err := m.Check(context.Background(), "x"); (err == nil) != c.ok || err != nil && !errors.Is(err, core.ErrCards) {
			t.Errorf("%q: %v", c.answer, err)
		}
	}
}
