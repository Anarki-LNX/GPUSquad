package main

import (
	"archive/tar"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"kiserver/internal/store"
)

func TestAccountNames(t *testing.T) {
	for name, want := range map[string]string{"Carla": "ki-carla", "Jörg Müller": "ki-joerg-mueller", "../root": "ki-root", "a b\nc": "ki-a-b-c"} {
		if got := accountFor(name); got != want || !accountName.MatchString(got) {
			t.Errorf("%q: %q", name, got)
		}
	}
	if accountName.MatchString(accountFor("漢字")) && accountFor("漢字") != "ki-" {
		t.Error(accountFor("漢字"))
	}
}

func TestOldBackupsGo(t *testing.T) {
	dir := t.TempDir()
	for i := range keepDaily + 3 {
		os.WriteFile(filepath.Join(dir, fmt.Sprintf("2026-01-%02d_03-30-00_%s", i+1, dailyEnd)), nil, 0o600)
	}
	byHand := filepath.Join(dir, "2025-01-01_10-00-00_sicherung.tar.gz")
	os.WriteFile(byHand, nil, 0o600)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := thinOut(root); err != nil {
		t.Fatal(err)
	}
	left, _ := filepath.Glob(dir + "/*" + dailyEnd)
	if len(left) != keepDaily || filepath.Base(left[0])[:10] != "2026-01-04" {
		t.Error(left)
	}
	if _, err := os.Stat(byHand); err != nil {
		t.Error("a backup made by hand must stay")
	}
}

func TestPicturesComeBack(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "a", pictureDir), filepath.Join(dir, "b", pictureDir)
	for _, d := range []string{from, to} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(from+"/7.png", []byte("sieben"), 0o600)
	os.WriteFile(from+"/fremd.png", []byte("x"), 0o600)
	os.WriteFile(to+"/9.png", []byte("neun"), 0o600)
	var packed bytes.Buffer
	if err := packPictures(from, &packed); err != nil {
		t.Fatal(err)
	}
	if err := unpackPictures(to, bytes.NewReader(packed.Bytes())); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(to + "/7.png"); string(b) != "sieben" {
		t.Errorf("%q", b)
	}
	if all, _ := filepath.Glob(to + "/*"); len(all) != 1 {
		t.Error(all)
	}
	if old, _ := filepath.Glob(to + ".vor-*/9.png"); len(old) != 1 {
		t.Error("the pictures of before must stay beside", old)
	}
	// A broken or evil file changes nothing.
	var evil bytes.Buffer
	w := tar.NewWriter(&evil)
	w.WriteHeader(&tar.Header{Name: "../../8.png", Size: 1, Mode: 0o600})
	w.Write([]byte("x"))
	w.Close()
	for _, bad := range [][]byte{evil.Bytes(), packed.Bytes()[:515], packed.Bytes()[:700], packed.Bytes()[:1024]} {
		if err := unpackPictures(to, bytes.NewReader(bad)); err == nil {
			t.Errorf("accepted: %d bytes", len(bad))
		}
	}
	if b, _ := os.ReadFile(to + "/7.png"); string(b) != "sieben" {
		t.Error("the pictures are gone")
	}
	if rest, _ := filepath.Glob(filepath.Dir(to) + "/bilder-neu-*"); len(rest) != 0 {
		t.Error(rest)
	}
}

// Everything is looked at before the service stops.
func TestBackupIsCheckedFirst(t *testing.T) {
	work := t.TempDir()
	state := filepath.Join(work, stateDir)
	refused := func(what string) {
		t.Helper()
		if _, err := checkRestored(work); err == nil {
			t.Errorf("accepted: %s", what)
		}
	}
	refused("empty")
	os.MkdirAll(restoredProjects(work), 0o755)
	os.MkdirAll(state, 0o700)
	refused("no files of the server")
	os.WriteFile(state+"/authority.crt", nil, 0o600)
	os.WriteFile(state+"/authority.key", nil, 0o600)
	os.WriteFile(state+"/daten.db", []byte("this is not a database, but long enough to look like one"), 0o600)
	refused("broken database")
	os.Remove(state + "/daten.db")
	s, err := store.Open(state + "/daten.db")
	if err != nil {
		t.Fatal(err)
	}
	s.DB.Close()
	if names, err := checkRestored(work); err != nil || slices.Contains(names, pictureFile) || len(names) != 3 {
		t.Errorf("a backup from before pictures were in it: %v %v", names, err)
	}
	var packed bytes.Buffer
	packPictures(t.TempDir(), &packed)
	os.WriteFile(filepath.Join(state, pictureFile), packed.Bytes(), 0o600)
	if names, err := checkRestored(work); err != nil || !slices.Contains(names, pictureFile) {
		t.Errorf("%v %v", names, err)
	}
	os.WriteFile(filepath.Join(state, pictureFile), []byte(strings.Repeat("x", 2000)), 0o600)
	refused("broken pictures")
}
