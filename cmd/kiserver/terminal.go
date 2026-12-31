package main

// The terminal service and the command that joins a terminal over SSH.

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"kiserver/internal/auth"
	"kiserver/internal/brand"
	"kiserver/internal/core"
	"kiserver/internal/terminals"
)

// ownSocket is the socket of the terminal service of the current user.
func ownSocket() string {
	if installed := fmt.Sprintf("/run/%s-person/%d/terminals.sock", brand.Name, os.Getuid()); exists(installed) {
		return installed
	}
	run := os.Getenv("XDG_RUNTIME_DIR")
	if run == "" {
		run = filepath.Join(os.TempDir(), fmt.Sprintf("%s-%d", brand.Name, os.Getuid()))
	}
	return filepath.Join(run, brand.Name, "terminals.sock")
}

// ownProjects is the project folder of the current user.
func ownProjects() string {
	if u, err := user.Current(); err == nil && exists(srvDir+"/projekte/"+u.Username) {
		return srvDir + "/projekte/" + u.Username
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".local", "share", brand.Name, "projekte")
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func terminalService(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("terminal-service", flag.ContinueOnError)
	socket := f.String("socket", ownSocket(), "Anschluss des Dienstes")
	dir := f.String("projects", ownProjects(), "Ordner für die Projekte dieser Person")
	allow := f.Int("allow-uid", -1, "zusätzlich erlaubter Benutzer, der des Servers")
	if err := f.Parse(args); err != nil {
		return err
	}
	var allowed []uint32
	if *allow >= 0 {
		allowed = []uint32{uint32(*allow)}
	}
	return terminals.Serve(ctx, *socket, *dir, allowed)
}

// personTerminals is used after installation: every person has a service under
// their own Linux account.
func personTerminals(u auth.User) (terminals.Client, error) {
	if u.Account == "" {
		return terminals.Client{}, core.ErrNoAccount
	}
	account, err := user.Lookup(u.Account)
	if err != nil {
		return terminals.Client{}, core.ErrNoAccount
	}
	uid, err := strconv.ParseUint(account.Uid, 10, 32)
	if err != nil || uid == 0 {
		return terminals.Client{}, core.ErrNoAccount
	}
	return terminals.Client{Socket: fmt.Sprintf("/run/%s-person/%d/terminals.sock", brand.Name, uid), UID: uint32(uid)}, nil
}

// localTerminals is used without installation: one service under the current
// user, started when needed. It keeps running when the server stops.
func localTerminals(auth.User) (terminals.Client, error) {
	c := terminals.Client{Socket: ownSocket(), UID: uint32(os.Getuid())}
	try := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, err := c.List(ctx)
		return err
	}
	if try() == nil {
		return c, nil
	}
	self, err := os.Executable()
	if err != nil {
		return c, err
	}
	p := exec.Command(self, "terminal-service", "-socket", c.Socket)
	p.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := p.Start(); err != nil {
		return c, err
	}
	go p.Wait() // collects the process if it ends before the server
	for range 50 {
		time.Sleep(40 * time.Millisecond)
		if err = try(); err == nil {
			return c, nil
		}
	}
	return c, err
}

// joinTerminal shows a terminal in the current one, for example over SSH.
func joinTerminal(ctx context.Context, args []string) error {
	c := terminals.Client{Socket: ownSocket(), UID: uint32(os.Getuid())}
	list, err := c.List(ctx)
	if err != nil {
		return fmt.Errorf("der Terminal-Dienst läuft nicht: %w", err)
	}
	if len(args) != 1 {
		fmt.Println("Aufruf: terminal NAME. Offene Terminals:")
		for _, t := range list {
			fmt.Printf("  %-20s %s  Zuschauer: %d\n", t.Name, t.ID, t.Viewers)
		}
		return nil
	}
	id := ""
	for _, t := range list {
		if t.Name == args[0] || t.ID == args[0] {
			id = t.ID
		}
	}
	if id == "" {
		cols, rows := 80, 24
		if size, err := pty.GetsizeFull(os.Stdin); err == nil {
			cols, rows = int(size.Cols), int(size.Rows)
		}
		if id, err = c.Create(ctx, terminals.Options{Name: args[0], Cols: cols, Rows: rows}); err != nil {
			return err
		}
	}
	conn, err := c.Dial(ctx, id)
	if err != nil {
		return err
	}
	defer conn.CloseNow()
	restore, err := raw()
	if err != nil {
		return errors.New("das geht nur in einem echten Terminal, bei SSH mit -t")
	}
	defer restore()
	say := func(v any) {
		b, _ := json.Marshal(v) // only plain values
		conn.Write(ctx, websocket.MessageText, b)
	}
	resize := func() {
		if size, err := pty.GetsizeFull(os.Stdin); err == nil {
			say(map[string]any{"type": "resize", "cols": size.Cols, "rows": size.Rows})
		}
	}
	say(map[string]string{"type": "take"})
	resize()
	changed := make(chan os.Signal, 1)
	signal.Notify(changed, syscall.SIGWINCH)
	go func() {
		for range changed {
			resize()
		}
	}()
	go func() {
		defer conn.CloseNow()
		buf := make([]byte, 4096)
		for {
			n, err := os.Stdin.Read(buf)
			for i := range n {
				if buf[i] == 0x1d { // Ctrl+] leaves without ending anything
					return
				}
			}
			if err != nil || conn.Write(ctx, websocket.MessageBinary, buf[:n]) != nil {
				return
			}
		}
	}()
	for {
		kind, data, err := conn.Read(ctx)
		if err != nil {
			break
		}
		if kind == websocket.MessageBinary {
			os.Stdout.Write(data)
		}
	}
	restore()
	fmt.Println("\r\nGetrennt. Was im Terminal läuft, läuft weiter.")
	return nil
}

// raw switches the terminal so that every key arrives at once.
func raw() (restore func(), err error) {
	fd := int(os.Stdin.Fd())
	old, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return nil, err
	}
	now := *old
	now.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
	now.Oflag &^= unix.OPOST
	now.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	now.Cflag = now.Cflag&^(unix.CSIZE|unix.PARENB) | unix.CS8
	now.Cc[unix.VMIN], now.Cc[unix.VTIME] = 1, 0
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &now); err != nil {
		return nil, err
	}
	return func() {
		if err := unix.IoctlSetTermios(fd, unix.TCSETS, old); err != nil {
			log.Print(err)
		}
	}, nil
}
