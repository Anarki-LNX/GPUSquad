package speech

// The two programs of others are played by this test itself: it is started again
// through a small script and behaves the way their documentation says.

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestMain(m *testing.M) {
	switch os.Getenv("FAKE") {
	case "":
		os.Exit(m.Run())
	case "ear":
		fakeEar()
	case "mouth":
		fakeMouth()
	}
}

func note(line string) {
	f, err := os.OpenFile(os.Getenv("NOTES"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		fmt.Fprintln(f, line)
		f.Close()
	}
}

func mode() string { b, _ := os.ReadFile(os.Getenv("MODE")); return strings.TrimSpace(string(b)) }

// fakeEar speaks the protocol of sherpa-onnx-offline-websocket-server.
func fakeEar() {
	f := flag.NewFlagSet("ear", flag.ExitOnError)
	port := f.Int("port", 6006, "")
	for _, name := range []string{"num-work-threads", "num-threads", "max-batch-size", "max-utterance-length", "log-file", "model-type", "encoder", "decoder", "joiner", "tokens"} {
		f.String(name, "", "")
	}
	f.Parse(os.Args[1:])
	if mode() == "ear does not start" {
		fmt.Fprintln(os.Stderr, "no such model")
		os.Exit(1)
	}
	http.ListenAndServe(fmt.Sprintf("127.0.0.1:%d", *port), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		c.SetReadLimit(32 << 20)
		kind, b, err := c.Read(r.Context())
		if err != nil || kind != websocket.MessageBinary || len(b) < 8 || int(binary.LittleEndian.Uint32(b[4:])) != len(b)-8 || binary.LittleEndian.Uint32(b) != 16000 {
			c.Close(websocket.StatusNormalClosure, "wrong")
			return
		}
		fmt.Println("secret: size 1")
		loud := float32(0)
		for i := 8; i < len(b); i += 4 {
			loud = max(loud, math.Float32frombits(binary.LittleEndian.Uint32(b[i:])))
		}
		text := fmt.Sprintf(" %d Samples, laut %.1f ", (len(b)-8)/4, loud)
		if loud == 0 {
			text = ""
		}
		answer, _ := json.Marshal(map[string]any{"lang": "", "text": text, "tokens": []string{}})
		c.Write(r.Context(), websocket.MessageText, answer)
		c.Read(r.Context()) // Done
		c.CloseNow()
	}))
}

// fakeMouth speaks like llama-server with a model for /tts.
func fakeMouth() {
	arg := func(name string) string { return os.Args[slices.Index(os.Args, name)+1] }
	note("card " + arg("--device") + ", secrets " + os.Getenv("SECRET"))
	if mode() == "mouth does not start" {
		fmt.Fprintln(os.Stderr, "ggml_vulkan: no device")
		os.Exit(1)
	}
	l, err := net.Listen("unix", arg("--host"))
	if err != nil {
		os.Exit(2)
	}
	http.HandleFunc("GET /health", func(http.ResponseWriter, *http.Request) {})
	http.HandleFunc("POST /tts", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Input, Voice, Lang string
			Stream             bool
			Format             string `json:"response_format"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		note(in.Voice + " " + in.Lang + " " + in.Input)
		if !in.Stream || in.Format != "pcm16" {
			http.Error(w, "wrong", 400)
			return
		}
		w.Header().Set("Content-Type", "audio/pcm;rate=44100;encoding=signed-int;bits=16")
		for i := range 5 {
			w.Write([]byte{byte(i), 1, 2}) // odd pieces, as a network may cut them
			w.(http.Flusher).Flush()
			if i == 2 && strings.Contains(in.Input, "Absturz") {
				os.Exit(3)
			}
			if strings.Contains(in.Input, "endlos") {
				select {
				case <-r.Context().Done():
					note("stopped")
					return
				case <-time.After(5 * time.Second):
				}
			}
		}
		w.Write([]byte{9})
	})
	http.Serve(l, nil)
}

// setUp makes a folder like the one of the module and returns the side of the server.
func setUp(t *testing.T) (r Remote, notes func() string, mode func(string)) {
	t.Helper()
	dir, state := t.TempDir(), t.TempDir()
	t.Setenv("SECRET", "of the server")
	write := func(name, text string, mode os.FileMode) {
		path := filepath.Join(dir, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), mode)); err != nil {
			t.Fatal(err)
		}
	}
	script := func(who string) string {
		return fmt.Sprintf("#!/bin/sh\nFAKE=%s NOTES='%s/notes' MODE='%s/mode' exec '%s' \"$@\"\n", who, state, state, os.Args[0])
	}
	write("hoeren/programm/sherpa-1/bin/sherpa-onnx-offline-websocket-server", script("ear"), 0o755)
	write("sprechen/programm/llama-1/llama-server", script("mouth"), 0o755)
	for _, name := range []string{"hoeren/modell/p/encoder.int8.onnx", "hoeren/modell/p/decoder.int8.onnx", "hoeren/modell/p/joiner.int8.onnx", "hoeren/modell/p/tokens.txt", "sprechen/ZONOS3-Mini-Q8_0.gguf", "sprechen/mmproj-ZONOS3-Mini-F32.gguf"} {
		write(name, "x", 0o644)
	}
	r.Socket = filepath.Join(state, "s")
	l, err := net.Listen("unix", r.Socket)
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { ended <- Serve(ctx, l, NewDirect(dir)) }()
	t.Cleanup(func() {
		cancel()
		if err := <-ended; err != nil {
			t.Error(err)
		}
	})
	return r, func() string { b, _ := os.ReadFile(state + "/notes"); return string(b) }, func(m string) { os.WriteFile(state+"/mode", []byte(m), 0o600) }
}

// run holds the programs until the test ends or stop is called.
func run(t *testing.T, r Remote) (ready func(part string), stop func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	parts, ended := map[string]chan struct{}{Hears: make(chan struct{}), Speaks: make(chan struct{})}, make(chan error, 1)
	go func() { ended <- r.Run(ctx, "Vulkan2", func(part string) { close(parts[part]) }) }()
	stop = sync.OnceValue(func() error { cancel(); return <-ended })
	t.Cleanup(func() { stop() })
	return func(part string) {
		t.Helper()
		select {
		case <-parts[part]:
		case err := <-ended:
			t.Fatal(part, err)
		case <-time.After(20 * time.Second):
			t.Fatal("never ready: ", part)
		}
	}, stop
}

func quietly(t *testing.T) *bytes.Buffer {
	var b bytes.Buffer
	log.SetOutput(&b)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &b
}

func TestHearAndSpeak(t *testing.T) {
	log := quietly(t)
	r, notes, _ := setUp(t)
	if err := r.Ready(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Hear(t.Context(), []byte{1, 2}); !errors.Is(err, ErrFailed) {
		t.Error("nobody has started it", err)
	}
	if notes() != "" {
		t.Error("being ready must not start anything", notes())
	}
	ready, stop := run(t, r)
	ready(Hears)
	ready(Speaks)
	if n := notes(); n != "card Vulkan2, secrets \nWolfgang_de_M_1 de Hallo, ich bin bereit.\n" {
		t.Errorf("%q", n)
	}
	loud := bytes.Repeat([]byte{0, 0x40}, 16000)
	if text, err := r.Hear(t.Context(), loud); err != nil || text != "16000 Samples, laut 0.5" {
		t.Error(text, err)
	}
	if text, err := r.Hear(t.Context(), make([]byte, 3200)); err != nil || text != "" {
		t.Error("silence has no words", text, err)
	}
	for name, sound := range map[string][]byte{"nothing": {}, "half a number": {1, 2, 3}, "too long": make([]byte, MaxSound+2)} {
		if _, err := r.Hear(t.Context(), sound); err == nil {
			t.Error(name)
		}
	}
	if _, err := r.Hear(t.Context(), make([]byte, MaxSound-2)); err != nil {
		t.Error("the longest one", err)
	}
	var sound []byte
	if err := r.Speak(t.Context(), "Hello.", "en", func(b []byte) error {
		if len(b)%2 != 0 {
			t.Error("half a number")
		}
		sound = append(sound, b...)
		return nil
	}); err != nil || !bytes.Equal(sound, []byte{0, 1, 2, 1, 1, 2, 2, 1, 2, 3, 1, 2, 4, 1, 2, 9}) {
		t.Error(sound, err)
	}
	if !strings.Contains(notes(), "Rupert_en-British_M_1 en Hello.") {
		t.Error(notes())
	}
	for _, x := range [][2]string{{"", "de"}, {"Hallo", "fr"}, {strings.Repeat("x", 5000), "de"}} {
		if err := r.Speak(t.Context(), x[0], x[1], func([]byte) error { return nil }); err == nil {
			t.Errorf("%.20q", x)
		}
	}
	if err := stop(); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err := r.Hear(t.Context(), loud); err == nil {
		t.Error("it has ended")
	}
	if log.Len() != 0 {
		t.Error("nothing of this belongs into the log", log)
	}
}

func TestStopWhileSpeaking(t *testing.T) {
	r, notes, _ := setUp(t)
	ready, _ := run(t, r)
	ready(Speaks)
	ctx, cancel := context.WithCancel(t.Context())
	err := r.Speak(ctx, "Das geht endlos.", "de", func([]byte) error { cancel(); return nil })
	if err == nil {
		t.Error("it was stopped")
	}
	for range 100 {
		if strings.Contains(notes(), "stopped") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("the card still computes")
}

func TestCrashInTheMiddle(t *testing.T) {
	log := quietly(t)
	r, _, _ := setUp(t)
	ready, stop := run(t, r)
	ready(Speaks)
	if err := r.Speak(t.Context(), "Absturz mitten im Satz.", "de", func([]byte) error { return nil }); !errors.Is(err, ErrFailed) {
		t.Error("half a sentence is no sentence", err)
	}
	if err := stop(); err == nil {
		t.Error("the one who runs it has to know")
	}
	if strings.Contains(log.String(), "secret") || strings.Contains(log.String(), "Satz") {
		t.Error("words in the log", log)
	}
	ready, _ = run(t, r)
	ready(Speaks) // and again
}

func TestProgramsThatDoNotStart(t *testing.T) {
	log := quietly(t)
	r, _, mode := setUp(t)
	for _, m := range []string{"ear does not start", "mouth does not start"} {
		mode(m)
		if err := r.Run(t.Context(), "Vulkan0", func(string) {}); !errors.Is(err, ErrFailed) {
			t.Error(m, err)
		}
	}
	if !strings.Contains(log.String(), "no such model") || !strings.Contains(log.String(), "no device") {
		t.Error("the reason has to be in the log", log)
	}
	if err := r.Run(t.Context(), "Vulkan0 --api-key x", func(string) {}); err == nil {
		t.Error("only names of cards")
	}
	if err := (Remote{Socket: t.TempDir() + "/none"}).Ready(t.Context()); !errors.Is(err, ErrMissing) {
		t.Error(err)
	}
	if err := NewDirect(t.TempDir()).Ready(t.Context()); !errors.Is(err, ErrMissing) {
		t.Error(err)
	}
}

func TestLevel(t *testing.T) {
	if v := Level(nil); v != -100 {
		t.Error(v)
	}
	if v := Level(bytes.Repeat([]byte{0, 0x40}, 100)); math.Abs(v+6.02) > 0.01 {
		t.Error(v)
	}
}
