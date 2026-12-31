package store

// The log of actions. Every entry contains a checksum over itself and the entry
// before, so later changes are noticed. Someone with root rights could still
// recompute everything; the documentation says so.

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Entry is one logged action.
type Entry struct {
	ID     int64  `json:"id"`
	At     int64  `json:"at"`
	User   string `json:"user"`
	Action string `json:"action"`
	Target string `json:"target"`
	Detail string `json:"detail"`
}

func chain(before []byte, e Entry) []byte {
	h := sha256.New()
	h.Write(before)
	fmt.Fprintf(h, "%d|%q|%q|%q|%q", e.At, e.User, e.Action, e.Target, e.Detail)
	return h.Sum(nil)
}

// Log appends an action. Never pass secrets, terminal input or chat texts.
func (s *Store) Log(user, action, target, detail string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() // no effect after Commit
	var before []byte
	if err := tx.QueryRow("SELECT chain FROM log ORDER BY id DESC LIMIT 1").Scan(&before); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	e := Entry{At: time.Now().Unix(), User: user, Action: action, Target: target, Detail: detail}
	if _, err := tx.Exec("INSERT INTO log (at,user,action,target,detail,chain) VALUES (?,?,?,?,?,?)", e.At, user, action, target, detail, chain(before, e)); err != nil {
		return err
	}
	return tx.Commit()
}

// Entries returns up to 100 entries, newest first, older than id before (0 = newest).
func (s *Store) Entries(before int64) ([]Entry, error) {
	return List(s, func(scan func(...any) error) (e Entry, err error) {
		return e, scan(&e.ID, &e.At, &e.User, &e.Action, &e.Target, &e.Detail)
	}, "SELECT id,at,user,action,target,detail FROM log WHERE ?1=0 OR id<?1 ORDER BY id DESC LIMIT 100", before)
}

// VerifyLog returns the id of the first entry whose checksum is wrong, 0 if all fit.
func (s *Store) VerifyLog() (int64, error) {
	rows, err := s.DB.Query("SELECT id,at,user,action,target,detail,chain FROM log ORDER BY id")
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var before []byte
	for rows.Next() {
		var e Entry
		var sum []byte
		if err := rows.Scan(&e.ID, &e.At, &e.User, &e.Action, &e.Target, &e.Detail, &sum); err != nil {
			return 0, err
		}
		if string(chain(before, e)) != string(sum) {
			return e.ID, nil
		}
		before = sum
	}
	return 0, rows.Err()
}
