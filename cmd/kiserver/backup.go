package main

// The backup of every night: made, tried out, kept for two weeks, and copied to
// a second disk if there is one.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"kiserver/internal/store"
)

const (
	dailyEnd   = "taeglich.tar.gz"
	keepDaily  = 14
	backupNote = srvDir + "/sicherung.json"
	secondDir  = ".sicherungen" // inside the folder of the models
)

// backupState is what the page shows. It contains nothing secret.
type backupState struct {
	At     int64  `json:"at"`
	OK     bool   `json:"ok"` // made and tried out
	Size   int64  `json:"size"`
	Second bool   `json:"second"` // there is a copy on another disk
	Error  string `json:"error"`
}

func backupDaily(ctx context.Context, _ []string) error {
	if err := needRoot(); err != nil {
		return err
	}
	state := backupState{At: time.Now().Unix()}
	archive := freshName(dailyEnd)
	err := makeBackup(ctx, archive)
	if err == nil {
		err = tryBackup(archive)
	}
	if err == nil {
		state.OK = true
		if info, err := os.Stat(archive); err == nil {
			state.Size = info.Size()
		}
		if state.Second, err = copyToSecondDisk(archive); err != nil {
			state.Error = err.Error()
		}
		root, openErr := os.OpenRoot(backupDir)
		if openErr != nil {
			err = errors.Join(err, openErr)
		} else {
			err = errors.Join(err, thinOut(root), root.Close())
		}
	} else {
		state.Error = err.Error()
	}
	text, _ := json.Marshal(state) // plain fields cannot fail
	return errors.Join(err, os.WriteFile(backupNote+".neu", text, 0o644), os.Chmod(backupNote+".neu", 0o644), os.Rename(backupNote+".neu", backupNote))
}

// tryBackup unpacks a backup and reads it. A backup that nobody has tried is
// only a hope.
func tryBackup(archive string) error {
	work, err := os.MkdirTemp(backupDir, "probe-") // belongs to root
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err := run("tar", "--extract", "--gzip", "--file", archive, "--directory", work, "--no-same-owner"); err != nil {
		return err
	}
	if err := store.Check(filepath.Join(work, stateDir, "daten.db")); err != nil {
		return fmt.Errorf("die Datenbank in der Sicherung ist nicht lesbar: %w", err)
	}
	if err := checkPictures(filepath.Join(work, stateDir, pictureFile)); err != nil {
		return err
	}
	count := func(base string) int {
		found, _ := filepath.Glob(base + srvDir + "/projekte/*/05_Projekte/*/START.md") // the pattern is valid
		return len(found)
	}
	if there, here := count(work), count(""); there < here {
		return fmt.Errorf("in der Sicherung fehlen Projekte: %d von %d", there, here)
	}
	return nil
}

// copyToSecondDisk puts a copy beside the models when they are on another disk.
// That folder belongs to the server, so nothing in it is trusted: no link can
// lead out of it, and only a folder of root is used.
func copyToSecondDisk(archive string) (bool, error) {
	var a, b syscall.Stat_t
	if err := errors.Join(syscall.Stat(backupDir, &a), syscall.Stat(modelDir, &b)); err != nil || a.Dev == b.Dev {
		return false, err
	}
	models, err := os.OpenRoot(modelDir)
	if err != nil {
		return false, err
	}
	defer models.Close()
	if err := models.Mkdir(secondDir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return false, err
	}
	second, err := models.OpenRoot(secondDir)
	if err != nil {
		return false, err
	}
	defer second.Close()
	if info, err := second.Stat("."); err != nil || info.Sys().(*syscall.Stat_t).Uid != 0 || info.Mode().Perm() != 0o700 {
		return false, errors.New("der Ordner für die zweite Kopie gehört nicht root")
	}
	in, err := os.Open(archive)
	if err != nil {
		return false, err
	}
	defer in.Close()
	name := filepath.Base(archive)
	out, err := second.OpenFile(name+".neu", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return false, err
	}
	_, err = io.Copy(out, in)
	if err := errors.Join(err, out.Sync(), out.Close()); err != nil {
		return false, err
	}
	if err := second.Rename(name+".neu", name); err != nil {
		return false, err
	}
	return true, thinOut(second) // through the folder that was checked, not by its name
}

// thinOut removes the oldest nightly backups. Those made by hand stay.
func thinOut(dir *os.Root) error {
	old, err := fs.Glob(dir.FS(), "*_"+dailyEnd) // sorted by date
	for len(old) > keepDaily {
		err = errors.Join(err, dir.Remove(old[0]))
		old = old[1:]
	}
	return err
}

// lastBackup is what the page may know about the last night, nil when there was none.
func lastBackup() any {
	text, err := os.ReadFile(backupNote)
	var s backupState
	if err != nil || json.Unmarshal(text, &s) != nil {
		return nil
	}
	return s
}
