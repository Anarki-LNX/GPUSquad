package speech

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"kiserver/internal/module"
)

const (
	// quietTime is how long the service stays after the last question. It is
	// small while nobody talks: the programs only run as long as Run does.
	quietTime = time.Minute
	// startTime is enough for a slow disk.
	startTime = 3 * time.Minute
)

// Direct starts the two programs itself. Dir contains what the module brings.
type Direct struct {
	Dir string

	mu    sync.Mutex
	ear   *ear // nil: not ready
	mouth *mouth
	alone chan struct{} // held by the one who runs
}

// NewDirect uses the files in dir.
func NewDirect(dir string) *Direct { return &Direct{Dir: dir, alone: make(chan struct{}, 1)} }

// Ready implements Engine.
func (d *Direct) Ready(context.Context) error {
	_, err := locate(d.Dir)
	return err
}

// Run implements Engine.
func (d *Direct) Run(ctx context.Context, card string, news func(part string)) error {
	if !device.MatchString(card) {
		return errJob
	}
	f, err := locate(d.Dir)
	if err != nil {
		return err
	}
	select {
	case d.alone <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-d.alone }()
	work, err := os.MkdirTemp("", "stimme-") // only this account may enter it
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	ctx, cancel := context.WithCancel(ctx)
	defer func() {
		d.mu.Lock()
		d.ear, d.mouth = nil, nil
		d.mu.Unlock()
	}()
	hearing, e, err := startEar(ctx, f)
	if err != nil {
		cancel()
		return err
	}
	defer func() { <-hearing.gone }() // only then the memory is free
	defer cancel()
	speaking, m, err := startMouth(ctx, f, filepath.Join(work, "s.sock"), card)
	if err != nil {
		return err
	}
	defer func() { <-speaking.gone }()
	defer cancel()

	starting, stop := context.WithTimeout(ctx, startTime)
	defer stop()
	ready := make(chan error, 2)
	go func() {
		err := hearing.until(starting, e.ready)
		if err == nil {
			hearing.tail.quiet()
			d.mu.Lock()
			d.ear = &e
			d.mu.Unlock()
		}
		ready <- err
	}()
	go func() {
		err := speaking.until(starting, m.ready)
		if err == nil { // the first sentence takes seconds longer, so nobody shall wait for it
			err = m.speak(starting, "Hallo, ich bin bereit.", "de", func([]byte) error { return nil })
		}
		if err == nil {
			speaking.tail.quiet()
			d.mu.Lock()
			d.mouth = &m
			d.mu.Unlock()
		}
		ready <- err
	}()
	var told [2]bool
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-hearing.gone:
			return fmt.Errorf("%w: listening has ended", ErrFailed)
		case <-speaking.gone:
			return fmt.Errorf("%w: the voice has ended", ErrFailed)
		case err := <-ready:
			if err != nil {
				return err
			}
			d.mu.Lock()
			now := [2]bool{d.ear != nil, d.mouth != nil}
			d.mu.Unlock()
			for i, part := range []string{Hears, Speaks} {
				if now[i] && !told[i] {
					told[i] = true
					news(part)
				}
			}
		}
	}
}

// Hear implements Engine.
func (d *Direct) Hear(ctx context.Context, sound []byte) (string, error) {
	if len(sound) == 0 || len(sound)%2 != 0 || len(sound) > MaxSound {
		return "", errJob
	}
	d.mu.Lock()
	e := d.ear
	d.mu.Unlock()
	if e == nil {
		return "", fmt.Errorf("%w: nobody listens", ErrFailed)
	}
	return e.hear(ctx, sound)
}

// Speak implements Engine.
func (d *Direct) Speak(ctx context.Context, text, lang string, out func([]byte) error) error {
	if text == "" || len(text) > 2*longPiece || !Known(lang) {
		return errJob
	}
	d.mu.Lock()
	m := d.mouth
	d.mu.Unlock()
	if m == nil {
		return fmt.Errorf("%w: nobody speaks", ErrFailed)
	}
	return m.speak(ctx, text, lang, out)
}

// news is one line of the answer to /run.
type news struct {
	Part  string `json:"part,omitempty"`
	Error string `json:"error,omitempty"`
}

// Serve answers at the socket. The programs run as long as the server holds the
// connection of /run: when the server ends or starts again, they end too.
func Serve(ctx context.Context, l net.Listener, d *Direct) error {
	var mu sync.Mutex
	stop := func() {}
	refuse := func(w http.ResponseWriter, err error) {
		code := http.StatusServiceUnavailable
		if errors.Is(err, errJob) {
			code = http.StatusBadRequest
		}
		http.Error(w, err.Error(), code)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		if err := d.Ready(r.Context()); err != nil {
			refuse(w, err)
		}
	})
	mux.HandleFunc("POST /run", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		mu.Lock()
		stop() // there is only one server, so the one before is over
		stop = cancel
		mu.Unlock()
		out, e := http.NewResponseController(w), json.NewEncoder(w)
		out.Flush()
		if err := d.Run(ctx, r.URL.Query().Get("device"), func(part string) {
			e.Encode(news{Part: part}) // a closed connection ends the request on its own
			out.Flush()
		}); err != nil && ctx.Err() == nil {
			log.Print(err)
			e.Encode(news{Error: err.Error()})
		}
	})
	mux.HandleFunc("POST /rest", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		stop()
		mu.Unlock()
		select { // whoever ran is gone when its place is free
		case d.alone <- struct{}{}:
			<-d.alone
		case <-r.Context().Done():
		}
	})
	mux.HandleFunc("POST /hear", func(w http.ResponseWriter, r *http.Request) {
		sound, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxSound))
		if err != nil {
			refuse(w, errJob)
			return
		}
		text, err := d.Hear(r.Context(), sound)
		if err != nil {
			refuse(w, err)
			return
		}
		json.NewEncoder(w).Encode(words{Text: text})
	})
	mux.HandleFunc("POST /speak", func(w http.ResponseWriter, r *http.Request) {
		var in words
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in) != nil {
			refuse(w, errJob)
			return
		}
		begun, out := false, http.NewResponseController(w)
		err := d.Speak(r.Context(), in.Text, in.Lang, func(sound []byte) error {
			begun = true
			if _, err := w.Write(sound); err != nil {
				return err
			}
			return out.Flush()
		})
		if err != nil && !begun {
			refuse(w, err)
		} else if err != nil {
			panic(http.ErrAbortHandler) // the other side must not take it for the end
		}
	})
	return module.Serve(ctx, l, mux, quietTime)
}

type words struct {
	Text string `json:"text"`
	Lang string `json:"lang,omitempty"`
}
