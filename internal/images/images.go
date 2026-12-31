// Package images paints pictures with stable-diffusion.cpp.
package images

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"kiserver/internal/module"
)

// The files that make up an installation, all in one folder.
const (
	Program = "sd-cli"
	models  = "modelle"
	painter = "z_image_turbo-Q6_K.gguf"
	reader  = "Qwen3-4B-Q4_K_M.gguf"
	decoder = "ae.safetensors"
)

// Steps is what Z-Image Turbo was made for; more do not make it better.
const Steps = 8

// Model is the name that people know.
const Model = "Z-Image Turbo"

const longest = 20 * time.Minute

var (
	// ErrMissing means that nothing is set up for painting.
	ErrMissing = errors.New("no_painter")
	// ErrFailed means that the program has not finished the picture.
	ErrFailed = errors.New("paint_failed")
	errJob    = errors.New("invalid picture")
)

// Job is one picture. Paint and Read are the cards for the picture and for the
// description, as Vulkan numbers them; they may be the same.
type Job struct {
	Prompt        string
	Width, Height int
	Seed          int64
	Paint, Read   string
}

var device = regexp.MustCompile(`^vulkan\d{1,2}$`)

func (j Job) check() error {
	size := func(v int) bool { return v >= 256 && v <= 1536 && v%16 == 0 }
	if strings.TrimSpace(j.Prompt) == "" || len(j.Prompt) > 8000 || !size(j.Width) || !size(j.Height) || !device.MatchString(j.Paint) || !device.MatchString(j.Read) {
		return errJob
	}
	return nil
}

// Painter paints one picture after the other and returns it as PNG. step runs
// from 0 (reading the description) to Steps.
type Painter interface {
	Ready(ctx context.Context) error
	Paint(ctx context.Context, j Job, step func(int)) ([]byte, error)
}

// Direct starts the program itself. Dir contains it and the folder modelle.
type Direct struct{ Dir string }

// Files are all files of an installation, relative to its folder.
func Files() []string {
	return []string{Program, filepath.Join(models, painter), filepath.Join(models, reader), filepath.Join(models, decoder)}
}

// Complete says which file is missing in a folder, nil: none.
func Complete(dir string) error {
	for _, name := range Files() {
		if s, err := os.Stat(filepath.Join(dir, name)); err != nil || !s.Mode().IsRegular() {
			return fmt.Errorf("%w: %s", ErrMissing, name)
		}
	}
	return nil
}

// Ready implements Painter.
func (d Direct) Ready(context.Context) error { return Complete(d.Dir) }

var stepLine = regexp.MustCompile(`\| (\d+)/(\d+) - `)

// Paint implements Painter.
func (d Direct) Paint(ctx context.Context, j Job, step func(int)) ([]byte, error) {
	if err := errors.Join(j.check(), d.Ready(ctx)); err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp("", "bild-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	// In a file, because arguments are visible to everybody on this computer.
	prompt, result := filepath.Join(work, "text"), filepath.Join(work, "bild.png")
	if err := os.WriteFile(prompt, []byte(j.Prompt), 0o600); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, longest)
	defer cancel()
	file := func(name string) string { return filepath.Join(d.Dir, models, name) }
	c := exec.CommandContext(ctx, filepath.Join(d.Dir, Program), "--diffusion-model", file(painter), "--llm", file(reader), "--vae", file(decoder),
		"--backend", fmt.Sprintf("diffusion=%s,te=%s,vae=%s", j.Paint, j.Read, j.Read), "--cfg-scale", "1", "--steps", strconv.Itoa(Steps), "--seed", strconv.FormatInt(j.Seed, 10),
		"-W", strconv.Itoa(j.Width), "-H", strconv.Itoa(j.Height), "--prompt-file", prompt, "-o", result)
	c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	c.WaitDelay = 5 * time.Second
	out, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	c.Stderr = c.Stdout
	if err := c.Start(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	step(0)
	var last []string // for the log when it fails
	lines := bufio.NewScanner(out)
	lines.Buffer(nil, 1<<20)
	lines.Split(splitLines)
	for lines.Scan() {
		text := strings.TrimSpace(lines.Text())
		if m := stepLine.FindStringSubmatch(text); m != nil && m[2] == strconv.Itoa(Steps) {
			n, _ := strconv.Atoi(m[1]) // only digits
			step(n)
		} else if text != "" {
			last = append(last[max(0, len(last)-5):], text)
		}
	}
	if err := c.Wait(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		log.Printf("picture: %v: %s", err, strings.Join(last, " | "))
		return nil, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	png, err := os.ReadFile(result)
	if err != nil || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		return nil, fmt.Errorf("%w: no picture: %v", ErrFailed, err)
	}
	return png, nil
}

// splitLines also ends a line at the sign with which a progress bar goes back.
func splitLines(data []byte, end bool) (int, []byte, error) {
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if end && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// Remote lets the service of its own paint.
type Remote struct{ Socket string }

type news struct {
	Step  int    `json:"step"`
	Error string `json:"error,omitempty"`
	PNG   []byte `json:"png,omitempty"`
}

func (r Remote) ask(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	c := http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", r.Socket)
	}}}
	q, err := http.NewRequestWithContext(ctx, method, "http://bilder"+path, body)
	if err != nil {
		return nil, err
	}
	res, err := c.Do(q)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %v", ErrMissing, err)
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, fmt.Errorf("%w: %s", ErrMissing, res.Status)
	}
	return res, nil
}

// Ready implements Painter.
func (r Remote) Ready(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	res, err := r.ask(ctx, "GET", "/ready", nil)
	if err != nil {
		return err
	}
	return res.Body.Close()
}

// End lets the service stop at once. The next question would start it again.
func (r Remote) End(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return module.Ask(ctx, r.Socket, "POST", "/end")
}

const maxPicture = 64 << 20

// Paint implements Painter.
func (r Remote) Paint(ctx context.Context, j Job, step func(int)) ([]byte, error) {
	b, err := json.Marshal(j)
	if err != nil {
		return nil, err
	}
	res, err := r.ask(ctx, "POST", "/paint", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	d := json.NewDecoder(io.LimitReader(res.Body, maxPicture))
	for {
		var n news
		if err := d.Decode(&n); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("%w: %v", ErrFailed, err)
		}
		switch {
		case n.Error != "":
			return nil, fmt.Errorf("%w: %s", ErrFailed, n.Error)
		case n.PNG != nil:
			if !bytes.HasPrefix(n.PNG, []byte("\x89PNG")) {
				return nil, fmt.Errorf("%w: no picture", ErrFailed)
			}
			return n.PNG, nil
		default:
			step(n.Step)
		}
	}
}

// Serve answers at the socket until ctx ends or the server does not want it any
// more, see module.Serve. When the other side leaves, the picture is given up.
func Serve(ctx context.Context, l net.Listener, p Painter, idle time.Duration) error {
	busy := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		if err := p.Ready(r.Context()); err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		}
	})
	mux.HandleFunc("POST /paint", func(w http.ResponseWriter, r *http.Request) {
		var j Job
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&j) != nil || j.check() != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		select {
		case busy <- struct{}{}:
			defer func() { <-busy }()
		default:
			http.Error(w, "busy", http.StatusConflict)
			return
		}
		out, e := http.NewResponseController(w), json.NewEncoder(w)
		png, err := p.Paint(r.Context(), j, func(n int) {
			e.Encode(news{Step: n}) // a closed connection ends the request on its own
			out.Flush()
		})
		if err != nil {
			e.Encode(news{Error: err.Error()})
			return
		}
		e.Encode(news{PNG: png})
	})
	return module.Serve(ctx, l, mux, idle)
}
