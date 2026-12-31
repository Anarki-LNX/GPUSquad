package module

// The connection between the server and the program of a module. systemd holds
// the socket and starts the program with the first connection. The program ends
// itself when it is told to or when nobody has asked for a while. So the server
// needs no rights over services.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// Listen returns the socket that systemd has handed over, nil without one.
func Listen() (net.Listener, error) {
	pid, count := os.Getenv("LISTEN_PID"), os.Getenv("LISTEN_FDS")
	if pid != strconv.Itoa(os.Getpid()) {
		return nil, nil
	}
	if count != "1" {
		return nil, fmt.Errorf("expected one socket, got %q", count)
	}
	const first = 3            // agreed by systemd
	syscall.CloseOnExec(first) // not for programs that are started from here
	os.Unsetenv("LISTEN_PID")  // cannot fail with these names
	f := os.NewFile(first, "socket")
	defer f.Close() // the listener has its own copy
	return net.FileListener(f)
}

// Serve answers until ctx ends, somebody sends POST /end, or nothing was asked
// for as long as idle, 0: never.
func Serve(ctx context.Context, l net.Listener, mux *http.ServeMux, idle time.Duration) error {
	ctx, end := context.WithCancel(ctx)
	defer end()
	mux.HandleFunc("POST /end", func(http.ResponseWriter, *http.Request) { end() })
	var handler http.Handler = mux
	if idle > 0 {
		handler = watched(mux, idle, end)
	}
	s := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	ended := make(chan error, 1)
	go func() { ended <- s.Serve(l) }()
	select {
	case err := <-ended:
		return err
	case <-ctx.Done():
	}
	last, cancel := context.WithTimeout(context.Background(), 2*time.Second) // for the last answer
	defer cancel()
	if s.Shutdown(last) != nil {
		s.Close()
	}
	return nil
}

func watched(h http.Handler, idle time.Duration, end func()) http.Handler {
	var mu sync.Mutex
	open, timer := 0, time.AfterFunc(idle, end)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		open++
		timer.Stop()
		mu.Unlock()
		defer func() {
			mu.Lock()
			defer mu.Unlock()
			if open--; open == 0 {
				timer.Reset(idle)
			}
		}()
		h.ServeHTTP(w, r)
	})
}

// Ask sends a request without content to the program of a module. The
// connection starts it when it does not run.
func Ask(ctx context.Context, socket, method, path string) error {
	c := http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}}
	q, err := http.NewRequestWithContext(ctx, method, "http://modul"+path, nil)
	if err != nil {
		return err
	}
	res, err := c.Do(q)
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		err = errors.New(res.Status)
	}
	return errors.Join(err, res.Body.Close())
}
