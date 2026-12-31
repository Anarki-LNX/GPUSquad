// Builds the files of a release: go run ./tools/release -tag v0.1.0
// The same source gives the same files. Nothing is published here.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"debug/elf"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"kiserver/internal/brand"
)

const (
	folder = "bin/release"
	helper = "kartenhelfer"
)

func main() {
	tag := flag.String("tag", "", "Versions-Tag, muss zur Version im Programm passen")
	flag.Parse()
	if err := release(*tag); err != nil {
		fmt.Println("FEHLER ", err)
		os.Exit(1)
	}
}

type file struct {
	from, name string
	mode       int64
}

func release(tag string) error {
	if tag != "" && tag != "v"+brand.Version {
		return fmt.Errorf("der Tag %s passt nicht zur Version %s in internal/brand", tag, brand.Version)
	}
	page, err := os.ReadFile("web/dist/index.html")
	if err != nil {
		return fmt.Errorf("die Oberfläche fehlt, zuerst go run ./tools/check: %w", err)
	}
	if err := errors.Join(os.RemoveAll(folder), os.MkdirAll(folder+"/bau", 0o755)); err != nil {
		return err
	}
	out, err := exec.Command("git", "log", "-1", "--format=%ct").Output()
	if err != nil {
		return err
	}
	seconds, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return err
	}
	when := time.Unix(seconds, 0).UTC()

	licences := folder + "/bau/LIZENZEN.txt"
	if err := collectLicences(licences); err != nil {
		return err
	}
	scripts, err := filepath.Glob("cmd/" + helper + "/*.sh")
	if err != nil {
		return err
	}
	extra := map[string][]file{brand.Name: nil, helper: {{"cmd/" + helper + "/README.md", "README.md", 0o644}}}
	for _, s := range scripts {
		extra[helper] = append(extra[helper], file{s, filepath.Base(s), 0o755})
	}
	for _, name := range slices.Sorted(maps.Keys(extra)) {
		bin := folder + "/bau/" + name
		if err := build(name, bin); err != nil {
			return err
		}
		files := append([]file{{bin, name, 0o755}, {"LICENSE", "LICENSE", 0o644}, {licences, "LIZENZEN.txt", 0o644}}, extra[name]...)
		if err := pack(fmt.Sprintf("%s/%s-%s-linux-amd64.tar.gz", folder, name, brand.Version), when, files); err != nil {
			return err
		}
	}
	// The interface must be inside, a release runs without the source folder.
	program, err := os.ReadFile(folder + "/bau/" + brand.Name)
	if err != nil {
		return err
	}
	if !bytes.Contains(program, page) {
		return errors.New("die Oberfläche steckt nicht im Programm")
	}
	for from, name := range map[string]string{"install.sh": "install.sh", "installation/suche-einrichten.sh": "suche-einrichten.sh"} {
		text, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(folder, name), text, 0o755); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(folder + "/bau"); err != nil {
		return err
	}
	return checksums()
}

// build makes a program that needs no libraries of the system.
func build(name, target string) error {
	c := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", target, "./cmd/"+name)
	c.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH=amd64", "GOAMD64=v1")
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w\n%s", name, err, out)
	}
	f, err := elf.Open(target)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP {
			return fmt.Errorf("%s ist nicht statisch gebaut", name)
		}
	}
	return nil
}

func pack(target string, when time.Time, files []file) error {
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	defer out.Close()
	z, err := gzip.NewWriterLevel(out, gzip.BestCompression)
	if err != nil {
		return err
	}
	t := tar.NewWriter(z)
	for _, f := range files {
		data, err := os.ReadFile(f.from)
		if err != nil {
			return err
		}
		if err := t.WriteHeader(&tar.Header{Name: f.name, Mode: f.mode, Size: int64(len(data)), ModTime: when, Format: tar.FormatPAX}); err != nil {
			return err
		}
		if _, err := t.Write(data); err != nil {
			return err
		}
	}
	return errors.Join(t.Close(), z.Close(), out.Sync())
}

// checksums writes the list that install.sh compares with.
func checksums() error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	var list strings.Builder
	for _, e := range entries {
		f, err := os.Open(filepath.Join(folder, e.Name()))
		if err != nil {
			return err
		}
		sum := sha256.New()
		size, err := io.Copy(sum, f)
		f.Close()
		if err != nil {
			return err
		}
		fmt.Fprintf(&list, "%x  %s\n", sum.Sum(nil), e.Name())
		fmt.Printf("%6.1f MB  %s\n", float64(size)/1e6, e.Name())
	}
	return os.WriteFile(filepath.Join(folder, "SHA256SUMS"), []byte(list.String()), 0o644)
}

// collectLicences writes the licence texts of everything that is part of the
// programs. Most of these licences ask for that.
func collectLicences(target string) error {
	dirs := map[string]string{} // name and version: folder
	c := exec.Command("go", "list", "-deps", "-f", "{{with .Module}}{{if .Version}}{{.Path}} {{.Version}}\t{{.Dir}}{{end}}{{end}}", "./cmd/...")
	c.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH=amd64")
	out, err := c.Output()
	if err != nil {
		return err
	}
	for line := range strings.Lines(string(out)) {
		if name, dir, ok := strings.Cut(strings.TrimSpace(line), "\t"); ok {
			dirs[name] = dir
			if strings.HasPrefix(name, "golang.org/x/sys ") {
				dirs["Go"] = dir // the same authors and text, some systems ship Go without it
			}
		}
	}
	var lock struct {
		Packages map[string]struct {
			Version string `json:"version"`
			Dev     bool   `json:"dev"`
		} `json:"packages"`
	}
	raw, err := os.ReadFile("web/package-lock.json")
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &lock); err != nil {
		return err
	}
	for path, p := range lock.Packages {
		if path != "" && !p.Dev {
			dirs[strings.TrimPrefix(path, "node_modules/")+" "+p.Version] = filepath.Join("web", path)
		}
	}
	var text strings.Builder
	text.WriteString("Bausteine in diesem Programm und ihre Lizenzen\n")
	for _, name := range slices.Sorted(maps.Keys(dirs)) {
		var found []string
		for _, pattern := range []string{"LICEN[SC]E*", "licen[sc]e*", "COPYING*", "NOTICE*"} {
			more, _ := filepath.Glob(filepath.Join(dirs[name], pattern)) // the patterns are valid
			found = append(found, more...)
		}
		if len(found) == 0 {
			return fmt.Errorf("%s hat keinen Lizenztext in %s", name, dirs[name])
		}
		fmt.Fprintf(&text, "\n======== %s\n", name)
		for _, f := range found {
			b, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			fmt.Fprintf(&text, "\n%s\n", bytes.TrimSpace(b))
		}
	}
	return os.WriteFile(target, []byte(text.String()), 0o644)
}
