package main

// What belongs to a version beside the program: its service files and which
// parts have to start again with it. Kept before an update, so that going back
// brings back the whole version and not a mixture.

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"kiserver/internal/brand"
)

const (
	oldUnits  = "/usr/local/lib/" + brand.Name + "/stand"
	partsFile = "teile.json"
	rulesFile = "strom.rules"
)

// parts of the computing that a change of the version starts again.
type parts struct {
	Cards, Engine bool
	Down          string // services that did not run before either, so nobody expects them to
}

func notRunning(units ...string) string {
	list := []string{}
	for _, unit := range units {
		if exec.Command("systemctl", "is-active", "--quiet", unit).Run() != nil {
			list = append(list, unit)
		}
	}
	return strings.Join(list, " ")
}

// unloads names the loaded models that end when these parts start again.
func (p parts) unloads(database string) ([]string, error) {
	if !p.Cards && !p.Engine {
		return nil, nil
	}
	db, err := sql.Open("sqlite", "file:"+database+"?mode=ro")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var known bool
	if err := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name='kept_models'").Scan(&known); err != nil || !known {
		return nil, err // a version from before could not keep them anyway
	}
	var data string
	if err := db.QueryRow("SELECT data FROM kept_models").Scan(&data); errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var list []struct {
		Loaded struct {
			ModelID string `json:"modelId"`
			Shares  []struct {
				CardID string `json:"cardId"`
			} `json:"shares"`
		}
	}
	if err := json.Unmarshal([]byte(data), &list); err != nil {
		return nil, err
	}
	names := []string{}
	for _, x := range list {
		far := false
		for _, s := range x.Loaded.Shares {
			far = far || strings.HasPrefix(s.CardID, "net:")
		}
		if p.Engine || far {
			names = append(names, x.Loaded.ModelID)
		}
	}
	return names, nil
}

// kinds are the service files that this program uses. What starts others comes
// first, so that nothing starts again while everything is stopped.
var kinds = []string{".timer", ".socket", ".service"}

// ours are service files of this program, not those that somebody has added.
func ours(name string) bool {
	return strings.HasPrefix(name, brand.Name) && slices.Contains(kinds, filepath.Ext(name))
}

// ownUnits are the names of our service files that are really there, also of
// the search, in the order in which they can be stopped.
func ownUnits(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, kind := range kinds {
		for _, e := range entries {
			if ours(e.Name()) && filepath.Ext(e.Name()) == kind && !e.IsDir() {
				names = append(names, e.Name())
			}
		}
	}
	return names, nil
}

// toStop leaves out templates, which cannot run themselves, and adds the
// services of people that were made from one.
func toStop(dir string, names []string) []string {
	list := noTemplates(names)
	links, _ := filepath.Glob(filepath.Join(dir, "multi-user.target.wants", brand.Name+"-person@*.service")) // the pattern is valid
	for _, l := range links {
		list = append(list, filepath.Base(l))
	}
	return list
}

func noTemplates(names []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return strings.Contains(name, "@.") })
}

// endAll stops services one by one, so that one with trouble does not keep the
// others running. Only one that still runs afterwards is an error.
func endAll(units []string, do func(name string, args ...string) error) error {
	var all error
	for _, unit := range units {
		first := do("systemctl", "disable", "--now", unit)
		if do("systemctl", "is-active", "--quiet", unit) != nil {
			continue
		}
		if err := do("systemctl", "stop", unit); err != nil {
			all = errors.Join(all, first, err)
		}
	}
	return all
}

// unknownBefore are the services that the version kept in dir did not have. They
// have to end before their files go.
func unknownBefore(dir string, known []string) []string {
	if !exists(filepath.Join(dir, partsFile)) {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(known), func(name string) bool { return exists(filepath.Join(dir, name)) })
}

// keepUnits copies the present service files into a folder of root. Those of
// modules are left out: they belong to the files of the module, which stay.
func keepUnits(units, rules, dir string, next parts) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(units)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if ours(e.Name()) && !strings.HasPrefix(e.Name(), modulePrefix) && e.Type().IsRegular() {
			if err := copyFile(filepath.Join(units, e.Name()), filepath.Join(dir, e.Name()), 0o644); err != nil {
				return err
			}
		}
	}
	if exists(rules) {
		if err := copyFile(rules, filepath.Join(dir, rulesFile), 0o644); err != nil {
			return err
		}
	}
	b, err := json.Marshal(next)
	return errors.Join(err, os.WriteFile(filepath.Join(dir, partsFile), b, 0o644))
}

// unitsBack puts the kept service files back and removes those of known that did
// not exist then. Without a kept set, from a version before this, nothing changes.
func unitsBack(units, rules, dir string, known []string) (parts, error) {
	var old parts
	b, err := os.ReadFile(filepath.Join(dir, partsFile))
	if errors.Is(err, os.ErrNotExist) {
		return old, nil
	}
	if err != nil {
		return old, err
	}
	if err := json.Unmarshal(b, &old); err != nil {
		return old, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return old, err
	}
	names := []string{}
	for _, e := range entries {
		if ours(e.Name()) {
			names = append(names, e.Name())
			if err := copyFile(filepath.Join(dir, e.Name()), filepath.Join(units, e.Name()), 0o644); err != nil {
				return old, err
			}
		}
	}
	for _, name := range known {
		if ours(name) && !slices.Contains(names, name) {
			if err := os.Remove(filepath.Join(units, name)); err != nil && !os.IsNotExist(err) {
				return old, err
			}
		}
	}
	if saved := filepath.Join(dir, rulesFile); exists(saved) {
		return old, copyFile(saved, rules, 0o644)
	}
	if err := os.Remove(rules); err != nil && !os.IsNotExist(err) {
		return old, err
	}
	return old, nil
}
