// Package motor starts llama-server in router mode and talks to it. The engine
// listens on a private socket and demands a key that changes with every start,
// so that other users of the computer cannot reach it past this program.
package motor

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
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
	"strings"
	"syscall"
	"time"

	"kiserver/internal/core"
	"kiserver/internal/hardware"
)

// Preset says how a model is started.
type Preset struct {
	ID, Path string
	Devices  []string // empty: processor only
	Split    []string // share of each device
	RPC      []string // addresses of cards of other computers, the devices RPC0, RPC1 …
	Context  int
	Table    bool // has a large table that is looked up, it stays in the system memory
	Ahead    int  // tokens that an extra layer guesses, 0: none
}

// Motor is the connection to a running router. Use Start or Connect.
type Motor struct {
	dir, key string
	http     *http.Client
	Exited   chan struct{} // closed when the engine is gone
}

const (
	socketName = "motor.sock"
	keyName    = "motor.key"
	presetName = "modelle.ini"
	logName    = "motor.log"
	// CardsName is what vulkaninfo says about the cards. Only the engine may
	// touch the cards, so it asks and the server reads.
	CardsName = "karten.txt"
)

func client(dir, key string) *Motor {
	return &Motor{dir: dir, key: key, Exited: make(chan struct{}), http: &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(dir, socketName))
	}}}}
}

// Prepare creates key and empty model list in dir and returns the command for
// the router. mode is the access right of the files that the server also needs.
func Prepare(ctx context.Context, bin, dir string, mode os.FileMode) (*exec.Cmd, string, error) {
	socket := filepath.Join(dir, socketName)
	if len(socket) > 100 {
		return nil, "", fmt.Errorf("the folder name %s is too long for a socket", dir)
	}
	extra, err := switches(filepath.Dir(bin))
	if err != nil {
		return nil, "", err
	}
	os.Remove(socket) // left over from a crash, missing is fine
	key := rand.Text()
	ask, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cards, err := exec.CommandContext(ask, "vulkaninfo").Output()
	if err != nil {
		log.Printf("vulkaninfo: %v", err) // the server then assumes the order of the slots
	}
	for name, text := range map[string]string{presetName: "version = 1\n", CardsName: string(cards), keyName: key} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			return nil, "", err
		}
		if err := os.Chmod(path, mode); err != nil { // independent of the umask
			return nil, "", err
		}
	}
	c := exec.CommandContext(ctx, bin, "--host", socket, "--models-preset", filepath.Join(dir, presetName), "--no-models-autoload", "--models-max", "0", "--offline", "--no-ui")
	// Only what the engine needs; secrets of this program stay out.
	c.Env = []string{"LLAMA_API_KEY=" + key, "HOME=" + dir, "PATH=/usr/bin", "LD_LIBRARY_PATH=" + filepath.Dir(bin)}
	c.Env = append(c.Env, extra...)
	c.Cancel = func() error { return c.Process.Signal(syscall.SIGTERM) }
	c.WaitDelay = 10 * time.Second
	c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	return c, key, nil
}

// Start launches bin as a child and waits until it answers. dir must be private.
func Start(ctx context.Context, bin, dir string) (*Motor, error) {
	cmd, key, err := Prepare(ctx, bin, dir, 0o600)
	if err != nil {
		return nil, err
	}
	logFile, err := os.OpenFile(filepath.Join(dir, logName), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	defer logFile.Close() // the child keeps its own copy
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("engine: %w", err)
	}
	m := client(dir, key)
	go func() {
		err := cmd.Wait()
		if ctx.Err() == nil {
			log.Printf("engine ended unexpectedly: %v, see %s", err, logFile.Name())
		}
		close(m.Exited)
	}()
	for range 100 {
		if _, err := m.Status(ctx); err == nil {
			return m, nil
		}
		select {
		case <-m.Exited:
			return nil, fmt.Errorf("%w: see %s", core.ErrEngine, logFile.Name())
		case <-time.After(200 * time.Millisecond):
		}
	}
	cmd.Process.Signal(syscall.SIGTERM)
	return nil, fmt.Errorf("%w: no answer, see %s", core.ErrEngine, logFile.Name())
}

// Connect uses an engine that runs as a service of its own under another user.
// Models of an earlier connection go on when keep knows them. All others are
// unloaded, so that nothing runs unseen.
func Connect(ctx context.Context, dir string, keep func(id string) bool) (*Motor, error) {
	key, err := ReadShared(dir, keyName)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", core.ErrEngine, err)
	}
	m := client(dir, string(key))
	models, err := m.Status(ctx)
	if err != nil {
		return nil, err
	}
	for id, status := range models {
		if status != "unloaded" && status != "failed" && (status != "loaded" || !keep(id)) {
			if err := m.Unload(ctx, id); err != nil {
				return nil, err
			}
		}
	}
	go func() {
		defer close(m.Exited)
		for failures := 0; failures < 3; {
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
			if now, err := ReadShared(dir, keyName); err != nil || string(now) != string(key) {
				return // the service has started again
			}
			if m.alive(ctx) {
				failures = 0
			} else {
				failures++
			}
		}
	}()
	return m, nil
}

// ReadShared reads a file that the engine has written: at most 4 MiB, no links.
func ReadShared(dir, name string) ([]byte, error) {
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a normal file", name)
	}
	return io.ReadAll(io.LimitReader(f, 4<<20))
}

func (m *Motor) alive(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := m.request(ctx, "GET", "/health", nil)
	if err != nil {
		return false
	}
	res.Body.Close()
	return true
}

// WritePresets replaces the list of models of the engine.
func (m *Motor) WritePresets(presets []Preset) error {
	var b strings.Builder
	b.WriteString("version = 1\n\n[*]\nparallel = 1\ncache-ram = 512\n")
	for _, p := range presets {
		if strings.ContainsAny(p.ID+p.Path, "\n\r[]") {
			return core.ErrBadRequest
		}
		fmt.Fprintf(&b, "\n[%s]\nmodel = %s\nctx-size = %d\n", p.ID, p.Path, p.Context)
		if len(p.RPC) > 0 {
			fmt.Fprintf(&b, "rpc = %s\n", strings.Join(p.RPC, ","))
		}
		if len(p.Devices) == 0 {
			b.WriteString("device = none\n")
		} else {
			fmt.Fprintf(&b, "device = %s\ntensor-split = %s\nn-gpu-layers = all\n", strings.Join(p.Devices, ","), strings.Join(p.Split, ","))
		}
		if p.Ahead > 0 {
			fmt.Fprintf(&b, "spec-type = draft-mtp\nspec-draft-n-max = %d\n", p.Ahead)
		}
		if p.Table {
			b.WriteString("load-mode = none\nlazy-mode = off\noverride-tensor = per_layer_token_embd=CPU\n")
		}
	}
	// The file exists since Prepare. It is not created here and links are refused,
	// because the engine owns the folder and is not trusted.
	f, err := os.OpenFile(filepath.Join(m.dir, presetName), os.O_WRONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		f.Close()
		return errors.New("the list of models is not a normal file")
	}
	if err := f.Truncate(0); err != nil {
		f.Close()
		return err
	}
	_, err = f.WriteString(b.String())
	return errors.Join(err, f.Close())
}

func (m *Motor) request(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var in io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		in = bytes.NewReader(b)
	}
	r, err := http.NewRequestWithContext(ctx, method, "http://motor"+path, in)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Authorization", "Bearer "+m.key)
	res, err := m.http.Do(r)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		text, _ := io.ReadAll(io.LimitReader(res.Body, 2000)) // only for the message
		res.Body.Close()
		return nil, fmt.Errorf("%w: %s %s: %s", KindOf(text), res.Status, path, text)
	}
	return res, nil
}

// Status returns the state of every model: unloaded, loading, loaded or failed.
func (m *Motor) Status(ctx context.Context) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := m.request(ctx, "GET", "/models?reload=1", nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var list struct {
		Data []struct {
			ID     string `json:"id"`
			Status struct {
				Value  string `json:"value"`
				Failed bool   `json:"failed"`
			} `json:"status"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&list); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, d := range list.Data {
		out[d.ID] = d.Status.Value
		if d.Status.Failed {
			out[d.ID] = "failed"
		}
	}
	return out, nil
}

// Load starts a model and reports the progress from 0 to 1 until it is ready.
func (m *Motor) Load(ctx context.Context, id string, progress func(float64)) error {
	watch, stop := context.WithCancel(ctx)
	defer stop()
	events, err := m.request(watch, "GET", "/models/sse", nil)
	if err != nil {
		return err
	}
	defer events.Body.Close()
	res, err := m.request(ctx, "POST", "/models/load", map[string]string{"model": id})
	if err != nil {
		return err
	}
	res.Body.Close()
	return Lines(events.Body, func(data []byte) (bool, error) {
		var e struct {
			Model string `json:"model"`
			Data  struct {
				Status   string `json:"status"`
				Progress struct {
					Value float64 `json:"value"`
				} `json:"progress"`
			} `json:"data"`
		}
		if json.Unmarshal(data, &e) != nil || e.Model != id {
			return false, nil // events of other kinds and models
		}
		switch e.Data.Status {
		case "loading":
			progress(e.Data.Progress.Value)
		case "loaded":
			return true, nil
		case "unloaded":
			return true, core.ErrModel
		}
		return false, nil
	})
}

// Check lets a loaded model write one word. The engine also reports a model as
// loaded when a card has failed on the way.
func (m *Motor) Check(ctx context.Context, id string) error {
	limited, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	_, err := m.Chat(limited, id, []core.Message{{Role: "user", Text: "Hallo"}}, map[string]any{"max_tokens": 1, "cache_prompt": false}, func(string, string) {})
	if err != nil && ctx.Err() == nil {
		return fmt.Errorf("%w: %v", core.ErrCards, err)
	}
	return err
}

// Unload stops a model and waits until its memory is free.
func (m *Motor) Unload(ctx context.Context, id string) error {
	res, err := m.request(ctx, "POST", "/models/unload?wait=1", map[string]string{"model": id})
	if err != nil {
		return err
	}
	return res.Body.Close()
}

// KindOf tells a failed card and a full conversation from other troubles of the engine by its message.
func KindOf(message []byte) error {
	if bytes.Contains(message, []byte("Compute error")) {
		return core.ErrCards
	}
	if bytes.Contains(message, []byte("exceed_context_size")) || bytes.Contains(message, []byte("available context size")) {
		return core.ErrTooLong
	}
	return core.ErrEngine
}

// Speed is measured by the engine itself.
type Speed struct {
	Read  float64 `json:"prompt_per_second"`
	Write float64 `json:"predicted_per_second"`
	// Tokens of the request, when the other side counts them.
	In, Out int64 `json:"-"`
}

// Chat sends messages and passes on the answer piece by piece. extra are
// additional fields of the request, for example max_tokens.
func (m *Motor) Chat(ctx context.Context, id string, messages []core.Message, extra map[string]any, out func(kind, text string)) (Speed, error) {
	body := map[string]any{"model": id, "messages": messages, "stream": true}
	for k, v := range extra {
		body[k] = v
	}
	res, err := m.request(ctx, "POST", "/v1/chat/completions?autoload=false", body)
	if err != nil {
		return Speed{}, err
	}
	defer res.Body.Close()
	return ReadStream(res.Body, out)
}

// Raw passes an OpenAI request through unchanged, for other programs.
func (m *Motor) Raw(ctx context.Context, body map[string]any) (*http.Response, error) {
	return m.request(ctx, "POST", "/v1/chat/completions?autoload=false", body)
}

// ReadStream understands the usual OpenAI stream, also of external providers.
func ReadStream(body io.Reader, out func(kind, text string)) (Speed, error) {
	var speed Speed
	err := Lines(body, func(data []byte) (bool, error) {
		if string(data) == "[DONE]" {
			return true, nil
		}
		var c struct {
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					Reasoning string `json:"reasoning_content"`
				} `json:"delta"`
			} `json:"choices"`
			Timings *Speed `json:"timings"`
			Usage   *struct {
				In  int64 `json:"prompt_tokens"`
				Out int64 `json:"completion_tokens"`
			} `json:"usage"`
			Error json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(data, &c); err != nil {
			return true, fmt.Errorf("%w: %v", core.ErrEngine, err)
		}
		if len(c.Error) > 0 {
			return true, fmt.Errorf("%w: %s", KindOf(c.Error), c.Error)
		}
		if c.Timings != nil {
			speed.Read, speed.Write = c.Timings.Read, c.Timings.Write
		}
		if c.Usage != nil {
			speed.In, speed.Out = c.Usage.In, c.Usage.Out
		}
		for _, ch := range c.Choices {
			if ch.Delta.Reasoning != "" {
				out("thinking", ch.Delta.Reasoning)
			}
			if ch.Delta.Content != "" {
				out("text", ch.Delta.Content)
			}
		}
		return false, nil
	})
	return speed, err
}

// Lines calls use for every "data:" line until it says stop. An end without
// stop is an error, because then the answer is incomplete.
func Lines(body io.Reader, use func([]byte) (stop bool, err error)) error {
	s := bufio.NewScanner(body)
	s.Buffer(nil, 4<<20)
	for s.Scan() {
		if data, ok := bytes.CutPrefix(s.Bytes(), []byte("data:")); ok {
			if stop, err := use(bytes.TrimSpace(data)); stop || err != nil {
				return err
			}
		}
	}
	if err := s.Err(); err != nil {
		return err
	}
	return errors.Join(core.ErrEngine, io.ErrUnexpectedEOF)
}

// NvidiaName is what nvidia-smi says about the cards, renewed all the time.
const NvidiaName = "nvidia.csv"

// WatchNvidia writes the readings of Nvidia cards into dir until ctx ends. It
// returns at once when there is no Nvidia driver.
func WatchNvidia(ctx context.Context, dir string, mode os.FileMode) {
	bin, err := exec.LookPath("nvidia-smi")
	if err != nil {
		return
	}
	path := filepath.Join(dir, NvidiaName)
	const calm, quiet = 5, 20 * time.Second
	for idle := 0; ctx.Err() == nil; {
		// Every question keeps a laptop card awake. So on battery a sleeping card is
		// left alone, and after some idle readings there is a pause to fall asleep in.
		battery := hardware.OnBattery("/")
		pause := 2 * time.Second
		if battery && hardware.NvidiaAsleep("/") {
			idle = 0
			select {
			case <-ctx.Done():
			case <-time.After(pause):
			}
			continue
		}
		ask, cancel := context.WithTimeout(ctx, 10*time.Second)
		out, err := exec.CommandContext(ask, bin, hardware.NvidiaQuery...).Output()
		cancel()
		if err != nil {
			out = nil // no old values when the driver does not answer
		}
		if err := errors.Join(os.WriteFile(path+".neu", out, mode), os.Chmod(path+".neu", mode), os.Rename(path+".neu", path)); err != nil {
			log.Printf("nvidia readings: %v", err)
		}
		if battery && hardware.NvidiaIdle(hardware.ParseNvidia(out)) {
			idle++
		} else {
			idle = 0
		}
		if idle >= calm {
			idle, pause = calm-1, quiet
		}
		select {
		case <-ctx.Done():
		case <-time.After(pause):
		}
	}
}

// OpenToGroup lets the group use the socket as soon as the router has made it.
func OpenToGroup(ctx context.Context, dir string) {
	for ctx.Err() == nil {
		if err := os.Chmod(filepath.Join(dir, socketName), 0o660); err == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
