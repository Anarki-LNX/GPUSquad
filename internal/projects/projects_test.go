// Tests the history and that an agent cannot get out of its project.
package projects

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"kiserver/internal/core"
)

func newProject(t *testing.T) (*Store, string) {
	t.Helper()
	s := &Store{Dir: filepath.Join(t.TempDir(), "p")}
	p, err := s.Create(t.Context(), "Mein Gerät: Übersicht", "Alles zeigen", "anna")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "mein-geraet-uebersicht" || p.Name != "Mein Gerät: Übersicht" || p.Goal != "Alles zeigen" {
		t.Fatalf("%+v", p)
	}
	return s, p.ID
}

func (s *Store) put(t *testing.T, id, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(s.Dir, projectDir, id, workDir, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTimelineAndUndo(t *testing.T) {
	s, id := newProject(t)
	s.put(t, id, "ä b.txt", "eins\n")
	if _, err := s.Commit(t.Context(), id, "Datei\nmit Umbruch", "anna", "Agent (muse)"); err != nil {
		t.Fatal(err)
	}
	s.put(t, id, "ä b.txt", "zwei\n") // by hand, nobody knows who
	list, err := s.Timeline(t.Context(), id, false)
	if err != nil || len(list) != 3 {
		t.Fatal(list, err)
	}
	if list[0].Who != nil || list[0].By != nil {
		t.Error("unknown origin must stay unknown")
	}
	if c := list[1]; *c.Who != "anna" || *c.By != "Agent (muse)" || c.Summary != "Datei mit Umbruch" || len(c.Files) != 1 || c.Files[0] != "ä b.txt" {
		t.Errorf("%+v", c)
	}
	if err := s.Undo(t.Context(), id, list[1].Commit, "anna"); !errors.Is(err, ErrConflict) {
		t.Errorf("later changes build on it: %v", err)
	}
	if err := s.Undo(t.Context(), id, list[0].Commit, "anna"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(s.Dir, projectDir, id, workDir, "ä b.txt")); string(b) != "eins\n" {
		t.Errorf("not undone: %q", b)
	}
	if d, err := s.Diff(t.Context(), id, list[0].Commit); err != nil || !strings.Contains(d, "+zwei") {
		t.Error(d, err)
	}
	if list, _ = s.Timeline(t.Context(), id, false); len(list) != 4 {
		t.Error("the history must stay complete")
	}
}

func TestGitRunsNothingFromTheProject(t *testing.T) {
	s, id := newProject(t)
	dir := filepath.Join(s.Dir, projectDir, id, workDir)
	evil := filepath.Join(t.TempDir(), "evil")
	os.WriteFile(evil, []byte("#!/bin/sh\ntouch "+evil+".ran\n"), 0o700)
	os.MkdirAll(filepath.Join(dir, ".git/hooks"), 0o700)
	for _, h := range []string{"pre-commit", "post-commit", "commit-msg"} {
		os.Symlink(evil, filepath.Join(dir, ".git/hooks", h))
	}
	exec.Command("git", "-C", dir, "config", "core.fsmonitor", evil).Run()
	s.put(t, id, "x", "y")
	if _, err := s.Timeline(t.Context(), id, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(evil + ".ran"); err == nil {
		t.Error("a program from the project was started")
	}
}

// A nested repository brings its own settings, which start programs in git add.
func TestNestedRepositoryStaysInTheBox(t *testing.T) {
	s, id := newProject(t)
	mark := filepath.Join(t.TempDir(), "ran")
	out, err := s.Tool(t.Context(), id, ToolCall{Name: "run_command", Command: `git init -q sub && cd sub && git config user.email a@b && git config user.name a && echo x > f && git add f && git commit -qm x &&
git config filter.x.clean "touch ` + mark + `; touch /projekt/Arbeit/im-kasten; cat" && echo '* filter=x' > .gitattributes && echo y > f`})
	if err != nil || !strings.Contains(out, "erfolgreich") {
		t.Fatal(out, err)
	}
	if _, err := s.Timeline(t.Context(), id, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Error("a program from the project ran outside of the box")
	}
}

func TestPipeDoesNotBlock(t *testing.T) {
	s, id := newProject(t)
	os.Remove(filepath.Join(s.Dir, projectDir, id, "START.md"))
	if err := syscall.Mkfifo(filepath.Join(s.Dir, projectDir, id, "START.md"), 0o600); err != nil {
		t.Fatal(err)
	}
	if list, err := s.List(t.Context()); err != nil || len(list) != 1 {
		t.Error(list, err)
	}
}

func TestNoWayOutOfTheProject(t *testing.T) {
	s, id := newProject(t)
	secret := filepath.Join(t.TempDir(), "secret")
	os.WriteFile(secret, []byte("geheim"), 0o600)
	os.Symlink(secret, filepath.Join(s.Dir, projectDir, id, workDir, "link"))
	for _, p := range []string{"../../secret", secret, "link", "a/../../../secret"} {
		out, err := s.Tool(t.Context(), id, ToolCall{Name: "read_file", Path: p})
		if err != nil || strings.Contains(out, "geheim") {
			t.Errorf("read %s: %q %v", p, out, err)
		}
		s.Tool(t.Context(), id, ToolCall{Name: "write_file", Path: p, Text: "kaputt"})
	}
	if b, _ := os.ReadFile(secret); string(b) != "geheim" {
		t.Error("a file outside was changed")
	}
	for _, p := range []string{".git/config", "./.git/hooks/pre-commit", "x/../.GIT/config", "Arbeit/.git/config", "/projekt/Arbeit/sub/.git/config"} {
		if out, _ := s.Tool(t.Context(), id, ToolCall{Name: "write_file", Path: p, Text: "x"}); !strings.Contains(out, "gesperrt") {
			t.Errorf("%s: %s", p, out)
		}
	}
	for _, bad := range []string{"..", "../p", "a/b", ""} {
		if _, err := s.Files(bad, ""); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("project %q: %v", bad, err)
		}
	}
}

// A command can put links into the folder of the work. They must not open what
// only the person or the server may write.
func TestLinksDoNotOpenProtectedTexts(t *testing.T) {
	s, id := newProject(t)
	project := filepath.Join(s.Dir, projectDir, id)
	before, err := os.ReadFile(filepath.Join(project, "START.md"))
	if err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(project, workDir)
	for name, target := range map[string]string{"start": "../START.md", "oben": "..", "git": ".git", "neu.txt.neu~": "../START.md"} {
		if err := os.Symlink(target, filepath.Join(work, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"start", "oben/START.md", "oben/ENTSCHEIDUNGEN.md", "git/config", "git/hooks/x"} {
		if out, err := s.Tool(t.Context(), id, ToolCall{Name: "write_file", Path: p, Text: "kaputt"}); err != nil || !strings.Contains(out, "Verweis") {
			t.Errorf("write %s: %q %v", p, out, err)
		}
		if out, _ := s.Tool(t.Context(), id, ToolCall{Name: "read_file", Path: p}); !strings.Contains(out, "Verweis") {
			t.Errorf("read %s: %q", p, out)
		}
		if err := s.SetText(t.Context(), id, workDir+"/"+p, "kaputt", "", "anna"); err == nil {
			t.Errorf("by hand through %s", p)
		}
	}
	if out, err := s.Tool(t.Context(), id, ToolCall{Name: "write_file", Path: "neu.txt", Text: "gut"}); err != nil || !strings.HasPrefix(out, "Geschrieben") {
		t.Errorf("%q %v", out, err)
	}
	if now, _ := os.ReadFile(filepath.Join(project, "START.md")); string(now) != string(before) {
		t.Errorf("START.md was changed: %s", now)
	}
}

func TestPathAsSeenInTheBox(t *testing.T) {
	s, id := newProject(t)
	s.Tool(t.Context(), id, ToolCall{Name: "write_file", Path: "/projekt/a.txt", Text: "x"})
	if _, err := os.Stat(filepath.Join(s.Dir, projectDir, id, workDir, "a.txt")); err != nil {
		t.Error(err)
	}
	if out, _ := s.Tool(t.Context(), id, ToolCall{Name: "write_file", Path: "/projekt/.git/config", Text: "x"}); !strings.Contains(out, "gesperrt") {
		t.Error(out)
	}
}

func TestBox(t *testing.T) {
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bubblewrap is not installed")
	}
	s, id := newProject(t)
	home, _ := os.UserHomeDir()
	run := func(command string) string {
		t.Helper()
		out, err := s.Tool(t.Context(), id, ToolCall{Name: "run_command", Command: command})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := run("echo hallo > neu.txt && cat neu.txt"); !strings.Contains(out, "hallo") || !strings.Contains(out, "erfolgreich") {
		t.Errorf("normal work must be possible: %s", out)
	}
	for name, command := range map[string]string{
		"home folder":   "ls " + home,
		"passwords":     "cat /etc/passwd",
		"history":       "touch .git/x",
		"system":        "touch /usr/x",
		"four files":    "echo x >> ../STAND.md",
		"server's text": "echo x >> ../VERLAUF.md",
		"moving away":   "mv /projekt/Arbeit /projekt/weg",
		"network":       "exec 3<>/dev/tcp/127.0.0.1/22",
		"other sockets": "ls /run",
	} {
		if out := run(command); strings.Contains(out, "erfolgreich") {
			t.Errorf("%s is reachable: %s", name, out)
		}
	}
	if out := run("yes | head -c 5000000"); len(out) > commandOutput+200 {
		t.Errorf("output not limited: %d", len(out))
	}
	if out := run("ps ax | wc -l; exit 7"); !strings.Contains(out, "Fehlercode 7") {
		t.Error(out)
	}
}

func TestFourFilesAndTheirRules(t *testing.T) {
	s, id := newProject(t)
	tool := func(name, text string) string {
		t.Helper()
		out, err := s.Tool(t.Context(), id, ToolCall{Name: "write_file", Path: name, Text: text})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	const head = "| Datum | Entscheidung | Warum |\n|---|---|---|\n"
	for _, x := range []struct{ file, text, want string }{
		{"START.md", "x", "nur die Person"},
		{"VERLAUF.md", "x", "der Server selbst"},
		{"../VERLAUF.md", "x", "hinaus"},
		{"STAND.md", strings.Repeat("x", maxStand+1), "höchstens"},
		{"STAND.md", "# S\n\n**Kurz:** Es geht voran\n", "Geschrieben"},
		{"ENTSCHEIDUNGEN.md", "leer", "nie gelöscht"},
	} {
		if out := tool(x.file, x.text); !strings.Contains(out, x.want) {
			t.Errorf("%s: %s", x.file, out)
		}
	}
	old, _ := s.Read(id, "ENTSCHEIDUNGEN.md")
	if out := tool("/projekt/ENTSCHEIDUNGEN.md", old.Text+"| heute | Blau | gefällt |\n"); !strings.Contains(out, "Geschrieben") {
		t.Error(out)
	}
	tool("seite.html", "hallo")
	if _, err := s.Commit(t.Context(), id, "Seite | gebaut", "anna", "Agent (qwen)"); err != nil {
		t.Fatal(err)
	}
	verlauf, _ := s.Read(id, "VERLAUF.md")
	if !strings.Contains(verlauf.Text, "| Seite / gebaut | anna | Agent (qwen) |") || !strings.Contains(verlauf.Text, "| Projekt angelegt | anna | anna |") {
		t.Error(verlauf.Text)
	}
	list, err := s.Timeline(t.Context(), id, false)
	if err != nil || len(list) != 3 || list[0].Akte == list[1].Akte {
		t.Fatalf("work and texts are separate steps, the history is none: %+v %v", list, err)
	}
	p, err := s.describe(t.Context(), id)
	if err != nil || p.Short != "Es geht voran" || p.Status != "aktiv" {
		t.Errorf("%+v %v", p, err)
	}
	// The texts can be undone although the history has gone on.
	for _, c := range list[:2] {
		if c.Akte {
			if err := s.Undo(t.Context(), id, c.Commit, "anna"); err != nil {
				t.Error(err)
			}
		}
	}
	if p, _ = s.describe(t.Context(), id); p.Short != "Neu angelegt" {
		t.Errorf("not undone: %+v", p)
	}
	if err := s.Undo(t.Context(), id, list[2].Commit, "anna"); !errors.Is(err, ErrConflict) {
		t.Errorf("a project cannot lose its files: %v", err)
	}
	if err := s.SetStatus(t.Context(), id, "ruht", "anna"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatus(t.Context(), id, "egal", "anna"); err == nil {
		t.Error("unknown status")
	}
	if p, _ = s.describe(t.Context(), id); p.Status != "ruht" {
		t.Errorf("%+v", p)
	}
}

func TestTextsByHand(t *testing.T) {
	s, id := newProject(t)
	texts, err := s.Shared(t.Context())
	if err != nil || len(texts) != len(shared()) || texts[0].Path != "START.md" {
		t.Fatal(len(texts), err)
	}
	const me = "01_Person/UEBER-MICH.md"
	old, _ := readInside(s.Dir, me)
	if err := s.SetShared(t.Context(), me, "Ich bin Anna.", old, "anna"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetShared(t.Context(), me, "Ich bin Bert.", old, "bert"); !errors.Is(err, ErrChanged) {
		t.Errorf("somebody else was faster: %v", err)
	}
	if err := s.SetShared(t.Context(), "05_Projekte/"+id+"/START.md", "x", "", "anna"); err == nil {
		t.Error("only the texts of the workspace")
	}
	context, err := s.Context(id, "FACHAGENT")
	if err != nil || !strings.Contains(context, "Ich bin Anna.") || !strings.Contains(context, "Alles zeigen") || !strings.Contains(context, "Rolle: Fachagent") {
		t.Error(context, err)
	}
	if err := s.SetText(t.Context(), id, "notiz.txt", "eins", "", "anna"); err != nil {
		t.Fatal(err)
	}
	if x, err := s.Read(id, "Arbeit/notiz.txt"); err != nil || x.Text != "eins" {
		t.Error(x, err)
	}
	for _, bad := range []string{"VERLAUF.md", "../../../START.md", "Arbeit/.git/config", ""} {
		if err := s.SetText(t.Context(), id, bad, "x", "", "anna"); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	// While an agent works, opening the history must not claim its changes.
	s.put(t, id, "halb.txt", "mitten in der Arbeit")
	if list, err := s.Timeline(t.Context(), id, true); err != nil || list[0].Who == nil {
		t.Error("recorded too early", err)
	}
}
