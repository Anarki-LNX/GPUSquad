package images

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"time"
)

// Simulated paints a colour gradient, so that the page can be tried without cards.
type Simulated struct{ Step time.Duration }

// Ready implements Painter.
func (Simulated) Ready(context.Context) error { return nil }

// Paint implements Painter.
func (s Simulated) Paint(ctx context.Context, j Job, step func(int)) ([]byte, error) {
	for n := range Steps + 1 {
		step(n)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(s.Step):
		}
	}
	m := image.NewRGBA(image.Rect(0, 0, j.Width/4, j.Height/4))
	for y := range m.Rect.Dy() {
		for x := range m.Rect.Dx() {
			m.Set(x, y, color.RGBA{uint8(x*200/m.Rect.Dx() + int(j.Seed%50)), uint8(y * 160 / m.Rect.Dy()), uint8(120 + j.Seed%100), 255})
		}
	}
	var b bytes.Buffer
	err := png.Encode(&b, m)
	return b.Bytes(), err
}
