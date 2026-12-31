// Kartenhelfer lends the graphics cards of this computer to the AI server in the
// home network. It has no UI and no models.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"time"

	"kiserver/internal/fans"
	"kiserver/internal/hardware"
	"kiserver/internal/motor"
	"kiserver/internal/netcards"
)

// smallest leaves out the graphics unit inside a processor.
const smallest = 4096

func main() {
	log.SetFlags(0)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		log.Fatal(err)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "luefter" { // a service of root, it has no home folder
		return keepFans(ctx, args[1:])
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	show := len(args) > 0 && args[0] == "code"
	if show {
		args = args[1:]
	}
	f := flag.NewFlagSet("kartenhelfer", flag.ContinueOnError)
	listen := f.String("listen", ":50052", "Adresse und Port")
	program := f.String("programm", filepath.Join(filepath.Dir(self), "ggml-rpc-server"), "Rechenprogramm aus llama.cpp")
	data := f.String("data", filepath.Join(home, ".local", "share", "kartenhelfer"), "Ordner für Zertifikat und Code")
	if err := f.Parse(args); err != nil {
		return err
	}
	if err := os.MkdirAll(*data, 0o700); err != nil {
		return err
	}
	id, err := netcards.LoadIdentity(*data)
	if err != nil {
		return err
	}
	if show {
		if f.Arg(0) == "neu" { // whoever has the old code gets in no more
			if err := id.Renew(); err != nil {
				return err
			}
			fmt.Println("Der alte Code gilt nach einem Neustart des Kartenhelfers nicht mehr. Der neue:")
		}
		fmt.Println(id.Code())
		return nil
	}
	if _, err := os.Stat(*program); err != nil {
		return err
	}
	out, err := exec.CommandContext(ctx, "vulkaninfo").Output()
	if err != nil {
		return fmt.Errorf("vulkaninfo: %w", err)
	}
	devices, names := hardware.VulkanOrder(out)
	go motor.WatchNvidia(ctx, *data, 0o600)
	l, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	reader := &hardware.Reader{Root: "/"}
	var mu sync.Mutex
	cards := func() []hardware.Card {
		mu.Lock()
		defer mu.Unlock()
		m := reader.Read()
		if out, err := motor.ReadShared(*data, motor.NvidiaName); err == nil { // missing without Nvidia
			hardware.AddNvidia(&m, hardware.ParseNvidia(out))
		}
		list := []hardware.Card{}
		for _, c := range m.Cards {
			if devices[c.ID] == "" || c.VRAMTotal != nil && *c.VRAMTotal < smallest {
				continue
			}
			if names[c.ID] != "" {
				c.Name = names[c.ID]
			}
			list = append(list, c)
		}
		if _, err := os.Stat(fanService); err == nil {
			wishes, err := fans.Read(filepath.Join(*data, fanFile))
			if err != nil {
				log.Printf("fans: %v", err)
				return list
			}
			failed := fans.Failed(fanService)
			for i := range list {
				list[i].FanSet, list[i].FanMin, list[i].FanFailed = fans.Can("/", list[i].ID), wishes[list[i].ID], failed[list[i].ID]
			}
		}
		return list
	}
	for _, c := range cards() {
		log.Printf("Karte: %s", c.Name)
	}
	log.Printf("Bereit auf %s. Code anzeigen: %s code", *listen, self)
	h := &netcards.Helper{Identity: id, Cards: cards, Compute: func(ctx context.Context, card string) (io.ReadWriteCloser, error) {
		device := devices[card]
		if device == "" {
			return nil, fmt.Errorf("unknown card %q", card)
		}
		return compute(ctx, *program, device)
	}, SetFan: func(card string, percent int) error {
		if devices[card] == "" || !slices.Contains(fans.Steps, percent) {
			return fmt.Errorf("not possible: %q, %d", card, percent)
		}
		mu.Lock()
		defer mu.Unlock()
		return fans.Change(filepath.Join(*data, fanFile), card, percent)
	}}
	return h.Serve(ctx, l)
}

const (
	fanFile    = "luefter.json"
	fanService = "/run/kartenhelfer-luefter" // exists while the service runs
)

// keepFans is the service with root rights that sets the fans.
func keepFans(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("luefter", flag.ContinueOnError)
	path := f.String("datei", "", "Datei mit den Wünschen")
	auto := f.Bool("auto", false, "nur auf Automatik zurückstellen")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *path == "" {
		return errors.New("-datei fehlt")
	}
	if *auto {
		return fans.Release("/", *path)
	}
	fans.Keep(ctx, "/", *path, fanService)
	return nil
}

// program is a running compute program with the connection to it.
type program struct {
	net.Conn
	end func()
}

func (p *program) Close() error {
	err := p.Conn.Close()
	p.end()
	return err
}

func compute(ctx context.Context, bin, device string) (io.ReadWriteCloser, error) {
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	port := free.Addr().(*net.TCPAddr).Port
	free.Close()
	ctx, cancel := context.WithCancel(ctx)
	c := exec.CommandContext(ctx, bin, "-H", "127.0.0.1", "-p", strconv.Itoa(port), "-d", device)
	c.Env = append(os.Environ(), "LD_LIBRARY_PATH="+filepath.Dir(bin))
	c.Stderr = os.Stderr
	c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	c.Cancel = func() error { return c.Process.Signal(syscall.SIGTERM) }
	c.WaitDelay = 3 * time.Second
	if err := c.Start(); err != nil {
		cancel()
		return nil, err
	}
	gone := make(chan struct{})
	go func() {
		c.Wait() // ends by our signal
		close(gone)
	}()
	end := func() { cancel(); <-gone }
	for range 150 {
		if conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port))); err == nil {
			return &program{conn, end}, nil
		}
		select {
		case <-gone:
			cancel()
			return nil, errors.New("compute program ended at once")
		case <-time.After(100 * time.Millisecond):
		}
	}
	end()
	return nil, errors.New("compute program does not answer")
}
