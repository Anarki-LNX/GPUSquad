// Tests everything that could lose or falsify data.
package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenAgainKeepsDataAndRights(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	for range 2 {
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Log("anna", "login", "", ""); err != nil {
			t.Fatal(err)
		}
		s.DB.Close()
	}
	s, _ := Open(path)
	if e, err := s.Entries(0); err != nil || len(e) != 2 || e[0].ID != 2 {
		t.Fatalf("%v %v", e, err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("others can read the database: %v", info.Mode())
	}
}

func TestLogNoticesChanges(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"a", "b", "c"} {
		s.Log("anna", "load", target, "")
	}
	if id, err := s.VerifyLog(); id != 0 || err != nil {
		t.Fatal(id, err)
	}
	s.DB.Exec("UPDATE log SET user='bert' WHERE id=2")
	if id, _ := s.VerifyLog(); id != 2 {
		t.Errorf("change not noticed: %d", id)
	}
}

func TestBackupCanBeOpened(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(filepath.Join(dir, "a.db"))
	s.Log("anna", "load", "x", "")
	if err := Dump(context.Background(), filepath.Join(dir, "a.db"), filepath.Join(dir, "b.db")); err != nil {
		t.Fatal(err)
	}
	b, err := Open(filepath.Join(dir, "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	if e, _ := b.Entries(0); len(e) != 1 {
		t.Errorf("backup incomplete: %v", e)
	}
}

func TestNewerDatabaseIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	s, _ := Open(path)
	s.DB.Exec("PRAGMA user_version = 999")
	s.DB.Close()
	if _, err := Open(path); err == nil {
		t.Error("an old program must not touch a newer database")
	}
}

// What people already use stays switched on when modules arrive.
func TestUpdateKeepsPicturesOn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	all := migrations
	t.Cleanup(func() { migrations = all })
	for i, m := range all {
		if strings.Contains(m, "CREATE TABLE modules") {
			migrations = all[:i]
		}
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("SELECT * FROM modules"); err == nil {
		t.Fatal("this is no old database")
	}
	s.DB.Close()
	migrations = all
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer s.DB.Close()
	var on bool
	if err := s.DB.QueryRow("SELECT enabled FROM modules WHERE id='bilder'").Scan(&on); err != nil || !on {
		t.Error(on, err)
	}
}
