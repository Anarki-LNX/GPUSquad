// Package auth handles people, passwords and sessions. Passwords are stored as
// Argon2id, sessions only as a checksum of their token.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"

	"kiserver/internal/core"
	"kiserver/internal/store"
)

// Errors that the UI translates by their text.
var (
	ErrWrongLogin   = errors.New("wrong_login")
	ErrWrongCode    = errors.New("wrong_code")
	ErrTooMany      = errors.New("too_many_attempts")
	ErrWeakPassword = errors.New("weak_password")
	ErrLastAdmin    = errors.New("last_admin")
	ErrSetupDone    = errors.New("setup_done")
)

// SessionLife is how long a login lasts without any use. Every use starts it
// anew. Browsers keep no cookie for longer than these 400 days.
const SessionLife = 400 * 24 * time.Hour

const (
	minPassword     = 12
	maxPassword     = 200 // longer ones would only cost time
	freeAttempts    = 5
	lockTime        = time.Minute
	parallelHashing = 2 // each one needs 64 MiB
)

// User is a person who may log in.
type User struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Terminal bool   `json:"terminal"`
	Account  string `json:"account"` // Linux account for terminals, "" while there is none
	System   string `json:"system"`  // their real account on this computer, "" unless root has connected it
}

// Admin says whether the user may change the system.
func (u User) Admin() bool { return u.Role == "admin" }

type attempts struct {
	count int
	until time.Time
}

// Auth is ready after New.
type Auth struct {
	one     sync.Mutex // checks and changes who is admin, one at a time
	store   *store.Store
	now     func() time.Time
	mu      sync.Mutex
	failed  map[string]attempts
	code    string
	hashing chan struct{}
	dummy   string
}

// New prepares the login. now is replaceable for tests.
func New(s *store.Store, now func() time.Time) *Auth {
	a := &Auth{store: s, now: now, failed: map[string]attempts{}, code: rand.Text()[:10], hashing: make(chan struct{}, parallelHashing)}
	a.dummy = a.hash(rand.Text())
	return a
}

// SetupCode returns the code for the first admin, "" once somebody exists.
func (a *Auth) SetupCode() (string, error) {
	var n int
	if err := a.store.DB.QueryRow("SELECT count(*) FROM users").Scan(&n); err != nil {
		return "", err
	}
	if n > 0 {
		return "", nil
	}
	return a.code, nil
}

// Setup creates the first admin if the code is right.
func (a *Auth) Setup(from, code, name, password string) (User, error) {
	a.one.Lock()
	defer a.one.Unlock()
	want, err := a.SetupCode()
	if err != nil {
		return User{}, err
	}
	if want == "" {
		return User{}, ErrSetupDone
	}
	if err := a.attempt(from); err != nil {
		return User{}, err
	}
	if subtle.ConstantTimeCompare([]byte(strings.ToUpper(strings.TrimSpace(code))), []byte(want)) != 1 {
		return User{}, ErrWrongCode
	}
	a.succeeded(from)
	return a.Create(name, password, "admin", true)
}

// Create adds a person.
func (a *Auth) Create(name, password, role string, terminal bool) (User, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 60 || role != "admin" && role != "user" {
		return User{}, core.ErrBadRequest
	}
	if err := checkPassword(password); err != nil {
		return User{}, err
	}
	var taken int
	if err := a.store.DB.QueryRow("SELECT count(*) FROM users WHERE name=?", name).Scan(&taken); err != nil {
		return User{}, err
	}
	if taken > 0 {
		return User{}, core.ErrNameTaken
	}
	r, err := a.store.DB.Exec("INSERT INTO users (name,password,role,terminal,created_at) VALUES (?,?,?,?,?)", name, a.hash(password), role, terminal, a.now().Unix())
	if err != nil {
		return User{}, err
	}
	id, err := r.LastInsertId()
	return User{ID: id, Name: name, Role: role, Terminal: terminal}, err
}

// Login checks name and password. from is the address, used against guessing.
func (a *Auth) Login(from, name, password string) (User, error) {
	if err := a.attempt(from); err != nil {
		return User{}, err
	}
	var u User
	var hash string
	err := a.store.DB.QueryRow("SELECT id,name,role,terminal,password FROM users WHERE name=?", strings.TrimSpace(name)).Scan(&u.ID, &u.Name, &u.Role, &u.Terminal, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		hash = a.dummy // equally slow, so nobody can find out which names exist
	} else if err != nil {
		return User{}, err
	}
	if len(password) > maxPassword || !a.verify(hash, password) || u.ID == 0 {
		return User{}, ErrWrongLogin
	}
	a.succeeded(from)
	return u, nil
}

// StartSession returns a new token for the cookie.
func (a *Auth) StartSession(userID int64) (string, error) {
	token := rand.Text() + rand.Text()
	sum := sha256.Sum256([]byte(token))
	now := a.now().Unix()
	if _, err := a.store.DB.Exec("DELETE FROM sessions WHERE seen_at<?", a.now().Add(-SessionLife).Unix()); err != nil {
		return "", err
	}
	_, err := a.store.DB.Exec("INSERT INTO sessions VALUES (?,?,?,?)", sum[:], userID, now, now)
	return token, err
}

// Check returns the user of a token. Rights are read again every time, so a
// change takes effect at once.
func (a *Auth) Check(token string) (User, error) {
	sum := sha256.Sum256([]byte(token))
	var u User
	var seen int64
	err := a.store.DB.QueryRow("SELECT u.id,u.name,u.role,u.terminal,u.account,u.system,s.seen_at FROM sessions s JOIN users u ON u.id=s.user_id WHERE token_hash=?", sum[:]).Scan(&u.ID, &u.Name, &u.Role, &u.Terminal, &u.Account, &u.System, &seen)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, core.ErrUnauthorized
	}
	if err != nil {
		return User{}, err
	}
	pause := a.now().Sub(time.Unix(seen, 0))
	if pause > SessionLife {
		return User{}, core.ErrUnauthorized
	}
	if pause > time.Minute {
		_, err = a.store.DB.Exec("UPDATE sessions SET seen_at=? WHERE token_hash=?", a.now().Unix(), sum[:])
	}
	return u, err
}

// MayUseTerminal says whether a person still has the right, for long work that
// began under it.
func (a *Auth) MayUseTerminal(id int64) bool {
	var ok bool
	err := a.store.DB.QueryRow("SELECT terminal FROM users WHERE id=?", id).Scan(&ok)
	return err == nil && ok
}

// EndSession logs out.
func (a *Auth) EndSession(token string) error {
	sum := sha256.Sum256([]byte(token))
	_, err := a.store.DB.Exec("DELETE FROM sessions WHERE token_hash=?", sum[:])
	return err
}

// Users lists everybody.
func (a *Auth) Users() ([]User, error) {
	return store.List(a.store, func(scan func(...any) error) (u User, err error) {
		return u, scan(&u.ID, &u.Name, &u.Role, &u.Terminal, &u.Account, &u.System)
	}, "SELECT id,name,role,terminal,account,system FROM users ORDER BY name")
}

// Update changes rights and, if not empty, the password. All sessions of the
// person end, so that nobody keeps old rights. by is who does it: a new password
// from somebody else must not open the real account on this computer, which only
// root connects.
func (a *Auth) Update(by, id int64, role string, terminal bool, password string) error {
	a.one.Lock()
	defer a.one.Unlock()
	if role != "admin" && role != "user" {
		return core.ErrBadRequest
	}
	if role == "user" {
		if err := a.notLastAdmin(id); err != nil {
			return err
		}
	}
	if password != "" {
		if err := checkPassword(password); err != nil {
			return err
		}
	}
	if role != "admin" || !terminal || password != "" && by != id {
		if _, err := a.store.DB.Exec("UPDATE users SET system='' WHERE id=?", id); err != nil {
			return err
		}
	}
	if password != "" {
		if _, err := a.store.DB.Exec("UPDATE users SET password=? WHERE id=?", a.hash(password), id); err != nil {
			return err
		}
		// Whoever knew the old password may also have made keys for programs.
		if _, err := a.store.DB.Exec("DELETE FROM keys WHERE user_id=?", id); err != nil {
			return err
		}
	}
	r, err := a.store.DB.Exec("UPDATE users SET role=?, terminal=? WHERE id=?", role, terminal, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return core.ErrNotFound
	}
	_, err = a.store.DB.Exec("DELETE FROM sessions WHERE user_id=?", id)
	return err
}

// Delete removes a person with sessions and chats.
func (a *Auth) Delete(id int64) error {
	a.one.Lock()
	defer a.one.Unlock()
	if err := a.notLastAdmin(id); err != nil {
		return err
	}
	_, err := a.store.DB.Exec("DELETE FROM users WHERE id=?", id)
	return err
}

// ResetPassword is the way back in for somebody at the machine itself. It
// returns a new random password and ends all sessions of the person. Keys for
// programs go too: whoever knew the old password may have made some.
func (a *Auth) ResetPassword(name string) (string, error) {
	var id int64
	err := a.store.DB.QueryRow("SELECT id FROM users WHERE name=?", name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", core.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	password := rand.Text()[:20]
	if _, err := a.store.DB.Exec("UPDATE users SET password=? WHERE id=?", a.hash(password), id); err != nil {
		return "", err
	}
	if _, err := a.store.DB.Exec("DELETE FROM keys WHERE user_id=?", id); err != nil {
		return "", err
	}
	_, err = a.store.DB.Exec("DELETE FROM sessions WHERE user_id=?", id)
	return password, err
}

// SetAccount connects a person with a Linux account. Only the command at the
// machine does this, never the web interface.
func (a *Auth) SetAccount(name, account string) error {
	r, err := a.store.DB.Exec("UPDATE users SET account=? WHERE name=?", account, name)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return core.ErrNotFound
	}
	return nil
}

// SetSystem connects an admin with their real account for work on the computer
// itself, "" ends it. Like SetAccount only for the command at the machine.
func (a *Auth) SetSystem(name, account string) error {
	r, err := a.store.DB.Exec("UPDATE users SET system=? WHERE name=? AND (role='admin' OR ?='')", account, name, account)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return core.ErrNotFound
	}
	return nil
}

func (a *Auth) notLastAdmin(id int64) error {
	var others int
	if err := a.store.DB.QueryRow("SELECT count(*) FROM users WHERE role='admin' AND id<>?", id).Scan(&others); err != nil {
		return err
	}
	if others == 0 {
		return ErrLastAdmin
	}
	return nil
}

// attempt counts a try before the slow check, so that many at the same time
// cannot slip through. A right password clears the count again.
func (a *Auth) attempt(from string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.now().Before(a.failed[from].until) {
		return ErrTooMany
	}
	if len(a.failed) > 10_000 { // do not let strangers fill the memory
		clear(a.failed)
	}
	f := a.failed[from]
	f.count++
	if f.count >= freeAttempts {
		f.until = a.now().Add(lockTime * time.Duration(min(f.count-freeAttempts+1, 30)))
	}
	a.failed[from] = f
	return nil
}

func (a *Auth) succeeded(from string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.failed, from)
}

func checkPassword(p string) error {
	if len([]rune(p)) < minPassword || len(p) > maxPassword {
		return ErrWeakPassword
	}
	return nil
}

func (a *Auth) derive(password string, salt []byte) []byte {
	a.hashing <- struct{}{}
	defer func() { <-a.hashing }()
	return argon2.IDKey([]byte(password), salt, 2, 64*1024, 2, 32)
}

func (a *Auth) hash(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt) // never fails since Go 1.24
	enc := base64.RawStdEncoding
	return fmt.Sprintf("argon2id$2$65536$2$%s$%s", enc.EncodeToString(salt), enc.EncodeToString(a.derive(password, salt)))
}

func (a *Auth) verify(hash, password string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || strings.Join(parts[:4], "$") != "argon2id$2$65536$2" {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	return err1 == nil && err2 == nil && subtle.ConstantTimeCompare(a.derive(password, salt), want) == 1
}
