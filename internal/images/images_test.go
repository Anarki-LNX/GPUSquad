package images

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// setUp writes a small script in the place of the real program.
func setUp(t *testing.T, script string) Direct {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, models), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{painter, reader, decoder} {
		os.WriteFile(filepath.Join(dir, models, n), []byte("x"), 0o644)
	}
	os.WriteFile(filepath.Join(dir, Program), []byte("#!/bin/sh\n"+script), 0o755)
	return Direct{dir}
}

const paints = `for a; do [ "$l" = --prompt-file ] && p=$(cat "$a"); [ "$l" = -o ] && o=$a; l=$a; done
case "$*" in *geheim*) exit 3;; esac
printf '|=> | 1/8 - 20s/it\r|==> | 8/8 - 20s/it\n'
[ "$p" = "geheim" ] && printf '\211PNG%s' "$*" > "$o"`

var good = Job{Prompt: "geheim", Width: 1024, Height: 1024, Seed: 5, Paint: "vulkan3", Read: "vulkan4"}

func TestPaint(t *testing.T) {
	d := setUp(t, paints)
	socket := filepath.Join(t.TempDir(), "s")
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- Serve(ctx, l, d, time.Minute) }()
	r := Remote{socket}
	for range 100 {
		if r.Ready(ctx) == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	for name, p := range map[string]Painter{"direct": d, "service": r} {
		var steps []int
		png, err := p.Paint(ctx, good, func(n int) { steps = append(steps, n) })
		if err != nil || !strings.Contains(string(png), "diffusion=vulkan3,te=vulkan4") || fmt.Sprint(steps) != "[0 1 8]" {
			t.Errorf("%s: %q %v %v", name, png, steps, err)
		}
		bad := good
		bad.Paint = "vulkan3,x=cpu"
		if _, err := p.Paint(ctx, bad, func(int) {}); err == nil {
			t.Errorf("%s: only real cards may be named", name)
		}
	}
	if err := r.End(ctx); err != nil {
		t.Error(err)
	}
	if err := <-ended; err != nil || r.Ready(ctx) == nil {
		t.Error("switched off, the service has to end without a failure", err)
	}
}

func TestPaintFailsAndStops(t *testing.T) {
	if _, err := setUp(t, "echo no memory; exit 1").Paint(t.Context(), good, func(int) {}); !errors.Is(err, ErrFailed) {
		t.Errorf("failure: %v", err)
	}
	if _, err := (Direct{t.TempDir()}).Paint(t.Context(), good, func(int) {}); !errors.Is(err, ErrMissing) {
		t.Errorf("not set up: %v", err)
	}
	ctx, stop := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer stop()
	start := time.Now()
	if _, err := setUp(t, "exec sleep 30").Paint(ctx, good, func(int) {}); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 3*time.Second {
		t.Errorf("a stop must end the program: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "bild-*")); len(left) > 0 {
		t.Errorf("nothing may stay behind: %v", left)
	}
}
