// The one command for building and checking everything: go run ./tools/check
// It stops with an error as soon as one of the rules of the project is broken.
package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// maxStartBytes is the limit for the compressed program part that the first
// page needs. Terminal, charts, docking and command search are loaded later.
const maxStartBytes = 200_000

// allowed lists the licences that may be used without asking.
var allowed = []string{"MIT", "ISC", "BSD-2-Clause", "BSD-3-Clause", "Apache-2.0", "OFL-1.1", "0BSD", "MPL-2.0", "BlueOak-1.0.0", "CC0-1.0"}

type step struct {
	name string
	run  func() (string, error)
}

func main() {
	if _, err := os.Stat("go.mod"); err != nil {
		fmt.Println("Bitte im Hauptordner des Projekts starten.")
		os.Exit(1)
	}
	if _, err := os.Stat("web/node_modules"); err != nil {
		parallel(step{"Bausteine laden", command("web", "npm", "ci", "--no-audit", "--no-fund")})
	}
	parallel(
		step{"Go-Format", goFormat},
		step{"Go-Prüfung", command(".", "go", "vet", "./...")},
		step{"Go-Tests", command(".", "go", "test", "-race", "./...")},
		step{"TypeScript", command("web", "npm", "run", "-s", "typecheck")},
		step{"Oberflächen-Tests", command("web", "npm", "run", "-s", "test")},
		step{"Verweise in der Doku", links},
		step{"Lizenzen", licences},
		step{"README je Quellordner", readmes},
		step{"Texte für alle Fehler", texts},
	)
	parallel(step{"Oberfläche bauen", command("web", "npm", "run", "-s", "build")})
	parallel(step{"Startpaket", startSize}, step{"Programme bauen", command(".", "go", "build", "-o", "bin/", "./cmd/...")})
	fmt.Println("\nAlles in Ordnung. Starten mit: ./bin/kiserver -simulate five")
}

// parallel runs independent steps at the same time and ends on any failure.
func parallel(steps ...step) {
	var wg sync.WaitGroup
	var mu sync.Mutex
	failed := false
	for _, s := range steps {
		wg.Go(func() {
			start := time.Now()
			info, err := s.run()
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed = true
				fmt.Printf("FEHLER  %s\n%s\n%v\n", s.name, info, err)
				return
			}
			if strings.Contains(info, "\n") {
				info = ""
			}
			fmt.Printf("ok      %-24s %5.1f s  %s\n", s.name, time.Since(start).Seconds(), info)
		})
	}
	wg.Wait()
	if failed {
		os.Exit(1)
	}
}

func command(dir, name string, args ...string) func() (string, error) {
	return func() (string, error) {
		c := exec.Command(name, args...)
		c.Dir = dir
		out, err := c.CombinedOutput()
		return strings.TrimSpace(string(out)) + "\n", err
	}
}

func goFormat() (string, error) {
	out, err := exec.Command("gofmt", "-l", "cmd", "internal", "tools", "web/embed.go").Output()
	if err == nil && len(out) > 0 {
		err = fmt.Errorf("nicht formatiert:\n%s", out)
	}
	return "", err
}

var link = regexp.MustCompile(`\]\(([^)#\s]+)(?:#[^)]*)?\)`)

// links finds references in the documentation that point to missing files.
func links() (string, error) {
	var dead []string
	count := 0
	err := walk(func(path string) error {
		if filepath.Ext(path) != ".md" {
			return nil
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range link.FindAllStringSubmatch(string(text), -1) {
			if strings.Contains(m[1], "://") || strings.HasPrefix(m[1], "mailto:") {
				continue
			}
			count++
			if _, err := os.Stat(filepath.Join(filepath.Dir(path), m[1])); err != nil {
				dead = append(dead, path+" → "+m[1])
			}
		}
		return nil
	})
	if err == nil && len(dead) > 0 {
		err = fmt.Errorf("tote Verweise:\n%s", strings.Join(dead, "\n"))
	}
	return fmt.Sprintf("%d Verweise", count), err
}

// licences checks every installed package and that all direct ones are documented.
func licences() (string, error) {
	doc, err := os.ReadFile("docs/ABHAENGIGKEITEN.md")
	if err != nil {
		return "", err
	}
	var lock struct {
		Packages map[string]struct {
			License         string            `json:"license"`
			Dependencies    map[string]string `json:"dependencies"`
			DevDependencies map[string]string `json:"devDependencies"`
		} `json:"packages"`
	}
	raw, err := os.ReadFile("web/package-lock.json")
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(raw, &lock); err != nil {
		return "", err
	}
	var bad []string
	for path, p := range lock.Packages {
		if path == "" {
			for _, deps := range []map[string]string{p.Dependencies, p.DevDependencies} {
				for name, version := range deps {
					if !strings.Contains(string(doc), "| `"+name+"` | "+version+" |") {
						bad = append(bad, name+" "+version+" fehlt in docs/ABHAENGIGKEITEN.md")
					}
				}
			}
			continue
		}
		if !slices.Contains(allowed, p.License) {
			bad = append(bad, fmt.Sprintf("%s: Lizenz %q ist nicht freigegeben", path, p.License))
		}
	}
	mod, err := os.ReadFile("go.mod")
	if err != nil {
		return "", err
	}
	for _, m := range regexp.MustCompile(`(?m)^\t(\S+) (v\S+)$`).FindAllStringSubmatch(string(mod), -1) { // direct ones have no comment
		if !strings.Contains(string(doc), "| `"+m[1]+"` | "+m[2]+" |") {
			bad = append(bad, m[1]+" "+m[2]+" fehlt in docs/ABHAENGIGKEITEN.md")
		}
	}
	if len(bad) > 0 {
		slices.Sort(bad)
		return "", fmt.Errorf("%s", strings.Join(bad, "\n"))
	}
	return fmt.Sprintf("%d Pakete", len(lock.Packages)-1), nil
}

var (
	errorKey = regexp.MustCompile(`errors\.New\("([a-z]+(?:_[a-z]+)*)"\)`)
	logKey   = regexp.MustCompile(`(?:record\([a-zA-Z.{}]+, |Log\("", )"([a-z_]+)"`)
)

// texts makes sure that every error and every log entry has a text for people.
func texts() (string, error) {
	raw, err := os.ReadFile("web/src/locales/de.json")
	if err != nil {
		return "", err
	}
	var known map[string]string
	if err := json.Unmarshal(raw, &known); err != nil {
		return "", err
	}
	need := map[string]bool{"error.internal": true, "error.stopped": true}
	err = walk(func(path string) error {
		if filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range errorKey.FindAllStringSubmatch(string(text), -1) {
			need["error."+m[1]] = true
		}
		for _, m := range logKey.FindAllStringSubmatch(string(text), -1) {
			need["log."+m[1]] = true
		}
		return nil
	})
	var missing []string
	for key := range need {
		if known[key] == "" {
			missing = append(missing, key)
		}
	}
	if err == nil && len(missing) > 0 {
		slices.Sort(missing)
		err = fmt.Errorf("fehlen in de.json: %s", strings.Join(missing, ", "))
	}
	return fmt.Sprintf("%d Schlüssel", len(need)), err
}

// readmes makes sure that every source folder explains itself.
func readmes() (string, error) {
	var missing []string
	for _, pattern := range []string{"internal/*", "web/src/*", "cmd/*", "tools/*", "themes", "web"} {
		dirs, _ := filepath.Glob(pattern) // the patterns are constant and valid
		for _, d := range dirs {
			if info, err := os.Stat(d); err != nil || !info.IsDir() {
				continue
			}
			if _, err := os.Stat(filepath.Join(d, "README.md")); err != nil {
				missing = append(missing, d)
			}
		}
	}
	if len(missing) > 0 {
		return "", fmt.Errorf("README.md fehlt in: %s", strings.Join(missing, ", "))
	}
	return "", nil
}

// startSize adds up what the browser needs before the first picture.
func startSize() (string, error) {
	type chunk struct {
		File    string   `json:"file"`
		CSS     []string `json:"css"`
		Imports []string `json:"imports"`
		IsEntry bool     `json:"isEntry"`
	}
	raw, err := os.ReadFile("web/dist/.vite/manifest.json")
	if err != nil {
		return "", err
	}
	var manifest map[string]chunk
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return "", err
	}
	files := map[string]bool{}
	var add func(string)
	add = func(key string) {
		c := manifest[key]
		if files[c.File] {
			return
		}
		files[c.File] = true
		for _, css := range c.CSS {
			files[css] = true
		}
		for _, i := range c.Imports {
			add(i)
		}
	}
	for key, c := range manifest {
		if c.IsEntry {
			add(key)
		}
	}
	total := 0
	for f := range files {
		data, err := os.ReadFile(filepath.Join("web/dist", f))
		if err != nil {
			return "", err
		}
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		z.Write(data) // a bytes.Buffer cannot fail
		z.Close()
		total += b.Len()
	}
	info := fmt.Sprintf("%d kB von höchstens %d kB", total/1000, maxStartBytes/1000)
	if total == 0 || total > maxStartBytes {
		return "", fmt.Errorf("Startpaket: %s", info)
	}
	return info, nil
}

func walk(visit func(string) error) error {
	return filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); n == "node_modules" || n == ".git" || n == "dist" {
				return filepath.SkipDir
			}
			return nil
		}
		return visit(path)
	})
}
