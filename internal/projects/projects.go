// Package projects manages project folders with their history. It runs inside
// the service of a person, under their own Linux account, never in the server:
// a Git folder can contain programs that Git starts.
package projects

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"kiserver/internal/core"
)

// ErrConflict means that a change cannot be undone because later ones build on it.
var ErrConflict = errors.New("undo_conflict")

// Trailers say who wanted a change and who made it. A person with a terminal
// could write them by hand as well, so they are information, not proof.
const (
	wantedBy = "Wanted-By"
	madeBy   = "Made-By"
)

const maxText = 1 << 20

// Project is one folder.
type Project struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Goal      string `json:"goal"`
	Status    string `json:"status"`
	Short     string `json:"short"` // one sentence about today
	Long      bool   `json:"long"`  // STAND is longer than one page
	UpdatedAt int64  `json:"updatedAt"`
}

// File is an entry of a folder.
type File struct {
	Name string `json:"name"`
	Dir  bool   `json:"dir"`
	Size int64  `json:"size"`
}

// Change is one step of the timeline. Who and By are nil when unknown.
type Change struct {
	Commit  string   `json:"commit"`
	At      int64    `json:"at"`
	Who     *string  `json:"who"`
	By      *string  `json:"by"`
	Summary string   `json:"summary"`
	Files   []string `json:"files"`
	Akte    bool     `json:"akte"` // a change of the four files, not of the work
}

// Store is the workspace of a person, see workspace.go.
type Store struct {
	Dir string
	mu  sync.Mutex // one change at a time
}

var (
	validID  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,59}$`)
	notInID  = regexp.MustCompile(`[^a-z0-9]+`)
	validRev = regexp.MustCompile(`^[0-9a-f]{7,64}$`)
)

func slug(name string) string {
	s := strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss").Replace(strings.ToLower(name))
	s = strings.Trim(notInID.ReplaceAllString(s, "-"), "-")
	return strings.Trim(s[:min(len(s), 50)], "-")
}

// Path returns the folder of a project.
func (s *Store) Path(id string) (string, error) {
	if !validID.MatchString(id) {
		return "", core.ErrNotFound
	}
	p := filepath.Join(s.Dir, projectDir, id)
	for _, d := range []string{p, filepath.Join(p, workDir), filepath.Join(p, workDir, ".git")} {
		if info, err := os.Lstat(d); err != nil || !info.IsDir() {
			return "", core.ErrNotFound
		}
	}
	return p, nil
}

// git runs Git in a closed box without network. A project can contain nested
// repositories whose settings start programs; whatever starts there sees only
// this project. Hooks and settings of the user are switched off as well.
func git(ctx context.Context, dir string, in io.Reader, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	c, err := boxed(ctx, []string{"--bind", dir, "/projekt", "--chdir", "/projekt"}, true, false, append([]string{"/usr/bin/git", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "protocol.allow=never", "-c", "commit.gpgSign=false", "-c", "gc.auto=0", "-c", "core.quotePath=false"}, args...))
	if err != nil {
		return "", err
	}
	c.Stdin = in
	var out, problem bytes.Buffer
	c.Stdout, c.Stderr = &out, &problem
	if err := c.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(problem.String()))
	}
	return out.String(), nil
}

// List returns all projects, the last changed first.
func (s *Store) List(ctx context.Context) ([]Project, error) {
	list := []Project{}
	entries, err := os.ReadDir(filepath.Join(s.Dir, projectDir))
	if errors.Is(err, fs.ErrNotExist) {
		return list, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if p, err := s.describe(ctx, e.Name()); err == nil { // other folders are not projects
			list = append(list, p)
		}
	}
	slices.SortFunc(list, func(a, b Project) int { return cmp.Or(cmp.Compare(b.UpdatedAt, a.UpdatedAt), cmp.Compare(a.ID, b.ID)) })
	return list, nil
}

func (s *Store) describe(ctx context.Context, id string) (Project, error) {
	dir, err := s.Path(id)
	if err != nil {
		return Project{}, err
	}
	p := Project{ID: id, Name: id, Status: states[0]}
	if text, err := readInside(dir, "START.md"); err == nil {
		title, _, _ := strings.Cut(text, "\n")
		p.Name = cmp.Or(strings.TrimSpace(strings.TrimPrefix(title, "#")), id)
		if m := goalLine.FindStringSubmatch(text); m != nil {
			p.Goal = strings.TrimSpace(m[1])
		}
		status := strings.TrimSpace(strings.TrimPrefix(statusLine.FindString(text), "**Status:**"))
		if slices.Contains(states, status) {
			p.Status = status
		}
	}
	if text, err := readInside(dir, "STAND.md"); err == nil {
		if m := shortLine.FindStringSubmatch(text); m != nil {
			p.Short = strings.TrimSpace(m[1])
		}
		p.Long = len(text) > maxStand
	}
	at, err := git(ctx, s.Dir, nil, "log", "-1", "--format=%ct", "--", path.Join(projectDir, id))
	if err != nil {
		return Project{}, err
	}
	p.UpdatedAt, _ = strconv.ParseInt(strings.TrimSpace(at), 10, 64) // Git writes a number
	return p, nil
}

// Create makes a folder with the four files and an empty place for the work.
func (s *Store) Create(ctx context.Context, name, goal, who string) (Project, error) {
	name = strings.Join(strings.Fields(name), " ")
	goal = strings.Join(strings.Fields(goal), " ")
	id := slug(name)
	if id == "" || len(name) > 100 || len(goal) > 10_000 {
		return Project{}, core.ErrBadRequest
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.prepare(ctx); err != nil {
		return Project{}, err
	}
	dir := filepath.Join(s.Dir, projectDir, id)
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return Project{}, err
	}
	if err := os.Mkdir(dir, 0o700); errors.Is(err, fs.ErrExist) {
		return Project{}, core.ErrNameTaken
	} else if err != nil {
		return Project{}, err
	}
	if err := os.Mkdir(filepath.Join(dir, workDir), 0o700); err != nil {
		return Project{}, err
	}
	for _, f := range akte {
		// The person may have adapted the template.
		text, err := readInside(s.Dir, "06_Vorlagen/Projekt/"+f)
		if err != nil {
			b, _ := templates.ReadFile("vorlage/06_Vorlagen/Projekt/" + f) // embedded, cannot fail
			text = string(b)
		}
		text = strings.NewReplacer("{{NAME}}", name, "{{ZIEL}}", cmp.Or(goal, "Noch nicht beschrieben.")).Replace(text)
		if err := writeInside(dir, f, text); err != nil {
			return Project{}, err
		}
	}
	if _, err := git(ctx, filepath.Join(dir, workDir), nil, "init", "--quiet", "--initial-branch=main", "--template="); err != nil {
		return Project{}, err
	}
	rev, err := commit(ctx, s.Dir, created, who, who, path.Join(projectDir, id))
	if err != nil {
		return Project{}, err
	}
	if err := s.note(ctx, id, created, who, who, rev); err != nil {
		return Project{}, err
	}
	return s.describe(ctx, id)
}

const created = "Projekt angelegt"

// commit records what has changed, all of it or only the given paths; "" means
// that nothing has.
func commit(ctx context.Context, dir, summary, who, by string, only ...string) (string, error) {
	if len(only) == 0 {
		only = []string{"."}
	}
	if _, err := git(ctx, dir, nil, append([]string{"add", "--all", "--"}, only...)...); err != nil {
		return "", err
	}
	if state, err := git(ctx, dir, nil, "diff", "--cached", "--name-only", "--ignore-submodules=dirty"); err != nil || state == "" {
		return "", err
	}
	clean := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	message := clean(summary) + "\n"
	if who != "" {
		message += "\n" + wantedBy + ": " + clean(who)
	}
	if by != "" {
		message += "\n" + madeBy + ": " + clean(by)
	}
	if _, err := git(ctx, dir, strings.NewReader(message+"\n"), "commit", "--quiet", "--file=-", "--cleanup=verbatim"); err != nil {
		return "", err
	}
	rev, err := git(ctx, dir, nil, "rev-parse", "HEAD")
	return strings.TrimSpace(rev), err
}

// Commit records all changes in a project. Empty who or by mean unknown.
func (s *Store) Commit(ctx context.Context, id, summary, who, by string) (string, error) {
	dir, err := s.Path(id)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	work, err := commit(ctx, filepath.Join(dir, workDir), summary, who, by)
	if err != nil {
		return "", err
	}
	texts, err := commit(ctx, s.Dir, summary, who, by, path.Join(projectDir, id), except(id))
	if err != nil {
		return "", err
	}
	rev := cmp.Or(work, texts)
	if rev == "" {
		return "", nil
	}
	return rev, s.note(ctx, id, summary, who, by, rev)
}

// except leaves out the history, which the server writes itself.
func except(id string) string { return ":(exclude)" + path.Join(projectDir, id, history) }

const unknownOrigin = "Änderungen ohne bekannte Herkunft"

// Timeline returns the last 200 changes of work and texts. Changes nobody has
// recorded yet, for example from a terminal, are recorded first with unknown
// origin, but not while an agent is busy: they are its own.
func (s *Store) Timeline(ctx context.Context, id string, busy bool) ([]Change, error) {
	if !busy {
		if _, err := s.Commit(ctx, id, unknownOrigin, "", ""); err != nil {
			return nil, err
		}
	}
	dir, err := s.Path(id)
	if err != nil {
		return nil, err
	}
	list, err := changes(ctx, s.Dir, path.Join(projectDir, id), except(id))
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].Akte = true
		for k, f := range list[i].Files {
			list[i].Files[k] = strings.TrimPrefix(f, path.Join(projectDir, id)+"/")
		}
	}
	work := filepath.Join(dir, workDir)
	if _, err := git(ctx, work, nil, "rev-parse", "--quiet", "--verify", "HEAD"); err == nil { // else there is no work yet
		more, err := changes(ctx, work, ".")
		if err != nil {
			return nil, err
		}
		list = append(more, list...)
	}
	slices.SortStableFunc(list, func(a, b Change) int { return cmp.Compare(b.At, a.At) })
	return list[:min(len(list), 200)], nil
}

func changes(ctx context.Context, dir string, only ...string) ([]Change, error) {
	const start, field = "\x1e", "\x1f"
	out, err := git(ctx, dir, nil, append([]string{"log", "-200", "--name-only", "--no-renames", "--format=" + start + strings.Join([]string{"%H", "%ct", "%(trailers:key=" + wantedBy + ",valueonly,separator=%x2C)", "%(trailers:key=" + madeBy + ",valueonly,separator=%x2C)", "%s"}, field) + field, "--"}, only...)...)
	if err != nil {
		return nil, err
	}
	list := []Change{}
	for _, entry := range strings.Split(out, start)[1:] {
		f := strings.SplitN(entry, field, 6)
		if len(f) != 6 {
			continue
		}
		c := Change{Commit: f[0], Summary: f[4], Files: []string{}}
		c.At, _ = strconv.ParseInt(f[1], 10, 64) // Git writes a number
		if f[2] != "" {
			c.Who = &f[2]
		}
		if f[3] != "" {
			c.By = &f[3]
		}
		for line := range strings.Lines(f[5]) {
			if line = strings.TrimSpace(line); line != "" {
				c.Files = append(c.Files, line)
			}
		}
		list = append(list, c)
	}
	return list, nil
}

// where finds the repository of a change: the work, or the texts if the change
// belongs to this project.
func (s *Store) where(ctx context.Context, id, rev string) (dir string, only []string, err error) {
	p, err := s.Path(id)
	if err != nil {
		return "", nil, err
	}
	if !validRev.MatchString(rev) {
		return "", nil, core.ErrNotFound
	}
	work := filepath.Join(p, workDir)
	if _, err := git(ctx, work, nil, "cat-file", "-e", rev+"^{commit}"); err == nil {
		return work, []string{"."}, nil
	}
	names, err := git(ctx, s.Dir, nil, "show", "--name-only", "--format=", rev, "--")
	if err != nil || strings.TrimSpace(names) == "" {
		return "", nil, core.ErrNotFound
	}
	for name := range strings.Lines(names) {
		if !strings.HasPrefix(name, path.Join(projectDir, id)+"/") {
			return "", nil, core.ErrNotFound
		}
	}
	return s.Dir, []string{path.Join(projectDir, id), except(id)}, nil
}

// Diff returns one change as text.
func (s *Store) Diff(ctx context.Context, id, rev string) (string, error) {
	dir, only, err := s.where(ctx, id, rev)
	if err != nil {
		return "", err
	}
	out, err := git(ctx, dir, nil, append([]string{"show", "--no-ext-diff", "--no-textconv", "--no-color", "--format=", rev, "--"}, only...)...)
	if err != nil {
		return "", core.ErrNotFound
	}
	if len(out) > maxText {
		out = strings.ToValidUTF8(out[:maxText], "") + "\n…"
	}
	return out, nil
}

// Undo takes back one change as a new step; the history stays complete.
func (s *Store) Undo(ctx context.Context, id, rev, who string) error {
	dir, only, err := s.where(ctx, id, rev)
	if err != nil {
		return err
	}
	if _, err := s.Commit(ctx, id, unknownOrigin, "", ""); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	summary, err := git(ctx, dir, nil, "show", "--no-patch", "--format=%s", rev, "--")
	if err != nil {
		return core.ErrNotFound
	}
	if dir == s.Dir && strings.TrimSpace(summary) == created {
		return ErrConflict // a project cannot exist without its four files
	}
	if _, err := git(ctx, dir, nil, "revert", "--no-commit", rev); err != nil {
		if _, abort := git(ctx, dir, nil, "revert", "--abort"); abort != nil {
			return errors.Join(err, abort)
		}
		return ErrConflict
	}
	summary = "Rückgängig: " + strings.TrimSpace(summary)
	done, err := commit(ctx, dir, summary, who, who, only...)
	if _, quit := git(ctx, dir, nil, "revert", "--quit"); quit != nil {
		err = errors.Join(err, quit)
	}
	if err != nil {
		return err
	}
	if done == "" {
		return ErrConflict // it was already undone
	}
	return s.note(ctx, id, summary, who, who, done)
}

// Files lists a folder inside a project.
func (s *Store) Files(id, folder string) ([]File, error) {
	dir, err := s.Path(id)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir) // links and ../ cannot lead outside
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(filepath.Clean("./" + folder))
	if err != nil {
		return nil, core.ErrNotFound
	}
	defer f.Close()
	entries, err := f.ReadDir(2000)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, core.ErrNotFound
	}
	list := []File{}
	for _, e := range entries {
		if e.Name() == ".git" {
			continue
		}
		file := File{Name: e.Name(), Dir: e.IsDir()}
		if info, err := e.Info(); err == nil && !file.Dir {
			file.Size = info.Size()
		}
		list = append(list, file)
	}
	slices.SortFunc(list, func(a, b File) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return list, nil
}

func readInside(dir, name string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	// Without waiting: a pipe with the name of a file would block forever.
	f, err := root.OpenFile(filepath.Clean("./"+name), os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return "", core.ErrNotFound
	}
	b, err := io.ReadAll(io.LimitReader(f, maxText))
	return strings.ToValidUTF8(string(b), "�"), err
}
