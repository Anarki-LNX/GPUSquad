package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kiserver/internal/store"
)

func TestTheWholeVersionComesBack(t *testing.T) {
	units, dir, rules := t.TempDir(), filepath.Join(t.TempDir(), "stand"), filepath.Join(t.TempDir(), "49.rules")
	put := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	text := func(path string) string { b, _ := os.ReadFile(path); return string(b) }
	put(units+"/kiserver.service", "alt")
	put(units+"/kiserver-suche.service", "eigen")
	put(units+"/kiserver-tor.socket", "alt")
	put(units+"/fremd.service", "fremd")
	if old, err := unitsBack(units, rules, dir, []string{"kiserver.service"}); err != nil || old != (parts{}) || text(units+"/kiserver.service") != "alt" {
		t.Fatal("without a kept set nothing changes", err)
	}
	if err := keepUnits(units, rules, dir, parts{Cards: true}); err != nil {
		t.Fatal(err)
	}
	put(units+"/kiserver.service", "neu")
	put(units+"/kiserver-neu.service", "neu")
	put(units+"/kiserver-neu.socket", "neu")
	put(units+"/kiserver-tor.socket", "neu")
	put(units+"/fremd.service", "anders")
	put(rules, "neu")
	old, err := unitsBack(units, rules, dir, []string{"kiserver.service", "kiserver-neu.service", "kiserver-neu.socket", "kiserver-tor.socket"})
	if err != nil || old != (parts{Cards: true}) {
		t.Fatal(old, err)
	}
	if text(units+"/kiserver.service") != "alt" || text(units+"/kiserver-suche.service") != "eigen" || text(units+"/kiserver-tor.socket") != "alt" || text(units+"/fremd.service") != "anders" {
		t.Error("wrong texts")
	}
	if exists(units+"/kiserver-neu.service") || exists(units+"/kiserver-neu.socket") || exists(rules) {
		t.Error("what the new version has added must go")
	}
}

func TestUpdateSaysWhatItUnloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if lost, err := (parts{Engine: true}).unloads(path); err != nil || len(lost) != 0 {
		t.Error(lost, err)
	}
	if _, err := s.DB.Exec(`INSERT INTO kept_models (id,data) VALUES (1,'[{"Loaded":{"modelId":"nah","shares":[{"cardId":"0000:01:00.0","miB":5}]}},{"Loaded":{"modelId":"fern","shares":[{"cardId":"net:1:x","miB":5}]}}]')`); err != nil {
		t.Fatal(err)
	}
	s.DB.Close()
	for p, want := range map[parts][]string{{}: nil, {Cards: true}: {"fern"}, {Engine: true}: {"nah", "fern"}} {
		if lost, err := p.unloads(path); err != nil || !slices.Equal(lost, want) {
			t.Errorf("%+v: %v %v", p, lost, err)
		}
	}
}

func TestRemovingStopsWhatIsThere(t *testing.T) {
	dir := t.TempDir()
	wants := filepath.Join(dir, "multi-user.target.wants")
	os.Mkdir(wants, 0o755)
	for _, name := range []string{"kiserver.service", "kiserver-suche.service", "kiserver-person@.service", "kiserver-sicherung.service", "kiserver-sicherung.timer", "kiserver-x.socket", "fremd.service",
		"multi-user.target.wants/kiserver-person@1001.service", "multi-user.target.wants/kiserver.service"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	names, err := ownUnits(dir)
	if err != nil || len(names) != 6 || slices.Contains(names, "fremd.service") {
		t.Fatal(names, err)
	}
	want := []string{"kiserver-sicherung.timer", "kiserver-x.socket", "kiserver-sicherung.service", "kiserver-suche.service", "kiserver.service", "kiserver-person@1001.service"}
	list := toStop(dir, names)
	if !slices.Equal(list, want) {
		t.Fatal(list)
	}
	var tried []string
	stuck := ""
	systemctl := func(_ string, args ...string) error {
		unit := args[len(args)-1]
		if args[0] == "is-active" {
			if unit == stuck {
				return nil
			}
			return errors.New("inactive")
		}
		if args[0] == "disable" {
			tried = append(tried, unit)
		}
		return errors.New("trouble")
	}
	if err := endAll(list, systemctl); err != nil || !slices.Equal(tried, want) {
		t.Error("what does not run any more is no reason to stop", err, tried)
	}
	tried, stuck = nil, "kiserver-suche.service"
	if err := endAll(list, systemctl); err == nil || !slices.Equal(tried, want) {
		t.Error("one that still runs is one, but the others end too", err, tried)
	}
}
