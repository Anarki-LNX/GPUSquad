package projects

// The workspace around the projects: who we work for, rules, roles, templates.
// Every agent is given these texts first, so that any of them can be replaced.

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"kiserver/internal/core"
)

//go:embed all:vorlage
var templates embed.FS

const (
	projectDir = "05_Projekte"
	workDir    = "Arbeit"
	history    = "VERLAUF.md" // only the server writes it
	maxStand   = 6000         // about one page
	maxFile    = 50 << 20
)

// akte are the four files that describe a project.
var akte = []string{"START.md", "STAND.md", "ENTSCHEIDUNGEN.md", history}

// ErrChanged means that somebody else has changed a text in the meantime.
var ErrChanged = errors.New("text_changed")

// shared lists the texts that belong to no project, in reading order.
func shared() []string {
	var list []string
	fs.WalkDir(templates, "vorlage", func(p string, d fs.DirEntry, err error) error { // embedded, cannot fail
		if err == nil && !d.IsDir() {
			list = append(list, strings.TrimPrefix(p, "vorlage/"))
		}
		return nil
	})
	slices.SortFunc(list, func(a, b string) int {
		first := func(p string) bool { return p == "START.md" }
		if first(a) != first(b) {
			if first(a) {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	return list
}

// prepare creates the workspace when it is used for the first time. A text that
// is already there stays as it is. Call it locked.
func (s *Store) prepare(ctx context.Context) error {
	if info, err := os.Lstat(filepath.Join(s.Dir, ".git")); err == nil && info.IsDir() {
		return nil
	}
	if err := os.MkdirAll(filepath.Join(s.Dir, projectDir), 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		return err
	}
	defer root.Close()
	files := map[string][]byte{".gitignore": []byte("/" + projectDir + "/*/" + workDir + "/\n")}
	for _, p := range shared() {
		if files[p], err = templates.ReadFile(path.Join("vorlage", p)); err != nil {
			return err
		}
	}
	for p, text := range files {
		if _, err := root.Lstat(p); err == nil {
			continue
		}
		if err := errors.Join(root.MkdirAll(filepath.Dir(p), 0o700), root.WriteFile(p, text, 0o600)); err != nil {
			return err
		}
	}
	if _, err := git(ctx, s.Dir, nil, "init", "--quiet", "--initial-branch=main", "--template="); err != nil {
		return err
	}
	_, err = commit(ctx, s.Dir, "Arbeitsbereich angelegt", "", "")
	return err
}

// Text is a readable file.
type Text struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

// Shared returns all texts that belong to no project.
func (s *Store) Shared(ctx context.Context) ([]Text, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.prepare(ctx); err != nil {
		return nil, err
	}
	list := []Text{}
	for _, p := range shared() {
		if text, err := readInside(s.Dir, p); err == nil { // a removed one is simply missing
			list = append(list, Text{p, text})
		}
	}
	return list, nil
}

// SetShared changes a text that belongs to no project. before is what the
// person has seen; when it is no longer true, nothing is overwritten.
func (s *Store) SetShared(ctx context.Context, p, text, before, who string) error {
	if !slices.Contains(shared(), p) {
		return core.ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := replace(s.Dir, p, text, before); err != nil {
		return err
	}
	_, err := commit(ctx, s.Dir, p+" geändert", who, who, p)
	return err
}

func replace(dir, p, text, before string) error {
	if len(text) > maxText {
		return core.ErrBadRequest
	}
	if now, err := readInside(dir, p); err == nil && now != before || err != nil && before != "" {
		return ErrChanged
	}
	return writeInside(dir, p, text)
}

// writeInside writes next to the file and renames, so that no reader ever sees half of it.
func writeInside(dir, p, text string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	p = filepath.Clean("./" + p)
	if linked(root, p) {
		return core.ErrBadRequest
	}
	if err := root.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if info, err := root.Lstat(p); err == nil && !info.Mode().IsRegular() {
		return core.ErrBadRequest
	}
	if err := root.Remove(p + ".neu~"); err != nil && !errors.Is(err, os.ErrNotExist) { // left over, or put there as a link
		return err
	}
	f, err := root.OpenFile(p+".neu~", os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return root.Rename(p+".neu~", p)
}

// linked says whether a part of the path is a link. It could lead from the
// folder of the work to the protected texts of the project.
func linked(root *os.Root, p string) bool {
	for at := p; at != "." && at != "/"; at = filepath.Dir(at) {
		if info, err := root.Lstat(at); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return true
		}
	}
	return false
}

// SetText changes a file of a project by hand and records exactly this file.
func (s *Store) SetText(ctx context.Context, id, p, text, before, who string) error {
	dir, err := s.Path(id)
	if err != nil {
		return err
	}
	p, ok := place(p)
	if !ok || p == "" || p == workDir || inGit(p) || p == history {
		return core.ErrBadRequest
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := replace(dir, p, text, before); err != nil {
		return err
	}
	return s.keep(ctx, id, p, p+" geändert", who)
}

// keep records one file and notes it in the history.
func (s *Store) keep(ctx context.Context, id, p, summary, who string) error {
	repo, spec := s.Dir, path.Join(projectDir, id, p)
	if inner, ok := strings.CutPrefix(p, workDir+"/"); ok {
		repo, spec = filepath.Join(s.Dir, projectDir, id, workDir), inner
	}
	rev, err := commit(ctx, repo, summary, who, who, spec)
	if err != nil || rev == "" {
		return err
	}
	return s.note(ctx, id, summary, who, who, rev)
}

// note adds a line to the history of a project. The person does not have to
// think of it and an agent cannot forget it.
func (s *Store) note(ctx context.Context, id, summary, who, by, rev string) error {
	dir := filepath.Join(s.Dir, projectDir, id)
	text, err := readInside(dir, history)
	if err != nil {
		text = "# Verlauf\n\n| Datum | Was | Gewünscht | Gemacht | Beleg |\n|---|---|---|---|---|\n"
	}
	cell := func(v string) string {
		v = strings.ReplaceAll(strings.Join(strings.Fields(v), " "), "|", "/")
		if v == "" {
			return "unbekannt"
		}
		return v
	}
	row := "| " + time.Now().Format("02.01.2006 15:04") + " | " + cell(summary) + " | " + cell(who) + " | " + cell(by) + " | " + rev[:min(len(rev), 8)] + " |\n"
	const ruler = "|---|---|---|---|---|\n"
	if head, rest, ok := strings.Cut(text, ruler); ok {
		text = head + ruler + row + rest
	} else {
		text += "\n| Datum | Was | Gewünscht | Gemacht | Beleg |\n" + ruler + row
	}
	if len(text) > maxText { // a whole megabyte of history: the oldest lines are still in Git
		text = strings.ToValidUTF8(text[:maxText], "")
	}
	if err := writeInside(dir, history, text); err != nil {
		return err
	}
	_, err = commit(ctx, s.Dir, "Verlauf", "", "", path.Join(projectDir, id, history))
	return err
}

var (
	statusLine = regexp.MustCompile(`(?m)^\*\*Status:\*\*[^\n]*$`)
	goalLine   = regexp.MustCompile(`(?m)^\*\*Was ist das\?\*\*[ \t]*([^\n]*)$`)
	shortLine  = regexp.MustCompile(`(?m)^\*\*Kurz:\*\*[ \t]*([^\n]*)$`)
	roleName   = regexp.MustCompile(`^[A-Z]+$`)
	states     = []string{"aktiv", "läuft", "ruht"}
)

// SetStatus says whether a project is being worked on, runs or rests.
func (s *Store) SetStatus(ctx context.Context, id, status, who string) error {
	dir, err := s.Path(id)
	if err != nil {
		return err
	}
	if !slices.Contains(states, status) {
		return core.ErrBadRequest
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	text, err := readInside(dir, "START.md")
	if err != nil {
		return err
	}
	line := "**Status:** " + status
	if statusLine.MatchString(text) {
		text = statusLine.ReplaceAllLiteralString(text, line)
	} else {
		title, rest, _ := strings.Cut(text, "\n")
		text = title + "\n\n" + line + "\n" + rest
	}
	if err := writeInside(dir, "START.md", text); err != nil {
		return err
	}
	return s.keep(ctx, id, "START.md", "Status: "+status, who)
}

// Context puts together what an agent has to know before the first step. It is
// all the agent gets: whatever is missing here, is missing in the files.
func (s *Store) Context(id, role string) (string, error) {
	dir, err := s.Path(id)
	if err != nil {
		return "", err
	}
	if !roleName.MatchString(role) {
		return "", core.ErrBadRequest
	}
	var b strings.Builder
	add := func(base, p string, limit int) {
		text, err := readInside(base, p)
		if err != nil {
			return
		}
		if len(text) > limit {
			text = strings.ToValidUTF8(text[:limit], "") + "\n[gekürzt, der Rest steht in der Datei]"
		}
		b.WriteString("\n<datei name=\"" + p + "\">\n" + strings.TrimSpace(text) + "\n</datei>\n")
	}
	for _, p := range []string{"01_Person/UEBER-MICH.md", "02_Arbeitsweise/REGELN.md", "02_Arbeitsweise/FREIGABEN.md", "03_Rollen/" + role + ".md", "03_Rollen/UEBERGABE.md"} {
		add(s.Dir, p, 12_000)
	}
	add(dir, "START.md", 12_000)
	add(dir, "STAND.md", 12_000)
	add(dir, "ENTSCHEIDUNGEN.md", 12_000)
	add(dir, history, 3_000)
	return b.String(), nil
}

// Raw returns a file of a project for downloading.
func (s *Store) Raw(id, p string) ([]byte, error) {
	dir, err := s.Path(id)
	if err != nil {
		return nil, err
	}
	if inGit(p) {
		return nil, core.ErrNotFound
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.OpenFile(filepath.Clean("./"+p), os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, core.ErrNotFound
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, core.ErrNotFound
	}
	if info.Size() > maxFile {
		return nil, core.ErrBadRequest
	}
	var b bytes.Buffer
	_, err = io.Copy(&b, io.LimitReader(f, maxFile))
	return b.Bytes(), err
}

// Read returns a file of a project as text. Binary files are refused.
func (s *Store) Read(id, p string) (Text, error) {
	b, err := s.Raw(id, p)
	if err != nil {
		return Text{}, err
	}
	if len(b) > maxText || bytes.IndexByte(b, 0) >= 0 {
		return Text{}, core.ErrBadRequest
	}
	return Text{p, strings.ToValidUTF8(string(b), "�")}, nil
}

// place says where a path of an agent or a person belongs: the four files stay
// at the top, everything else is work. false means that it leads outside.
func place(p string) (string, bool) {
	if rest, ok := strings.CutPrefix(p, "/projekt"); ok && (rest == "" || rest[0] == '/') {
		p = rest
	}
	p = filepath.Clean("./" + p)
	if p == "." {
		return "", true
	}
	if first, _, _ := strings.Cut(p, "/"); first == workDir || slices.Contains(akte, p) {
		return p, true
	}
	p = filepath.Join(workDir, p)
	return p, strings.HasPrefix(p, workDir+"/")
}
