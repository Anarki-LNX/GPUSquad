package main

// Setting up the program of a module from a folder, and removing it again. Root
// only knows the modules that are part of this program and takes nothing from
// the folder but files whose checksums it knows.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"kiserver/installation"
	"kiserver/internal/brand"
	"kiserver/internal/module"
)

const (
	moduleDir    = srvDir + "/module"
	moduleRun    = "/run/" + brand.Name + "-modul"
	modulePrefix = brand.Name + "-modul-"
)

func moduleCommand(ctx context.Context, args []string) error {
	if len(args) >= 3 && args[0] == "sammeln" { // needs no rights at all
		m, err := ownModule(args[1])
		if err != nil {
			return err
		}
		return collect(ctx, m, args[2], args[3:])
	}
	if err := needRoot(); err != nil {
		return err
	}
	w := workshop{dir: moduleDir, units: unitDir, sockets: moduleRun, do: run, try: tryModule}
	switch {
	case len(args) == 3 && args[0] == "einrichten":
		m, err := ownModule(args[1])
		if err != nil {
			return err
		}
		if !exists(program) {
			return errors.New("zuerst das Programm selbst einrichten: install")
		}
		fmt.Printf("Prüfe und kopiere %s, danach rund %d MB groß.\n", m.Name.DE, m.DiskMiB)
		if err := w.setUp(ctx, m, args[2]); err != nil {
			return err
		}
		fmt.Printf("%s ist eingerichtet. Schalte es jetzt in den Einstellungen unter Module ein.\n", m.Name.DE)
		return nil
	case len(args) == 2 && args[0] == "entfernen":
		m, err := ownModule(args[1])
		if err != nil {
			return err
		}
		if err := w.remove(m); err != nil {
			return err
		}
		fmt.Printf("%s ist entfernt. Was damit entstanden ist, bleibt.\n", m.Name.DE)
		return nil
	}
	return errors.New("Aufruf: modul sammeln NAME ORDNER [SCHON-VORHANDEN ...], modul einrichten NAME ORDNER oder modul entfernen NAME")
}

// ownModule finds a module that has a program to set up.
func ownModule(id string) (module.Manifest, error) {
	m, ok := module.Find(id)
	if !ok {
		names := []string{}
		for _, m := range module.All() {
			names = append(names, m.ID)
		}
		return m, fmt.Errorf("das Modul %q gibt es nicht, nur: %s", id, strings.Join(names, ", "))
	}
	if m.Service == nil {
		return m, fmt.Errorf("%s hat hier nichts einzurichten. Programm und Modelle zum Malen kommen mit image-add", m.Name.DE)
	}
	return m, nil
}

// workshop is where modules are set up; tests use another one.
type workshop struct {
	dir, units, sockets string
	do                  func(name string, args ...string) error
	try                 func(ctx context.Context, socket string) error
}

// cards is what only a module gets that computes on graphics cards: the nodes for
// computing, not those for screens, and a folder for what the driver prepares.
// Without it the first sentence after every start takes seconds longer.
const cards = `# Nur Knoten zum Rechnen, keine Bildschirme und keine anderen Geräte.
DevicePolicy=closed
DeviceAllow=char-drm rw
DeviceAllow=char-nvidia* rw
SupplementaryGroups=render
TemporaryFileSystem=/dev/shm
CacheDirectory=@UNIT@
Environment=XDG_CACHE_HOME=/var/cache/@UNIT@`

// unitsFor fills the one template that all modules share. The values come from
// a checked description, see module.Parse.
func unitsFor(m module.Manifest) (map[string]string, error) {
	home := moduleDir + "/" + m.ID
	start, devices, families := home+"/"+m.Service.Program, "PrivateDevices=yes", "AF_UNIX"
	if m.Service.Role != "" {
		start = program + " " + m.Service.Role + " " + home
	}
	if m.Service.Inner {
		families += " AF_INET" // PrivateNetwork leaves nobody to talk to but itself
	}
	if m.Service.Card {
		devices = strings.ReplaceAll(cards, "@UNIT@", modulePrefix+m.ID)
		families += " AF_NETLINK" // the driver asks for changes of the cards
	}
	fill := strings.NewReplacer("@ID@", m.ID, "@START@", start, "@RAM@", strconv.FormatInt(m.Service.LimitMiB, 10), "@GERAETE@", devices, "@ANSCHLUESSE@", families)
	texts := map[string]string{}
	for template, end := range map[string]string{"modul-dienst.vorlage": ".service", "modul-anschluss.vorlage": ".socket"} {
		text, err := installation.Files.ReadFile(template)
		if err != nil {
			return nil, err
		}
		texts[modulePrefix+m.ID+end] = fill.Replace(string(text))
	}
	return texts, nil
}

// setUp puts a module in the place of an older one. When anything fails, the
// older one is back.
func (w workshop) setUp(ctx context.Context, m module.Manifest, from string) error {
	texts, err := unitsFor(m)
	if err != nil {
		return err
	}
	target := filepath.Join(w.dir, m.ID)
	fresh, old := filepath.Join(w.dir, "."+m.ID+".neu"), filepath.Join(w.dir, "."+m.ID+".alt")
	if err := errors.Join(os.MkdirAll(w.dir, 0o755), os.RemoveAll(fresh)); err != nil {
		return err
	}
	if exists(target) { // otherwise .alt may be the only one, after a power failure
		if err := os.RemoveAll(old); err != nil {
			return err
		}
	}
	if err := os.Mkdir(fresh, 0o700); err != nil {
		return err
	}
	defer os.RemoveAll(fresh) // is gone after the rename
	if err := errors.Join(m.Place(from, fresh), os.Chmod(fresh, 0o755)); err != nil {
		return fmt.Errorf("%w. Es bleibt alles, wie es war", err)
	}
	before := map[string]string{}
	for name := range texts {
		if b, err := os.ReadFile(filepath.Join(w.units, name)); err == nil {
			before[name] = string(b)
		}
	}
	if err := w.stop(m.ID); err != nil {
		return err
	}
	if exists(target) {
		if err := os.Rename(target, old); err != nil {
			return errors.Join(err, w.start(m.ID, before))
		}
	}
	err = os.Rename(fresh, target)
	if err == nil {
		err = w.start(m.ID, texts)
	}
	if err == nil {
		err = w.try(ctx, filepath.Join(w.sockets, m.ID+".sock"))
	}
	if err == nil {
		return os.RemoveAll(old)
	}
	err = errors.Join(fmt.Errorf("das Modul startet nicht: %w", err), w.stop(m.ID), os.RemoveAll(target))
	if !exists(old) {
		return errors.Join(err, w.clear(m.ID))
	}
	return errors.Join(err, os.Rename(old, target), w.start(m.ID, before))
}

// start writes the service files and opens the socket. The program itself only
// starts when somebody asks it.
func (w workshop) start(id string, texts map[string]string) error {
	if len(texts) == 0 {
		return nil
	}
	for name, text := range texts {
		if err := os.WriteFile(filepath.Join(w.units, name), []byte(text), 0o644); err != nil {
			return err
		}
	}
	gate := modulePrefix + id + ".socket"
	w.do("systemctl", "reset-failed", modulePrefix+id+".service", gate) // fails when nothing has failed
	return errors.Join(w.do("systemctl", "daemon-reload"), w.do("systemctl", "enable", "--now", gate))
}

// stop ends what runs of a module.
func (w workshop) stop(id string) error {
	there := slices.DeleteFunc([]string{modulePrefix + id + ".socket", modulePrefix + id + ".service"}, func(name string) bool { return !exists(filepath.Join(w.units, name)) })
	return endAll(there, w.do)
}

// clear removes the service files, stop has to come first.
func (w workshop) clear(id string) error {
	for _, end := range []string{".socket", ".service"} {
		if err := os.Remove(filepath.Join(w.units, modulePrefix+id+end)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return w.do("systemctl", "daemon-reload")
}

func (w workshop) remove(m module.Manifest) error {
	if err := w.stop(m.ID); err != nil {
		return err
	}
	if unit := modulePrefix + m.ID + ".service"; m.Service.Card && exists(filepath.Join(w.units, unit)) {
		if err := w.do("systemctl", "clean", "--what=cache", unit); err != nil {
			fmt.Printf("Der Zwischenspeicher bleibt liegen: %v\n", err)
		}
	}
	return errors.Join(w.clear(m.ID), os.RemoveAll(filepath.Join(w.dir, m.ID)),
		os.RemoveAll(filepath.Join(w.dir, "."+m.ID+".neu")), os.RemoveAll(filepath.Join(w.dir, "."+m.ID+".alt")))
}

// tryModule starts the program once and ends it again: it is still switched off.
func tryModule(ctx context.Context, socket string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err := module.Ask(ctx, socket, "GET", "/ready"); err != nil {
		return err
	}
	return module.Ask(ctx, socket, "POST", "/end")
}
