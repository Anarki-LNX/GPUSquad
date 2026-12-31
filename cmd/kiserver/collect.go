package main

// Collecting the files of a module in one folder, before root sets it up. This
// runs under the account of the person: it takes what is already there and
// loads the rest from the addresses in the description.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"kiserver/internal/module"
)

var errOtherFile = errors.New("es ist eine andere Datei als erwartet")

// loader only follows to addresses that are encrypted too.
var loader = &http.Client{CheckRedirect: func(r *http.Request, before []*http.Request) error {
	if r.URL.Scheme != "https" || len(before) > 5 {
		return errors.New("die Adresse führt woanders hin")
	}
	return nil
}}

// collect fills the folder to. There may be several folders where files already lie.
func collect(ctx context.Context, m module.Manifest, to string, there []string) error {
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	for _, f := range m.Files {
		if check(filepath.Join(to, f.Name), f) == nil {
			fmt.Printf("schon da     %s\n", f.Name)
			continue
		}
		found := false
		for _, dir := range there {
			if source := filepath.Join(dir, f.Name); check(source, f) == nil {
				in, err := os.Open(source)
				if err != nil {
					return err
				}
				err = keep(in, filepath.Join(to, f.Name), f)
				in.Close()
				if err != nil {
					return fmt.Errorf("%s: %w", f.Name, err)
				}
				fmt.Printf("übernommen   %s aus %s\n", f.Name, dir)
				found = true
				break
			}
		}
		if found {
			continue
		}
		fmt.Printf("lade         %s, %d MB\n", f.Name, f.Bytes/1_000_000)
		if err := fetch(ctx, filepath.Join(to, f.Name), f); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	fmt.Printf("Alles da, alle Prüfsummen stimmen. Weiter mit: sudo kiserver modul einrichten %s %s\n", m.ID, to)
	return nil
}

// check says whether path is exactly this file.
func check(path string, f module.File) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	if s, err := in.Stat(); err != nil || !s.Mode().IsRegular() || s.Size() != f.Bytes {
		return errOtherFile
	}
	return copyChecked(io.Discard, in, f)
}

func copyChecked(out io.Writer, in io.Reader, f module.File) error {
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, sum), io.LimitReader(in, f.Bytes+1))
	if err != nil {
		return err
	}
	if n != f.Bytes || hex.EncodeToString(sum.Sum(nil)) != f.SHA256 {
		return errOtherFile
	}
	return nil
}

// keep writes beside the place first, so that half a file never has its name.
func keep(in io.Reader, path string, f module.File) error {
	out, err := os.CreateTemp(filepath.Dir(path), "."+f.Name+"-")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name()) // gone after the rename
	if err := errors.Join(copyChecked(out, in, f), out.Chmod(0o644), out.Close()); err != nil {
		return err
	}
	return os.Rename(out.Name(), path)
}

func fetch(ctx context.Context, path string, f module.File) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Hour)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, "GET", f.Source, nil)
	if err != nil {
		return err
	}
	res, err := loader.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("die Quelle antwortet mit %s", res.Status)
	}
	return keep(res.Body, path, f)
}
