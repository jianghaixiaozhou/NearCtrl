package capture

import (
	"bytes"
	"image"
	"image/jpeg"
)

// MonitorInfo describes an available physical display.
type MonitorInfo struct {
	Index   int    `json:"index"`
	Name    string `json:"name"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Primary bool   `json:"primary"`
}

// Capturer captures the active display as an RGBA image.
type Capturer interface {
	Capture() (*image.RGBA, error)
	Size() (int, int)
}

// MultiMonitorCapturer is optionally implemented by OS capturers supporting multiple displays.
// Index -1 selects the full virtual desktop spanning all monitors.
type MultiMonitorCapturer interface {
	Monitors() []MonitorInfo
	ActiveMonitor() int
	SelectMonitor(index int) MonitorInfo
	ActiveBounds() (x, y, w, h int)
}

// EncodeJPEG scales the image if scale < 1.0 and encodes it to JPEG bytes.
func EncodeJPEG(img *image.RGBA, scale float64, quality int) (width, height int, data []byte, err error) {
	if quality < 20 {
		quality = 20
	}
	if quality > 95 {
		quality = 95
	}
	src := img
	if scale > 0.2 && scale < 0.99 {
		src = downscaleNearest(img, scale)
	}
	bounds := src.Bounds()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: quality}); err != nil {
		return 0, 0, nil, err
	}
	return bounds.Dx(), bounds.Dy(), buf.Bytes(), nil
}

func downscaleNearest(src *image.RGBA, scale float64) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dw := int(float64(sw) * scale)
	dh := int(float64(sh) * scale)
	if dw < 160 {
		dw = 160
	}
	if dh < 90 {
		dh = 90
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		sy := y * sh / dh
		srcRow := sy * src.Stride
		dstRow := y * dst.Stride
		for x := 0; x < dw; x++ {
			sx := x * sw / dw
			si := srcRow + sx*4
			di := dstRow + x*4
			dst.Pix[di+0] = src.Pix[si+0]
			dst.Pix[di+1] = src.Pix[si+1]
			dst.Pix[di+2] = src.Pix[si+2]
			dst.Pix[di+3] = 255
		}
	}
	return dst
}
