package host

import (
	"fmt"
	"io"
	"testing"
	"time"
)

// The speed must also be shown for agents and programs, not only for the chat.
func TestTurnMeasuresSpeed(t *testing.T) {
	r, w := io.Pipe()
	var shown []float64
	left := false
	body := &turn{ReadCloser: r, leave: func() { left = true }, show: func(v float64) { shown = append(shown, v) }}
	go func() {
		for range 40 {
			io.WriteString(w, "data: {\"a\"")
			io.WriteString(w, ":1}\n\n") // a line may arrive in parts
			time.Sleep(25 * time.Millisecond)
		}
		w.Close()
	}()
	if _, err := io.ReadAll(body); err != nil {
		t.Fatal(err)
	}
	body.Close()
	if body.tokens != 40 || !left || len(shown) == 0 {
		t.Fatalf("tokens %d, left %v, shown %d times", body.tokens, left, len(shown))
	}
	if v := shown[len(shown)-1]; v < 15 || v > 42 {
		t.Fatalf("speed %.1f, want at most 40", v)
	}
}

// With guessing ahead a piece contains several tokens. The engine counts them.
func TestTurnBelievesTheEngine(t *testing.T) {
	r, w := io.Pipe()
	var last float64
	body := &turn{ReadCloser: r, leave: func() {}, show: func(v float64) { last = v }}
	go func() {
		for i := range 30 {
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"\\\"predicted_n\\\": 9999\"}}],\"timings\":{\"predicted_n\": %d,\"predicted_ms\":1}}\n\n", 3*(i+1))
			time.Sleep(25 * time.Millisecond)
		}
		io.WriteString(w, "data: [DONE]\n\n")
		w.Close()
	}()
	if _, err := io.ReadAll(body); err != nil {
		t.Fatal(err)
	}
	if body.tokens != 90 || last < 45 || last > 126 {
		t.Errorf("%d tokens, %.1f per second", body.tokens, last)
	}
}
