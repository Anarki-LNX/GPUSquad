// Tests everything that could open or block access.
package auth

import (
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/store"
)

const good = "ein langes Passwort"

func setup(t *testing.T) (*Auth, *time.Time) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	a := New(s, func() time.Time { return now })
	return a, &now
}

func want(t *testing.T, name string, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Errorf("%s: got %v, want %v", name, err, target)
	}
}

func TestSetupOnlyOnceAndOnlyWithCode(t *testing.T) {
	a, _ := setup(t)
	code, _ := a.SetupCode()
	_, err := a.Setup("x", "falsch", "anna", good)
	want(t, "wrong code", err, ErrWrongCode)
	_, err = a.Setup("x", code, "anna", "kurz")
	want(t, "short password", err, ErrWeakPassword)
	u, err := a.Setup("x", code, "anna", good)
	if err != nil || !u.Admin() {
		t.Fatal(u, err)
	}
	_, err = a.Setup("x", code, "bert", good)
	want(t, "second setup", err, ErrSetupDone)
}

func TestLoginAndGuessing(t *testing.T) {
	a, now := setup(t)
	a.Create("anna", good, "admin", true)
	if _, err := a.Login("pc", "Anna", good); err != nil {
		t.Fatal(err)
	}
	for range freeAttempts {
		_, err := a.Login("evil", "anna", "falsch")
		want(t, "wrong password", err, ErrWrongLogin)
	}
	_, err := a.Login("evil", "anna", good)
	want(t, "locked", err, ErrTooMany)
	if _, err := a.Login("pc", "anna", good); err != nil {
		t.Errorf("others must not be locked out: %v", err)
	}
	*now = now.Add(lockTime + time.Second)
	if _, err := a.Login("evil", "anna", good); err != nil {
		t.Errorf("lock must end: %v", err)
	}
}

func TestManyGuessesAtOnce(t *testing.T) {
	a, _ := setup(t)
	a.Create("anna", good, "admin", true)
	var checked atomic.Int32
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() {
			if _, err := a.Login("evil", "anna", "falsch"); errors.Is(err, ErrWrongLogin) {
				checked.Add(1)
			}
		})
	}
	wg.Wait()
	if checked.Load() > freeAttempts {
		t.Errorf("%d guesses were checked", checked.Load())
	}
}

func TestSessions(t *testing.T) {
	a, now := setup(t)
	anna, _ := a.Create("anna", good, "admin", true)
	bert, _ := a.Create("bert", good, "user", true)
	token, _ := a.StartSession(bert.ID)
	if u, err := a.Check(token); err != nil || !u.Terminal {
		t.Fatal(u, err)
	}
	for range 3 { // every use starts the time anew
		*now = now.Add(SessionLife - time.Hour)
		if u, err := a.Check(token); err != nil || !u.Terminal {
			t.Errorf("a login lasts as long as it is used: %+v %v", u, err)
		}
	}
	a.Update(anna.ID, bert.ID, "user", false, "")
	_, err := a.Check(token)
	want(t, "changed rights end sessions", err, core.ErrUnauthorized)
	token, _ = a.StartSession(anna.ID)
	*now = now.Add(SessionLife + time.Hour)
	_, err = a.Check(token)
	want(t, "expired", err, core.ErrUnauthorized)
}

func TestLastAdminStays(t *testing.T) {
	a, _ := setup(t)
	u, _ := a.Create("anna", good, "admin", true)
	want(t, "delete", a.Delete(u.ID), ErrLastAdmin)
	want(t, "demote", a.Update(u.ID, u.ID, "user", true, ""), ErrLastAdmin)
}

func TestResetPassword(t *testing.T) {
	a, _ := setup(t)
	u, _ := a.Create("anna", good, "admin", true)
	token, _ := a.StartSession(u.ID)
	if _, err := a.store.DB.Exec("INSERT INTO keys (name,hash,hint,user_id,created_at) VALUES ('x',x'01','',?,0)", u.ID); err != nil {
		t.Fatal(err)
	}
	p, err := a.ResetPassword("anna")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Login("x", "anna", p); err != nil {
		t.Error(err)
	}
	_, err = a.Login("y", "anna", good)
	want(t, "old password", err, ErrWrongLogin)
	_, err = a.Check(token)
	want(t, "old session", err, core.ErrUnauthorized)
	var keys int
	if a.store.DB.QueryRow("SELECT count(*) FROM keys").Scan(&keys); keys != 0 {
		t.Error("keys for programs must go with the old password")
	}
}

// The real account on the computer is connected by root. It must not go to
// whoever sets a new password for that person.
func TestRealAccountEnds(t *testing.T) {
	a, _ := setup(t)
	anna, _ := a.Create("anna", good, "admin", true)
	other, _ := a.Create("other", good, "admin", true)
	system := func() string {
		users, _ := a.Users()
		for _, u := range users {
			if u.ID == anna.ID {
				return u.System
			}
		}
		return "?"
	}
	for _, c := range []struct {
		name     string
		by       int64
		role     string
		terminal bool
		password string
		stays    bool
	}{
		{"nothing changed", other.ID, "admin", true, "", true},
		{"own password", anna.ID, "admin", true, good + "2", true},
		{"password by somebody else", other.ID, "admin", true, good + "3", false},
		{"no admin", other.ID, "user", true, "", false},
		{"no terminals", other.ID, "admin", false, "", false},
	} {
		a.Update(other.ID, anna.ID, "admin", true, "")
		if err := a.SetSystem("anna", "carla"); err != nil {
			t.Fatal(err)
		}
		if err := a.Update(c.by, anna.ID, c.role, c.terminal, c.password); err != nil || (system() == "carla") != c.stays {
			t.Errorf("%s: %q %v", c.name, system(), err)
		}
	}
}

func TestTwoAdminsAtTheSameTime(t *testing.T) {
	for range 20 {
		a, _ := setup(t)
		one, _ := a.Create("one", good, "admin", false)
		two, _ := a.Create("two", good, "admin", false)
		var all sync.WaitGroup
		for _, id := range []int64{one.ID, two.ID} {
			all.Go(func() { a.Update(id, id, "user", false, "") })
		}
		all.Wait()
		var left int
		if a.store.DB.QueryRow("SELECT count(*) FROM users WHERE role='admin'").Scan(&left); left != 1 {
			t.Fatalf("%d admins left", left)
		}
	}
}
