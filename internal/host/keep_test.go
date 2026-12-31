package host

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"kiserver/internal/core"
	"kiserver/internal/engines"
	"kiserver/internal/motor"
	"kiserver/internal/store"
)

// After an update the server finds its models again and unloads only those that
// it does not know.
func TestLoadedModelsAreFoundAgain(t *testing.T) {
	run := t.TempDir()
	os.WriteFile(filepath.Join(run, "motor.key"), []byte("k"), 0o600)
	l, err := net.Listen("unix", filepath.Join(run, "motor.sock"))
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	status := map[string]string{"known": "loaded", "gone": "unloaded", "stranger": "loaded", "halfway": "loading"}
	var unloaded []string
	go http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/models":
			list := []any{}
			for id, s := range status {
				list = append(list, map[string]any{"id": id, "status": map[string]any{"value": s}})
			}
			json.NewEncoder(w).Encode(map[string]any{"data": list})
		case "/models/unload":
			var in struct{ Model string }
			json.NewDecoder(r.Body).Decode(&in)
			unloaded = append(unloaded, in.Model)
			status[in.Model] = "unloaded"
			io.WriteString(w, "{}")
		}
	}))
	s, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.DB.Close()
	fresh := func() *Host {
		h, err := New(s, Remote, run, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"known", "gone", "halfway"} {
			h.files[id] = file{model: engines.Model{ID: id}}
		}
		return h
	}
	h := fresh()
	for _, id := range []string{"known", "gone", "halfway"} {
		h.presets[id] = motor.Preset{ID: id, Context: 16384}
		h.loaded = append(h.loaded, core.Loaded{Placement: engines.Placement{ModelID: id, RAMMiB: 11981, Shares: []engines.Share{{CardID: "a", MiB: 5}}}})
	}
	h.remember()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	h = fresh()
	if _, err := h.reconnect(ctx); err != nil {
		t.Fatal(err)
	}
	if len(h.loaded) != 1 || h.loaded[0].ModelID != "known" || h.loaded[0].RAMMiB != 11981 || h.loaded[0].Shares[0].MiB != 5 || h.Room("known") != 16384 {
		t.Errorf("%+v", h.loaded)
	}
	slices.Sort(unloaded)
	if !slices.Equal(unloaded, []string{"halfway", "stranger"}) {
		t.Errorf("unloaded: %v", unloaded)
	}
	h = fresh()
	delete(h.files, "known") // the file was deleted meanwhile
	if _, err := h.reconnect(ctx); err != nil || len(h.loaded) != 0 {
		t.Errorf("%+v %v", h.loaded, err)
	}
}
