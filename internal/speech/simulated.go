package speech

import (
	"context"
	"math"
	"time"
)

// Simulated hears the same sentence every time and hums instead of speaking, so
// that the page can be tried without cards.
type Simulated struct{ Wait time.Duration }

// Ready implements Engine.
func (Simulated) Ready(context.Context) error { return nil }

// Run implements Engine.
func (s Simulated) Run(ctx context.Context, _ string, news func(part string)) error {
	for _, part := range []string{Hears, Speaks} {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(s.Wait):
			news(part)
		}
	}
	<-ctx.Done()
	return ctx.Err()
}

// Hear implements Engine.
func (Simulated) Hear(context.Context, []byte) (string, error) {
	return "Das ist ein simulierter Satz.", nil
}

// Speak implements Engine: a tone for every letter, in the length of speech.
func (Simulated) Speak(ctx context.Context, text, _ string, out func([]byte) error) error {
	const step = SpeakRate / 15
	for i, letter := range []rune(text) {
		b := make([]byte, 0, 2*step)
		for n := range step {
			swell := math.Sin(math.Pi * float64(n) / step)
			if letter == ' ' {
				swell = 0
			}
			v := int16(5000 * swell * math.Sin(2*math.Pi*float64(130+letter%12*9)*float64(i*step+n)/SpeakRate))
			b = append(b, byte(v), byte(v>>8))
		}
		if err := out(b); err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return nil
}

// End implements Engine.
func (Simulated) End(context.Context) error { return nil }
