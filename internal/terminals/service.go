package terminals

// The service process: it listens on a private socket and only talks to the
// same user, root and the user of the server.

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/sys/unix"

	"kiserver/internal/core"
	"kiserver/internal/projects"
)

const maxSessions = 32

// Service holds all sessions and projects of one system user.
type Service struct {
	mu       sync.Mutex
	sessions map[string]*session
	projects *projects.Store
}

// Serve runs the service until ctx ends. allowed are user ids that may connect
// besides the own one and root.
func Serve(ctx context.Context, socket, projectDir string, allowed []uint32) error {
	if err := os.MkdirAll(filepath.Dir(socket), 0o700); err != nil { // systemd has already created it
		return err
	}
	if c, err := net.Dial("unix", socket); err == nil {
		c.Close()
		return errors.New("the terminal service is already running")
	}
	os.Remove(socket) // left over from a crash, missing is fine
	l, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	mode := os.FileMode(0o600)
	if len(allowed) > 0 {
		mode = 0o666 // the kernel tells who connects, see checked
	}
	if err := os.Chmod(socket, mode); err != nil {
		return err
	}
	s := &Service{sessions: map[string]*session{}, projects: &projects.Store{Dir: projectDir}}
	srv := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		s.mu.Lock()
		for _, x := range s.sessions {
			x.kill()
		}
		s.mu.Unlock()
		srv.Close()
	}()
	err = srv.Serve(&checked{l, append(allowed, 0, uint32(os.Getuid()))})
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// checked only accepts connections of certain users.
type checked struct {
	net.Listener
	allowed []uint32
}

func (l *checked) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if uid, err := peer(c); err == nil && slices.Contains(l.allowed, uid) {
			return c, nil
		}
		log.Print("connection of another user refused")
		c.Close()
	}
}

func peer(c net.Conn) (uint32, error) {
	raw, err := c.(*net.UnixConn).SyscallConn()
	if err != nil {
		return 0, err
	}
	var cred *unix.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) { cred, credErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED) }); err != nil {
		return 0, err
	}
	if credErr != nil {
		return 0, credErr
	}
	return cred.Uid, nil
}

// CleanName keeps names short and free of control characters.
func CleanName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, strings.TrimSpace(name))
	if r := []rune(name); len(r) > 40 {
		name = string(r[:40])
	}
	return cmp.Or(name, "Terminal")
}

func (s *Service) handler() http.Handler {
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, v any) { json.NewEncoder(w).Encode(v) }
	find := func(w http.ResponseWriter, r *http.Request) *session {
		s.mu.Lock()
		defer s.mu.Unlock()
		x := s.sessions[r.PathValue("id")]
		if x == nil {
			http.Error(w, "not_found", http.StatusNotFound)
		}
		return x
	}
	mux.HandleFunc("GET /sessions", func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		list := []Info{}
		for _, x := range s.sessions {
			list = append(list, x.describe())
		}
		s.mu.Unlock()
		slices.SortFunc(list, func(a, b Info) int { return cmp.Or(cmp.Compare(a.CreatedAt, b.CreatedAt), cmp.Compare(a.ID, b.ID)) })
		answer(w, list)
	})
	mux.HandleFunc("POST /sessions", func(w http.ResponseWriter, r *http.Request) {
		var o Options
		if json.NewDecoder(r.Body).Decode(&o) != nil {
			http.Error(w, "bad_request", http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if len(s.sessions) >= maxSessions {
			http.Error(w, "busy", http.StatusConflict)
			return
		}
		id := strings.ToLower(rand.Text()[:12])
		x, err := open(Info{ID: id, Name: CleanName(o.Name), Color: o.Color, User: o.User}, o.Cols, o.Rows, o.Dir, func() {
			s.mu.Lock()
			delete(s.sessions, id)
			s.mu.Unlock()
		})
		if err != nil {
			log.Printf("terminal: %v", err)
			http.Error(w, "engine_failed", http.StatusInternalServerError)
			return
		}
		s.sessions[id] = x
		answer(w, map[string]string{"id": id})
	})
	mux.HandleFunc("PATCH /sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		var o Options
		x := find(w, r)
		if x == nil || json.NewDecoder(r.Body).Decode(&o) != nil {
			return
		}
		x.mu.Lock()
		x.info.Name, x.info.Color = CleanName(o.Name), o.Color
		x.mu.Unlock()
	})
	mux.HandleFunc("DELETE /sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		if x := find(w, r); x != nil {
			x.kill()
		}
	})
	mux.HandleFunc("GET /sessions/{id}/ws", func(w http.ResponseWriter, r *http.Request) {
		x := find(w, r)
		if x == nil {
			return
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		c.SetReadLimit(1 << 20)
		v, ok := x.attach()
		if !ok {
			return
		}
		defer x.detach(v)
		go func() {
			defer c.CloseNow() // ends the loop below
			for p := range v.out {
				kind := websocket.MessageBinary
				if p.text {
					kind = websocket.MessageText
				}
				ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
				err := c.Write(ctx, kind, p.data)
				cancel()
				if err != nil {
					return
				}
			}
			c.Close(websocket.StatusNormalClosure, "")
		}()
		for {
			kind, data, err := c.Read(r.Context())
			if err != nil {
				return
			}
			if kind == websocket.MessageBinary {
				x.write(v, data)
				continue
			}
			var m struct {
				Type       string `json:"type"`
				Cols, Rows int
			}
			if json.Unmarshal(data, &m) != nil {
				continue
			}
			switch m.Type {
			case "resize":
				x.resize(v, m.Cols, m.Rows)
			case "take":
				x.take(v)
			}
		}
	})
	s.projectRoutes(mux)
	return mux
}

// Options are the wishes for a new terminal.
type Options struct {
	Name  string `json:"name"`
	Color string `json:"color"`
	User  string `json:"user"`
	Dir   string `json:"dir"`
	Cols  int    `json:"cols"`
	Rows  int    `json:"rows"`
}

// Client talks to a service.
type Client struct {
	Socket string
	UID    uint32 // account of the service; anybody else at the socket is refused
}

func (c Client) http() *http.Client {
	return &http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, "unix", c.Socket)
		if err != nil {
			return nil, err
		}
		// The folder belongs to the person, who could put a link to the socket of
		// somebody else there. The kernel says who is really at the other end.
		if uid, err := peer(conn); err != nil || uid != c.UID {
			conn.Close()
			return nil, fmt.Errorf("the service at %s belongs to user %d instead of %d", c.Socket, uid, c.UID)
		}
		return conn, nil
	}}}
}

func (c Client) do(ctx context.Context, method, path string, in, out any) error {
	var body strings.Builder
	if err := json.NewEncoder(&body).Encode(in); err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, method, "http://terminals"+path, strings.NewReader(body.String()))
	if err != nil {
		return err
	}
	res, err := c.http().Do(r)
	if err != nil {
		return fmt.Errorf("%w: %v", core.ErrUnreachable, err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode != 200:
		return remoteError(res.Body)
	case out == nil:
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// List returns all sessions.
func (c Client) List(ctx context.Context) ([]Info, error) {
	list := []Info{}
	err := c.do(ctx, "GET", "/sessions", nil, &list)
	return list, err
}

// Create opens a terminal and returns its id.
func (c Client) Create(ctx context.Context, o Options) (string, error) {
	var a struct{ ID string }
	err := c.do(ctx, "POST", "/sessions", o, &a)
	return a.ID, err
}

// Rename changes name and colour.
func (c Client) Rename(ctx context.Context, id, name, color string) error {
	return c.do(ctx, "PATCH", "/sessions/"+id, Options{Name: name, Color: color}, nil)
}

// Kill ends a terminal and everything in it.
func (c Client) Kill(ctx context.Context, id string) error {
	return c.do(ctx, "DELETE", "/sessions/"+id, nil, nil)
}

// Dial connects to a session; the protocol is described in docs/SCHNITTSTELLE.md.
func (c Client) Dial(ctx context.Context, id string) (*websocket.Conn, error) {
	conn, _, err := websocket.Dial(ctx, "ws://terminals/sessions/"+id+"/ws", &websocket.DialOptions{HTTPClient: c.http()})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", core.ErrUnreachable, err)
	}
	conn.SetReadLimit(4 << 20)
	return conn, nil
}
