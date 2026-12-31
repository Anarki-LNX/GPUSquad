package speech

// The two programs. Both are started with a list of what they need and nothing
// else. What they write is only shown when they fail: while people talk, it could
// contain words.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/coder/websocket"
)

// find returns the one file that fits. Archives have a folder with their version
// in the name, which nobody needs to know here.
func find(dir, pattern string) (string, error) {
	list, _ := filepath.Glob(filepath.Join(dir, pattern)) // the patterns are valid
	if len(list) != 1 {
		return "", fmt.Errorf("%w: %s", ErrMissing, pattern)
	}
	return list[0], nil
}

// files are the parts of the module, see modul.json.
type files struct{ hear, speak, encoder, decoder, joiner, tokens, model, sound string }

func locate(dir string) (f files, err error) {
	for pattern, into := range map[string]*string{
		"hoeren/programm/*/bin/sherpa-onnx-offline-websocket-server": &f.hear,
		"hoeren/modell/*/encoder.int8.onnx":                          &f.encoder,
		"hoeren/modell/*/decoder.int8.onnx":                          &f.decoder,
		"hoeren/modell/*/joiner.int8.onnx":                           &f.joiner,
		"hoeren/modell/*/tokens.txt":                                 &f.tokens,
		"sprechen/programm/*/llama-server":                           &f.speak,
		"sprechen/ZONOS3-Mini-Q8_0.gguf":                             &f.model,
		"sprechen/mmproj-ZONOS3-Mini-F32.gguf":                       &f.sound,
	} {
		var one error
		*into, one = find(dir, pattern)
		err = errors.Join(err, one)
	}
	for _, p := range []string{f.hear, f.speak} {
		if s, e := os.Stat(p); err == nil && (e != nil || s.Mode()&0o111 == 0) {
			err = fmt.Errorf("%w: %s cannot be started", ErrMissing, filepath.Base(p))
		}
	}
	return f, err
}

// serious finds lines about a fault of a card or of the program itself.
var serious = regexp.MustCompile(`^(ggml_|terminate called|llama_model_load|error while loading)|vk::|ErrorDeviceLost|ErrorOutOfDeviceMemory`)

// tail keeps the last lines that a program has written.
type tail struct {
	mu    sync.Mutex
	lines []string
	busy  bool // people talk, from now on only faults are kept
}

func (t *tail) read(in io.Reader) {
	lines := bufio.NewReaderSize(in, 4096)
	for {
		b, cut, err := lines.ReadLine()
		if err != nil {
			return
		}
		t.mu.Lock()
		if !cut && len(b) > 0 && (!t.busy || serious.Match(b)) {
			t.lines = append(t.lines[max(0, len(t.lines)-11):], string(b))
		}
		t.mu.Unlock()
	}
}

func (t *tail) quiet() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.busy, t.lines = true, nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.Join(t.lines, " | ")
}

// child is one running program.
type child struct {
	name string
	tail tail
	gone chan struct{} // closed when it has ended
}

// launch starts a program that ends with ctx.
func launch(ctx context.Context, name, bin, libs string, env []string, args ...string) (*child, error) {
	c := exec.CommandContext(ctx, bin, args...)
	c.Env = append([]string{"LD_LIBRARY_PATH=" + libs, "PATH=/usr/bin", "HOME=/tmp"}, env...)
	c.Dir = "/"
	c.Cancel = func() error { return c.Process.Signal(syscall.SIGTERM) }
	c.WaitDelay = 5 * time.Second
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	c.Stdout, c.Stderr = w, w
	err = c.Start()
	w.Close()
	if err != nil {
		r.Close()
		return nil, fmt.Errorf("%w: %s: %v", ErrFailed, name, err)
	}
	p := &child{name: name, gone: make(chan struct{})}
	read := make(chan struct{})
	go func() { p.tail.read(r); close(read) }()
	go func() {
		err := c.Wait()
		if ctx.Err() == nil {
			select { // its last words may still be on the way
			case <-read:
			case <-time.After(time.Second):
			}
			log.Printf("%s has ended: %v: %s", name, err, &p.tail)
		}
		r.Close()
		close(p.gone)
	}()
	return p, nil
}

// until asks again and again whether a program is ready.
func (p *child) until(ctx context.Context, ready func() bool) error {
	for !ready() {
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: %s was not ready in time: %s", ErrFailed, p.name, &p.tail)
		case <-p.gone:
			return fmt.Errorf("%w: %s has ended", ErrFailed, p.name)
		case <-time.After(100 * time.Millisecond):
		}
	}
	return nil
}

// ear is the program that listens. It only knows TCP, in a network where nobody
// else is.
type ear struct{ address string }

func startEar(ctx context.Context, f files) (*child, ear, error) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, ear{}, err
	}
	address := l.Addr().String()
	l.Close() // it has no way to take over the socket
	_, port, _ := net.SplitHostPort(address)
	p, err := launch(ctx, "listening", f.hear, filepath.Join(filepath.Dir(f.hear), "../lib"), nil,
		"--port="+port, "--num-work-threads=1", "--num-threads=4", "--max-batch-size=1", "--max-utterance-length="+strconv.Itoa(longest+1),
		"--log-file=/dev/null", "--model-type=nemo_transducer", "--encoder="+f.encoder, "--decoder="+f.decoder, "--joiner="+f.joiner, "--tokens="+f.tokens)
	return p, ear{address}, err
}

func (e ear) ready() bool {
	c, err := net.DialTimeout("tcp4", e.address, time.Second)
	if err != nil {
		return false
	}
	return c.Close() == nil
}

// hear sends a recording and waits for the words.
func (e ear) hear(ctx context.Context, sound []byte) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws://"+e.address, nil)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer c.CloseNow()
	c.SetReadLimit(1 << 20)
	n := len(sound) / 2
	b := make([]byte, 8, 8+4*n) // rate, bytes that follow, then numbers from -1 to 1
	binary.LittleEndian.PutUint32(b, HearRate)
	binary.LittleEndian.PutUint32(b[4:], uint32(4*n))
	for i := range n {
		v := float32(int16(binary.LittleEndian.Uint16(sound[2*i:]))) / 32768
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
	}
	if err := c.Write(ctx, websocket.MessageBinary, b); err != nil {
		return "", fmt.Errorf("%w: %v", ErrFailed, err)
	}
	_, answer, err := c.Read(ctx)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrFailed, err)
	}
	var a struct{ Text string }
	if err := json.Unmarshal(answer, &a); err != nil {
		return "", fmt.Errorf("%w: no words: %v", ErrFailed, err)
	}
	c.Write(ctx, websocket.MessageText, []byte("Done")) // it then closes in peace
	return strings.Join(strings.Fields(a.Text), " "), nil
}

// mouth is the program that speaks.
type mouth struct{ http *http.Client }

func startMouth(ctx context.Context, f files, socket, device string) (*child, mouth, error) {
	os.Remove(socket) // left over, missing is fine
	var env []string
	if cache := os.Getenv("XDG_CACHE_HOME"); cache != "" {
		env = append(env, "XDG_CACHE_HOME="+cache)
	}
	p, err := launch(ctx, "the voice", f.speak, filepath.Dir(f.speak), env, "--host", socket, "--model", f.model, "--mmproj", f.sound,
		"--device", device, "--n-gpu-layers", "all", "--ctx-size", "8192", "--parallel", "1", "--threads", "2", "--threads-http", "2", "--offline", "--no-ui", "--no-slots")
	return p, mouth{&http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}}}, err
}

func (m mouth) ready() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	r, _ := http.NewRequestWithContext(ctx, "GET", "http://voice/health", nil) // the address is valid
	res, err := m.http.Do(r)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}

// speak passes on the sound while it is being made.
func (m mouth) speak(ctx context.Context, text, lang string, out func([]byte) error) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	body, err := json.Marshal(map[string]any{"input": text, "voice": voices[lang], "lang": lang, "stream": true, "response_format": "pcm16"})
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, "POST", "http://voice/tts", bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	res, err := m.http.Do(r)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()
	kind, about, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if res.StatusCode != http.StatusOK || kind != "audio/pcm" || about["rate"] != strconv.Itoa(SpeakRate) || !slices.Contains([]string{"", "1"}, about["channels"]) {
		return fmt.Errorf("%w: the voice answers %s, %s", ErrFailed, res.Status, res.Header.Get("Content-Type"))
	}
	return pass(res.Body, out)
}

// pass hands on whole numbers only: half of one would turn the rest into noise.
func pass(in io.Reader, out func([]byte) error) error {
	b, have := make([]byte, 16<<10), 0
	for {
		n, err := in.Read(b[have:])
		have += n
		if even := have &^ 1; even > 0 {
			if err := out(b[:even]); err != nil {
				return err
			}
			have = copy(b, b[even:have])
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: %v", ErrFailed, err)
		}
	}
}
