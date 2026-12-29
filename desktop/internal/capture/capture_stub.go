//go:build !windows

package capture

import (
	"image"
	"image/color"
	"sync/atomic"
)

// stubCapturer provides a lightweight synthetic frame on headless Linux/macOS builds
// so tests, CI verification, and cross-platform development work out of the box.
type stubCapturer struct {
	width   int
	height  int
	counter atomic.Uint32
}

func New() Capturer {
	return &stubCapturer{width: 1280, height: 720}
}

func (c *stubCapturer) Size() (int, int) {
	return c.width, c.height
}

func (c *stubCapturer) Capture() (*image.RGBA, error) {
	tick := int(c.counter.Add(1))
	img := image.NewRGBA(image.Rect(0, 0, c.width, c.height))
	bg := color.RGBA{R: 18, G: 24, B: 38, A: 255}
	accent := color.RGBA{R: 15, G: 98, B: 254, A: 255}
	for y := 0; y < c.height; y++ {
		for x := 0; x < c.width; x++ {
			img.SetRGBA(x, y, bg)
		}
	}
	barX := (tick * 12) % (c.width - 120)
	for y := c.height/2 - 12; y < c.height/2+12; y++ {
		for x := barX; x < barX+120; x++ {
			img.SetRGBA(x, y, accent)
		}
	}
	return img, nil
}
