// Package store is the database: one SQLite file with numbered versions.
// Before a new version changes an existing file, a copy is made next to it.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"time"

	_ "modernc.org/sqlite" // the database driver, pure Go
)

// migrations are applied in order and never changed afterwards, only extended.
// A module without a row is switched off. What was there before modules is on.
var migrations = []string{`
CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE COLLATE NOCASE, password TEXT NOT NULL,
  role TEXT NOT NULL CHECK (role IN ('admin','user')), terminal INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL);
CREATE TABLE sessions (token_hash BLOB PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  login_at INTEGER NOT NULL, seen_at INTEGER NOT NULL);
CREATE TABLE log (id INTEGER PRIMARY KEY, at INTEGER NOT NULL, user TEXT NOT NULL, action TEXT NOT NULL,
  target TEXT NOT NULL, detail TEXT NOT NULL, chain BLOB NOT NULL);
CREATE TABLE benchmarks (id INTEGER PRIMARY KEY, model TEXT NOT NULL, at INTEGER NOT NULL, read_tps REAL NOT NULL,
  write_tps REAL NOT NULL, cards INTEGER NOT NULL);
CREATE TABLE chats (id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  title TEXT NOT NULL, model TEXT NOT NULL DEFAULT '', updated_at INTEGER NOT NULL);
CREATE TABLE messages (id INTEGER PRIMARY KEY, chat_id INTEGER NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
  role TEXT NOT NULL, text TEXT NOT NULL, at INTEGER NOT NULL, tps REAL);
CREATE TABLE keys (id INTEGER PRIMARY KEY, name TEXT NOT NULL, hash BLOB NOT NULL UNIQUE, hint TEXT NOT NULL,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, created_at INTEGER NOT NULL, used_at INTEGER);
CREATE TABLE sources (id INTEGER PRIMARY KEY, kind TEXT NOT NULL, name TEXT NOT NULL, url TEXT NOT NULL,
  model TEXT NOT NULL, secret BLOB NOT NULL, hint TEXT NOT NULL);
`, `
ALTER TABLE users ADD COLUMN account TEXT NOT NULL DEFAULT '';
`, `
CREATE TABLE pairing (hash BLOB PRIMARY KEY, expires_at INTEGER NOT NULL);
CREATE TABLE controllers (id INTEGER PRIMARY KEY, name TEXT NOT NULL, hash BLOB NOT NULL UNIQUE, created_at INTEGER NOT NULL);
CREATE TABLE machines (id INTEGER PRIMARY KEY, name TEXT NOT NULL, address TEXT NOT NULL UNIQUE, ca BLOB NOT NULL, secret BLOB NOT NULL);
`, `
CREATE TABLE usage (who TEXT NOT NULL, day TEXT NOT NULL, requests INTEGER NOT NULL, input INTEGER NOT NULL, output INTEGER NOT NULL, PRIMARY KEY (who, day));
CREATE TABLE host (id TEXT NOT NULL);
CREATE TABLE chatgpt (id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, client_id TEXT NOT NULL,
  email TEXT NOT NULL, secret BLOB NOT NULL, active INTEGER NOT NULL, created_at INTEGER NOT NULL, UNIQUE (user_id, client_id));
`, `
CREATE TABLE pictures (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, created_at INTEGER NOT NULL,
  batch INTEGER NOT NULL, state TEXT NOT NULL, wish TEXT NOT NULL, writer TEXT NOT NULL, prompt TEXT NOT NULL DEFAULT '', safety INTEGER NOT NULL,
  width INTEGER NOT NULL, height INTEGER NOT NULL, seed INTEGER NOT NULL, error TEXT NOT NULL DEFAULT '', seconds INTEGER NOT NULL DEFAULT 0);
`, `
ALTER TABLE messages ADD COLUMN parts TEXT NOT NULL DEFAULT '';
ALTER TABLE messages ADD COLUMN model TEXT NOT NULL DEFAULT '';
ALTER TABLE messages ADD COLUMN error TEXT NOT NULL DEFAULT '';
ALTER TABLE messages ADD COLUMN detail TEXT NOT NULL DEFAULT '';
`, `
CREATE TABLE open_projects (user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, project TEXT NOT NULL, PRIMARY KEY (user_id, project));
`, `
ALTER TABLE users ADD COLUMN system TEXT NOT NULL DEFAULT '';
`, `
CREATE TABLE talk (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, project TEXT NOT NULL,
  at INTEGER NOT NULL, kind TEXT NOT NULL, data TEXT NOT NULL);
CREATE INDEX talk_of ON talk (user_id, project, id);
CREATE TABLE project_roles (user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, project TEXT NOT NULL, role TEXT NOT NULL, brain TEXT NOT NULL,
  PRIMARY KEY (user_id, project, role));
CREATE TABLE picture_card (id TEXT NOT NULL);
`, `
CREATE TABLE net_machines (id INTEGER PRIMARY KEY, name TEXT NOT NULL, address TEXT NOT NULL UNIQUE, secret BLOB NOT NULL);
`, `
ALTER TABLE messages ADD COLUMN steps TEXT NOT NULL DEFAULT '';
`, `
CREATE TABLE kept_models (id INTEGER PRIMARY KEY CHECK (id=1), data TEXT NOT NULL);
`, `
CREATE TABLE model_ahead (model TEXT PRIMARY KEY, tokens INTEGER NOT NULL);
`, `
CREATE TABLE model_here (model TEXT PRIMARY KEY);
`, `
CREATE TABLE modules (id TEXT PRIMARY KEY, enabled INTEGER NOT NULL);
INSERT INTO modules (id,enabled) VALUES ('bilder',1);
`}

// WriteFile writes a file completely or not at all, only for this user.
func WriteFile(path string, data []byte) error {
	if err := os.WriteFile(path+".neu", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".neu", path)
}

// Store gives access to the database. All writes go through one connection.
type Store struct {
	DB *sql.DB
}

// Open opens or creates the file and brings it to the current version.
func Open(path string) (*Store, error) {
	f, err := os.OpenFile(path, os.O_CREATE, 0o600) // never readable for others
	if err != nil {
		return nil, err
	}
	f.Close()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return nil, fmt.Errorf("database %s: %w", path, err)
	}
	if version > len(migrations) {
		return nil, fmt.Errorf("database %s comes from a newer program version", path)
	}
	if version > 0 && version < len(migrations) {
		copyPath := fmt.Sprintf("%s.v%d-%s", path, version, time.Now().Format("20060102-150405"))
		if _, err := db.Exec("VACUUM INTO ?", copyPath); err != nil {
			return nil, fmt.Errorf("backup before the update failed: %w", err)
		}
	}
	for ; version < len(migrations); version++ {
		tx, err := db.Begin()
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(migrations[version] + fmt.Sprintf("; PRAGMA user_version = %d", version+1)); err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("database update to version %d: %w", version+1, err)
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	}
	return &Store{db}, nil
}

// Dump copies the database file to a new one, consistent even while a server
// uses it, and leaves its version as it is.
func Dump(ctx context.Context, from, to string) error {
	db, err := sql.Open("sqlite", "file:"+from+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.ExecContext(ctx, "VACUUM INTO ?", to)
	return err
}

// Check reads a database file completely without changing it.
func Check(path string) error {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("database is damaged: %s", result)
	}
	return nil
}

// List runs a query and converts every row with scan. It never returns nil,
// so that JSON shows an empty list instead of null.
func List[T any](s *Store, scan func(func(...any) error) (T, error), query string, args ...any) ([]T, error) {
	out := []T{}
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		v, err := scan(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
