package projects

// What an agent may do in a project. Commands run in a closed box: they see the
// system read-only, the project, and nothing else of the person, and they have
// no network unless somebody has allowed it for this one command.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"kiserver/internal/core"
)

const (
	commandTime   = 2 * time.Minute
	commandOutput = 30_000
)

// ToolCall is a wish of an agent.
type ToolCall struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Text    string `json:"text"`
	Command string `json:"command"`
	Network bool   `json:"network"` // set by the server after a person has agreed
	// ReadOnly is for agents that only look: a command cannot change the work.
	ReadOnly bool `json:"readOnly"`
}

// Tool carries out a call and returns the text for the agent. Failures of the
// tool itself are part of the text, so that the agent can react.
func (s *Store) Tool(ctx context.Context, id string, c ToolCall) (string, error) {
	dir, err := s.Path(id)
	if err != nil {
		return "", err
	}
	if c.Name != "run_command" && c.Name != Trace {
		if inGit(c.Path) {
			return "Fehler: Der Ordner .git ist gesperrt.", nil
		}
		p, ok := place(c.Path)
		if !ok {
			return "Fehler: Dieser Pfad führt aus dem Projekt hinaus.", nil
		}
		c.Path = p
		root, err := os.OpenRoot(dir)
		if err != nil {
			return "", err
		}
		link := linked(root, filepath.Clean("./"+p))
		root.Close()
		if link {
			return "Fehler: Dieser Pfad führt über einen Verweis. Nimm den richtigen Pfad.", nil
		}
	}
	switch c.Name {
	case "list_files":
		list, err := s.Files(id, c.Path)
		if err != nil {
			return "Fehler: Ordner nicht gefunden.", nil
		}
		var b strings.Builder
		for _, f := range list {
			if f.Dir {
				fmt.Fprintf(&b, "%s/\n", f.Name)
			} else {
				fmt.Fprintf(&b, "%s (%d Bytes)\n", f.Name, f.Size)
			}
		}
		return b.String(), nil
	case "read_file":
		text, err := readInside(dir, c.Path)
		if err != nil {
			return "Fehler: Datei nicht gefunden.", nil
		}
		return text, nil
	case "write_file":
		if len(c.Text) > maxText {
			return "Fehler: Der Text ist zu lang.", nil
		}
		if problem := refused(dir, c); problem != "" {
			return "Fehler: " + problem, nil
		}
		if err := writeInside(dir, c.Path, c.Text); err != nil {
			return "Fehler: Die Datei lässt sich nicht schreiben.", nil
		}
		return "Geschrieben: " + c.Path, nil
	case Trace:
		return trace(filepath.Join(dir, workDir))
	case "run_command":
		return box(ctx, dir, c.Command, c.Network, c.ReadOnly)
	}
	return "", core.ErrBadRequest
}

// Trace is a question of the server, not of an agent: did a command change files
// of the work? The answer is a different text after every change.
const Trace = "trace"

func trace(dir string) (string, error) {
	sum := sha256.New()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if errors.Is(err, os.ErrNotExist) {
			return nil // removed in this moment
		}
		if err == nil {
			fmt.Fprintf(sum, "%q %d %d %v\n", path, info.Size(), info.ModTime().UnixNano(), info.Mode())
		}
		return err
	})
	return hex.EncodeToString(sum.Sum(nil)), err
}

// refused says why an agent may not write a text of the project like this.
func refused(dir string, c ToolCall) string {
	switch c.Path {
	case "", workDir:
		return "Das ist ein Ordner."
	case "START.md":
		return "START.md ändert nur die Person selbst. Sag ihr, was dort fehlt."
	case history:
		return "Den Verlauf schreibt der Server selbst."
	case "STAND.md":
		if len(c.Text) > maxStand {
			return fmt.Sprintf("STAND.md darf höchstens %d Zeichen haben, das sind %d. Beschreibe nur, was heute gilt. Vergangenes steht im Verlauf.", maxStand, len(c.Text))
		}
	case "ENTSCHEIDUNGEN.md":
		old, err := readInside(dir, c.Path)
		if err != nil {
			return ""
		}
		for line := range strings.Lines(old) {
			if line = strings.TrimSpace(line); line != "" && !strings.Contains(c.Text, strings.TrimRight(line, "| ")) {
				return "Entscheidungen werden nie gelöscht, nur ergänzt. Es fehlt: " + line
			}
		}
	}
	return ""
}

func inGit(name string) bool {
	for _, part := range strings.Split(filepath.ToSlash(filepath.Clean("./"+name)), "/") {
		if strings.EqualFold(part, ".git") {
			return true
		}
	}
	return false
}

// boxed prepares a command that sees the system read-only, what binds adds, and
// nothing else. forGit adds the settings for our own Git.
func boxed(ctx context.Context, binds []string, forGit, network bool, command []string) (*exec.Cmd, error) {
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		return nil, core.ErrNoSandbox // never run anything without the box
	}
	args := []string{"--unshare-all", "--die-with-parent", "--new-session", "--cap-drop", "ALL", "--clearenv",
		"--ro-bind", "/usr", "/usr", "--symlink", "usr/bin", "/bin", "--symlink", "usr/bin", "/sbin", "--symlink", "usr/lib", "/lib", "--symlink", "usr/lib64", "/lib64",
		"--ro-bind-try", "/etc/ssl", "/etc/ssl", "--ro-bind-try", "/etc/ca-certificates", "/etc/ca-certificates", "--ro-bind-try", "/etc/alternatives", "/etc/alternatives", "--ro-bind-try", "/etc/ld.so.cache", "/etc/ld.so.cache",
		"--proc", "/proc", "--dev", "/dev", "--size", "536870912", "--tmpfs", "/tmp", "--dir", "/tmp/home",
		"--setenv", "HOME", "/tmp/home", "--setenv", "PATH", "/usr/bin:/bin", "--setenv", "LANG", "C.UTF-8", "--setenv", "TERM", "dumb"}
	args = append(args, binds...)
	if forGit {
		for _, v := range []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C.UTF-8", "GIT_AUTHOR_NAME=KI-Server", "GIT_AUTHOR_EMAIL=lokal@invalid", "GIT_COMMITTER_NAME=KI-Server", "GIT_COMMITTER_EMAIL=lokal@invalid"} {
			name, value, _ := strings.Cut(v, "=")
			args = append(args, "--setenv", name, value)
		}
	}
	if network {
		args = append(args, "--share-net", "--ro-bind-try", "/etc/resolv.conf", "/etc/resolv.conf")
	}
	c := exec.CommandContext(ctx, bwrap, append(args, command...)...)
	c.Env = []string{"PATH=/usr/bin"}
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	c.WaitDelay = 2 * time.Second
	return c, nil
}

func box(ctx context.Context, dir, command string, network, readOnly bool) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTime)
	defer cancel()
	// Limits against endless loops and full memory: processor time, memory, processes.
	// Commands change only the work. The four files go through write_file, which
	// knows their rules, and the history belongs to the server.
	work := filepath.Join(dir, workDir)
	bind := "--bind"
	if readOnly {
		bind = "--ro-bind"
	}
	binds := []string{"--ro-bind", dir, "/projekt", bind, work, "/projekt/" + workDir, "--ro-bind", filepath.Join(work, ".git"), "/projekt/" + workDir + "/.git", "--chdir", "/projekt/" + workDir}
	c, err := boxed(ctx, binds, false, network, []string{"/bin/bash", "-c", "ulimit -t 120 -v 8388608 -u 512; " + command})
	if err != nil {
		return "", err
	}
	out := &limitedBuffer{}
	c.Stdout, c.Stderr = out, out
	err = c.Run()
	text := strings.ToValidUTF8(out.String(), "�")
	var status *exec.ExitError
	switch {
	case ctx.Err() != nil:
		text += "\n[nach zwei Minuten abgebrochen]"
	case errors.As(err, &status):
		text += fmt.Sprintf("\n[beendet mit Fehlercode %d]", status.ExitCode())
	case err != nil:
		return "", err
	default:
		text += "\n[erfolgreich beendet]"
	}
	return text, nil
}

// limitedBuffer keeps the beginning and drops the rest, so that a flood of
// output cannot fill the memory.
type limitedBuffer struct {
	text bytes.Buffer // not embedded: its ReadFrom would go around the limit
	cut  bool
}

func (b *limitedBuffer) String() string { return b.text.String() }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := commandOutput - b.text.Len(); room < len(p) {
		if !b.cut {
			b.cut = true
			b.text.Write(p[:max(room, 0)])
			b.text.WriteString("\n[Ausgabe gekürzt]")
		}
		return len(p), nil
	}
	return b.text.Write(p)
}
