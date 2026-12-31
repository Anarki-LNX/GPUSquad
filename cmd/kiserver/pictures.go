package main

// Pictures in a backup. They are packed and unpacked under the account of the
// server: root never writes into its folders.

import (
	"archive/tar"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"kiserver/internal/api"
	"kiserver/internal/store"
)

const (
	pictureDir  = "bilder"
	pictureFile = "bilder.tar" // in a backup, older ones have none
)

var pictureName = regexp.MustCompile(`^[0-9]{1,18}\.png$`)

const maxPicture = 200 << 20

// endName is the last entry and says how many pictures there are. Without it a
// file that was cut off between two pictures would look complete.
const endName = "anzahl"

// packPictures writes all pictures of a folder into out.
func packPictures(dir string, out io.Writer) error {
	files, _ := filepath.Glob(filepath.Join(dir, "*.png")) // the pattern is valid
	w, packed := tar.NewWriter(out), 0
	for _, path := range files {
		if !pictureName.MatchString(filepath.Base(path)) {
			continue
		}
		if err := packOne(w, path); os.IsNotExist(err) {
			continue // deleted by its owner in this moment
		} else if err != nil {
			return err
		}
		packed++
	}
	end := strconv.Itoa(packed)
	if err := w.WriteHeader(&tar.Header{Name: endName, Mode: 0o600, Size: int64(len(end))}); err != nil {
		return err
	}
	if _, err := io.WriteString(w, end); err != nil {
		return err
	}
	return w.Close()
}

func packOne(w *tar.Writer, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if err := w.WriteHeader(&tar.Header{Name: filepath.Base(path), Mode: 0o600, Size: info.Size(), ModTime: info.ModTime()}); err != nil {
		return err
	}
	_, err = io.CopyN(w, f, info.Size())
	return err
}

// readPictures goes through a packed file and refuses everything that is not a
// picture. each may be nil, then it is only a check.
func readPictures(in io.Reader, each func(name string, r io.Reader) error) error {
	r, found := tar.NewReader(in), 0
	for {
		h, err := r.Next()
		if err == nil && h.Name == endName {
			end, err := io.ReadAll(io.LimitReader(r, 20))
			if err == nil && string(end) == strconv.Itoa(found) {
				return nil
			}
			return errors.New("die Bilder in der Sicherung sind nicht vollständig")
		}
		if err != nil {
			return fmt.Errorf("die Bilder in der Sicherung sind nicht lesbar: %w", err)
		}
		if h.Typeflag != tar.TypeReg || !pictureName.MatchString(h.Name) || h.Size > maxPicture {
			return fmt.Errorf("unerwarteter Eintrag bei den Bildern: %q", h.Name)
		}
		if each == nil {
			_, err = io.Copy(io.Discard, r)
		} else {
			err = each(h.Name, r)
		}
		if err != nil {
			return err
		}
		found++
	}
}

func checkPictures(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return readPictures(f, nil)
}

// unpackPictures replaces the folder as a whole. The old one stays beside it.
func unpackPictures(dir string, in io.Reader) error {
	work, err := os.MkdirTemp(filepath.Dir(dir), "bilder-neu-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work) // gone after the rename
	err = readPictures(in, func(name string, r io.Reader) error {
		f, err := os.OpenFile(filepath.Join(work, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, r)
		return errors.Join(err, f.Sync(), f.Close())
	})
	if err != nil {
		return err
	}
	aside := dir + ".vor-" + time.Now().Format("2006-01-02_15-04-05.000000")
	if err := os.Rename(dir, aside); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(work, dir); err != nil {
		return errors.Join(err, os.Rename(aside, dir))
	}
	return nil
}

// stateAside reads an older database from the input and moves the pictures away
// that it does not know. Older versions of this program would delete them.
func stateAside(_ context.Context, _ []string) error {
	if os.Getuid() == 0 {
		return errors.New("nur für den Rückweg")
	}
	f, err := os.CreateTemp(dataDir(), "alt-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := io.Copy(f, os.Stdin); err != nil {
		return errors.Join(err, f.Close())
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := store.Check(f.Name()); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+f.Name()+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	return api.SetAside(db, filepath.Join(dataDir(), pictureDir))
}
