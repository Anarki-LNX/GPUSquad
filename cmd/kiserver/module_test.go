package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"kiserver/installation"
	"kiserver/internal/module"
)

// parcelOf is an invented module and the folder with its file.
func parcelOf(t *testing.T, text string) (module.Manifest, string) {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	if err := w.WriteHeader(&tar.Header{Name: "probe", Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(text))}); err != nil {
		t.Fatal(err)
	}
	w.Write([]byte(text))
	if err := errors.Join(w.Close(), z.Close()); err != nil {
		t.Fatal(err)
	}
	dir, sum := t.TempDir(), sha256.Sum256(b.Bytes())
	if err := os.WriteFile(filepath.Join(dir, "probe.tar.gz"), b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return module.Manifest{ID: "probe", DiskMiB: 1, Service: &module.Service{Program: "basis/probe", LimitMiB: 64},
		Files: []module.File{{Name: "probe.tar.gz", SHA256: hex.EncodeToString(sum[:]), Bytes: int64(b.Len()), Into: "basis", Unpack: true}}}, dir
}

func TestSettingUpAModule(t *testing.T) {
	var did []string
	var trouble error
	w := workshop{dir: filepath.Join(t.TempDir(), "module"), units: t.TempDir(), sockets: "/run/x",
		do: func(_ string, args ...string) error {
			did = append(did, strings.Join(args, " "))
			if args[0] == "is-active" {
				return errors.New("inactive")
			}
			return nil
		},
		try: func(_ context.Context, socket string) error {
			if socket != "/run/x/probe.sock" {
				t.Error(socket)
			}
			return trouble
		}}
	program := filepath.Join(w.dir, "probe/basis/probe")
	text := func(path string) string { b, _ := os.ReadFile(path); return string(b) }
	nothingLeft := func(when string) {
		t.Helper()
		units, _ := os.ReadDir(w.units)
		folders, _ := os.ReadDir(w.dir)
		if len(units) != 0 || len(folders) != 0 {
			t.Error(when, units, folders)
		}
	}

	m, from := parcelOf(t, "eins")
	trouble = errors.New("no answer")
	if err := w.setUp(t.Context(), m, from); err == nil {
		t.Error("the trial has failed")
	}
	nothingLeft("the first one that fails leaves nothing")

	trouble, did = nil, nil
	if err := w.setUp(t.Context(), m, from); err != nil {
		t.Fatal(err)
	}
	unit := text(filepath.Join(w.units, "kiserver-modul-probe.service"))
	if text(program) != "eins" || !strings.Contains(unit, "\nExecStart=/srv/kiserver/module/probe/basis/probe\n") || !strings.Contains(unit, "\nMemoryMax=64M\n") || strings.Contains(unit, "@ID@") {
		t.Error(text(program), unit)
	}
	if last := did[len(did)-1]; last != "enable --now kiserver-modul-probe.socket" {
		t.Error("only the socket starts", did)
	}

	next, newer := parcelOf(t, "zwei")
	next.Service.LimitMiB = 128
	trouble = errors.New("no answer")
	if err := w.setUp(t.Context(), next, newer); err == nil || text(program) != "eins" || text(filepath.Join(w.units, "kiserver-modul-probe.service")) != unit {
		t.Error("the one before has to be back", err, text(program))
	}
	did = nil
	os.WriteFile(filepath.Join(newer, "probe.tar.gz"), []byte("something else"), 0o600)
	if err := w.setUp(t.Context(), next, newer); err == nil || text(program) != "eins" || len(did) != 0 {
		t.Error("with a wrong file nothing may even stop", err, did)
	}
	trouble = nil
	next, newer = parcelOf(t, "drei")
	if err := w.setUp(t.Context(), next, newer); err != nil || text(program) != "drei" {
		t.Error(err, text(program))
	}
	if err := w.remove(next); err != nil {
		t.Fatal(err)
	}
	nothingLeft("removed")
	if err := w.remove(next); err != nil {
		t.Error("twice is no trouble", err)
	}
}

// Only a module whose description says so sees the graphics cards.
func TestCardsAreOnlyForThoseWhoAsk(t *testing.T) {
	unit := func(change func(*module.Service)) string {
		m := module.Manifest{ID: "probe", Service: &module.Service{Program: "a/b", LimitMiB: 64}}
		change(m.Service)
		texts, err := unitsFor(m)
		if err != nil || regexp.MustCompile(`@[A-Z]+@`).MatchString(texts["kiserver-modul-probe.service"]) {
			t.Fatal(texts, err)
		}
		return texts["kiserver-modul-probe.service"]
	}
	plain := unit(func(*module.Service) {})
	for _, line := range []string{"PrivateDevices=yes", "RestrictAddressFamilies=AF_UNIX", "PrivateNetwork=yes"} {
		if !strings.Contains(plain, "\n"+line+"\n") {
			t.Error(line)
		}
	}
	if strings.Contains(plain, "DeviceAllow") || strings.Contains(plain, "SupplementaryGroups") {
		t.Error("too many rights", plain)
	}
	card := unit(func(s *module.Service) { s.Card = true })
	for _, line := range []string{"DevicePolicy=closed", "DeviceAllow=char-drm rw", "SupplementaryGroups=render", "CacheDirectory=kiserver-modul-probe", "PrivateNetwork=yes"} {
		if !strings.Contains(card, "\n"+line+"\n") {
			t.Error(line)
		}
	}
	if strings.Contains(card, "PrivateDevices") || strings.Contains(card, "AF_INET") {
		t.Error(card)
	}
	voice, ok := module.Find("sprache")
	if !ok {
		t.Fatal("the voice is missing")
	}
	texts, err := unitsFor(voice)
	if text := texts["kiserver-modul-sprache.service"]; err != nil || !strings.Contains(text, "\nExecStart=/usr/local/bin/kiserver speech-service /srv/kiserver/module/sprache\n") || !strings.Contains(text, "\nPrivateNetwork=yes\n") {
		t.Error(text, err)
	}
	if _, there := commands[voice.Service.Role]; !there {
		t.Error("nobody plays this role")
	}
	if speechSocket != moduleRun+"/"+voice.ID+".sock" || voice.RAMMiB == nil || voice.VRAMMiB == nil {
		t.Error("the server needs the socket and the memory")
	}
}

func TestCollecting(t *testing.T) {
	m, there := parcelOf(t, "eins")
	loads := 0
	source := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		loads++
		if r.URL.Path == "/wrong" {
			w.Write(bytes.Repeat([]byte("x"), 1<<20))
			return
		}
		http.ServeFile(w, r, filepath.Join(there, "probe.tar.gz"))
	}))
	defer source.Close()
	old := loader
	defer func() { loader = old }()
	loader = source.Client()
	to := filepath.Join(t.TempDir(), "neu")
	m.Files[0].Source = source.URL + "/wrong"
	if err := collect(t.Context(), m, to, nil); err == nil {
		t.Error("another file was taken")
	}
	if left, _ := os.ReadDir(to); len(left) != 0 {
		t.Error("something is left", left)
	}
	if err := collect(t.Context(), m, to, []string{"/nowhere", there}); err != nil || loads != 1 {
		t.Error("it is already there", err, loads)
	}
	if err := collect(t.Context(), m, to, nil); err != nil || loads != 1 {
		t.Error("nothing to do", err, loads)
	}
	os.WriteFile(filepath.Join(to, "probe.tar.gz"), []byte("broken"), 0o600)
	m.Files[0].Source = source.URL + "/right"
	if err := collect(t.Context(), m, to, nil); err != nil || loads != 2 || check(filepath.Join(to, "probe.tar.gz"), m.Files[0]) != nil {
		t.Error(err, loads)
	}
	if err := old.CheckRedirect(httptest.NewRequest("GET", "http://example.com/x", nil), nil); err == nil {
		t.Error("without encryption")
	}
}

func TestOnlyKnownModulesAreSetUp(t *testing.T) {
	for _, id := range []string{"probe", "../bilder", "", "bilder"} { // pictures have a command of their own
		if _, err := ownModule(id); err == nil {
			t.Errorf("%q", id)
		}
	}
}

// Files of modules belong to their folder, not to the version of the program.
func TestModulesAreNoPartOfTheVersion(t *testing.T) {
	units, dir := t.TempDir(), filepath.Join(t.TempDir(), "stand")
	for _, name := range []string{"kiserver.service", "kiserver-modul-probe.socket", "kiserver-modul-probe.service"} {
		if err := os.WriteFile(filepath.Join(units, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if unknownBefore(dir, []string{"kiserver.service"}) != nil {
		t.Error("without a kept set nothing is known")
	}
	if err := keepUnits(units, filepath.Join(units, "none"), dir, parts{}); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(dir, "kiserver-modul-probe.socket")) || !exists(filepath.Join(dir, "kiserver.service")) {
		t.Error("a module that was removed since would come back")
	}
	if gone := unknownBefore(dir, []string{"kiserver.service", "kiserver-bilder.socket"}); len(gone) != 1 || gone[0] != "kiserver-bilder.socket" {
		t.Error(gone)
	}
}

func TestPaintingStartsAsTheVersionWants(t *testing.T) {
	units := t.TempDir()
	if imageEntry(units) != imageUnit {
		t.Error("versions before have no socket")
	}
	if err := os.WriteFile(filepath.Join(units, imageGate), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if imageEntry(units) != imageGate {
		t.Error("the socket starts the service")
	}
	for name, path := range map[string]string{imageGate: imageSocket, "modul-anschluss.vorlage": moduleRun + "/@ID@.sock"} {
		text, err := installation.Files.ReadFile(name)
		if err != nil || !strings.Contains(string(text), "\nListenStream="+path+"\n") {
			t.Errorf("%s does not open %s: %v", name, path, err)
		}
	}
	if text, err := installation.Files.ReadFile(imageUnit); err != nil || strings.Contains(string(text), "WantedBy=") || strings.Contains(string(text), "RuntimeDirectory=") {
		t.Error("the service must not start by itself nor take the folder of the socket away", err)
	}
}
