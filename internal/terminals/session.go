// Package terminals keeps shells alive in a process of its own, so that neither
// a closed browser nor an update of the server ends the work in them. Input is
// never written to disk, output only stays in memory for reconnecting.
package terminals

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"os/user"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
)

const (
	keepBytes  = 1 << 20 // output that a new viewer gets first
	maxCols    = 500
	maxRows    = 300
	viewerLine = 256 // waiting pieces before a slow viewer is disconnected
)

// Info describes a session for lists.
type Info struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Machine   string `json:"machine"`
	User      string `json:"user"`
	CreatedAt int64  `json:"createdAt"`
	Viewers   int    `json:"viewers"`
	Writer    bool   `json:"writer"` // somebody is typing
	Alive     bool   `json:"alive"`
}

// packet goes to a viewer: output, or a JSON message if text is set.
type packet struct {
	data []byte
	text bool
}

type viewer struct {
	out chan packet
}

type session struct {
	mu      sync.Mutex
	info    Info
	tty     *os.File
	cmd     *exec.Cmd
	past    []byte
	cols    int
	rows    int
	viewers map[*viewer]bool
	writer  *viewer
	exit    *int
	ended   func()
}

// shellOf is replaced in tests.
var shellOf = loginShell

// loginShell reads the shell of the current user from /etc/passwd.
func loginShell() (shell, home, name string) {
	shell, home = "/bin/bash", "/"
	u, err := user.Current()
	if err != nil {
		return shell, home, "?"
	}
	home, name = u.HomeDir, u.Username
	passwd, _ := os.ReadFile("/etc/passwd") // missing: use the default
	for line := range strings.Lines(string(passwd)) {
		f := strings.Split(strings.TrimSpace(line), ":")
		if len(f) == 7 && f[2] == u.Uid && f[6] != "" && !strings.HasSuffix(f[6], "nologin") && !strings.HasSuffix(f[6], "false") {
			shell = f[6]
		}
	}
	return shell, home, name
}

func size(cols, rows int) (int, int) {
	return min(max(cols, 2), maxCols), min(max(rows, 2), maxRows)
}

// open starts a shell. dir may be empty for the home folder.
func open(info Info, cols, rows int, dir string, ended func()) (*session, error) {
	shell, home, name := shellOf()
	cols, rows = size(cols, rows)
	c := exec.Command(shell, "-l")
	c.Dir = cmp.Or(dir, home)
	// A clean environment: nothing of the service leaks into the shell.
	c.Env = []string{"TERM=xterm-256color", "COLORTERM=truecolor", "HOME=" + home, "USER=" + name, "LOGNAME=" + name, "SHELL=" + shell,
		"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=" + cmp.Or(os.Getenv("LANG"), "C.UTF-8")}
	if run := os.Getenv("XDG_RUNTIME_DIR"); run != "" {
		c.Env = append(c.Env, "XDG_RUNTIME_DIR="+run)
	}
	tty, err := pty.StartWithSize(c, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	if err != nil {
		return nil, err
	}
	info.CreatedAt, info.Alive = time.Now().Unix(), true
	info.Machine, _ = os.Hostname() // empty when unknown
	s := &session{info: info, tty: tty, cmd: c, cols: cols, rows: rows, viewers: map[*viewer]bool{}, ended: ended}
	go s.pump()
	return s, nil
}

// pump passes the output on until the shell ends.
func (s *session) pump() {
	buf := make([]byte, 32<<10)
	for {
		n, err := s.tty.Read(buf)
		if n > 0 {
			data := bytes.Clone(buf[:n])
			s.mu.Lock()
			s.past = append(s.past, data...)
			if extra := len(s.past) - keepBytes; extra > 0 {
				// Cut at the end of a line, never inside a control sequence.
				if i := bytes.IndexByte(s.past[extra:], '\n'); i >= 0 {
					extra += i + 1
				}
				s.past = append(make([]byte, 0, keepBytes+64<<10), s.past[extra:]...)
			}
			s.send(packet{data: data})
			s.mu.Unlock()
		}
		if err != nil {
			break
		}
	}
	code := 0
	var status *exec.ExitError
	if err := s.cmd.Wait(); errors.As(err, &status) {
		code = status.ExitCode()
	}
	s.mu.Lock()
	s.tty.Close()
	s.exit, s.info.Alive = &code, false
	s.send(message(map[string]any{"type": "exit", "code": code}))
	for v := range s.viewers {
		close(v.out)
	}
	clear(s.viewers)
	s.writer = nil
	s.mu.Unlock()
	s.ended()
}

func message(v any) packet {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // only plain values
	}
	return packet{b, true}
}

// send delivers to everybody and drops viewers that cannot keep up. Call it locked.
func (s *session) send(p packet) {
	for v := range s.viewers {
		s.sendTo(v, p)
	}
}

func (s *session) sendTo(v *viewer, p packet) {
	select {
	case v.out <- p:
	default:
		s.remove(v)
	}
}

func (s *session) remove(v *viewer) {
	if !s.viewers[v] {
		return
	}
	delete(s.viewers, v)
	close(v.out)
	if s.writer == v {
		s.writer = nil
	}
}

// status tells everybody who types and how large the terminal is. Call it locked.
func (s *session) status() {
	for v := range s.viewers {
		s.sendTo(v, message(map[string]any{"type": "status", "writer": s.writer == v, "viewers": len(s.viewers), "cols": s.cols, "rows": s.rows}))
	}
}

// attach adds a viewer. The first one may type at once.
func (s *session) attach() (*viewer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.exit != nil {
		return nil, false
	}
	v := &viewer{make(chan packet, viewerLine)}
	s.viewers[v] = true
	if s.writer == nil {
		s.writer = v
	}
	v.out <- packet{data: bytes.Clone(s.past)}
	s.status()
	return v, true
}

func (s *session) detach(v *viewer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.remove(v)
	s.status()
}

// take makes v the one who types.
func (s *session) take(v *viewer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.viewers[v] {
		s.writer = v
		s.status()
	}
}

// resize only listens to the one who types. A size that stays the same is set
// twice, so that full screen programs draw themselves again after reconnecting.
func (s *session) resize(v *viewer, cols, rows int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.writer != v || s.exit != nil {
		return
	}
	cols, rows = size(cols, rows)
	if cols == s.cols && rows == s.rows {
		pty.Setsize(s.tty, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows - 1)})
	}
	s.cols, s.rows = cols, rows
	pty.Setsize(s.tty, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)}) // fails only when the shell has just ended
	s.status()
}

// write passes on what the writer types. The lock is not held, because a
// program that does not read would otherwise block everybody.
func (s *session) write(v *viewer, data []byte) {
	s.mu.Lock()
	ok := s.writer == v && s.exit == nil
	s.mu.Unlock()
	if ok {
		s.tty.Write(data) // fails only when the shell has just ended
	}
}

// kill ends everything that runs in the terminal, first politely.
func (s *session) kill() {
	pid := s.cmd.Process.Pid // leader of its own process group
	syscall.Kill(-pid, syscall.SIGHUP)
	time.AfterFunc(3*time.Second, func() {
		s.mu.Lock()
		alive := s.exit == nil
		s.mu.Unlock()
		if alive {
			syscall.Kill(-pid, syscall.SIGKILL)
		}
	})
}

func (s *session) describe() Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.info
	i.Viewers, i.Writer = len(s.viewers), s.writer != nil
	return i
}
