package capture

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
)

// ErrNoChange indicates the OS display surface has not changed since the last capture.
var ErrNoChange = errors.New("screen unchanged")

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

// TilePatch represents one changed rectangular region encoded as JPEG.
type TilePatch struct {
	X    int
	Y    int
	W    int
	H    int
	JPEG []byte
}

// TileEncoder compares incoming frames against the previous frame on a fixed tile grid
// and encodes only the dirty tiles (falling back to a full-frame JPEG on first frame,
// resolution change, or when more than 55% of tiles changed).
type TileEncoder struct {
	tileSize   int
	prevW      int
	prevH      int
	prevHashes []uint64
}

func NewTileEncoder(tileSize int) *TileEncoder {
	if tileSize < 32 {
		tileSize = 128
	}
	return &TileEncoder{tileSize: tileSize}
}

func (e *TileEncoder) Reset() {
	e.prevW = 0
	e.prevH = 0
	e.prevHashes = nil
}

// Encode returns either:
//   - changed=false when no tile changed
//   - isFull=true with fullJPG when sending a full frame
//   - isFull=false with tiles when sending dirty tile patches
func (e *TileEncoder) Encode(img *image.RGBA, scale float64, quality int, forceFull bool) (changed bool, isFull bool, fullW, fullH int, fullJPG []byte, tiles []TilePatch, err error) {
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
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return false, false, 0, 0, nil, nil, nil
	}

	ts := e.tileSize
	cols := (w + ts - 1) / ts
	rows := (h + ts - 1) / ts
	totalTiles := cols * rows

	needFull := forceFull || e.prevW != w || e.prevH != h || len(e.prevHashes) != totalTiles
	curHashes := make([]uint64, totalTiles)

	type dirtyRect struct {
		idx, x, y, tw, th int
	}
	var dirty []dirtyRect

	for r := 0; r < rows; r++ {
		ty := r * ts
		th := ts
		if ty+th > h {
			th = h - ty
		}
		for c := 0; c < cols; c++ {
			tx := c * ts
			tw := ts
			if tx+tw > w {
				tw = w - tx
			}
			idx := r*cols + c
			hv := hashTileRGBA(src, tx, ty, tw, th)
			curHashes[idx] = hv
			if needFull || e.prevHashes[idx] != hv {
				dirty = append(dirty, dirtyRect{idx: idx, x: tx, y: ty, tw: tw, th: th})
			}
		}
	}

	if len(dirty) == 0 && !needFull {
		return false, false, w, h, nil, nil, nil
	}

	e.prevW = w
	e.prevH = h
	e.prevHashes = curHashes

	if needFull || len(dirty)*100 > totalTiles*55 {
		var buf bytes.Buffer
		if encErr := jpeg.Encode(&buf, src, &jpeg.Options{Quality: quality}); encErr != nil {
			return false, false, 0, 0, nil, nil, encErr
		}
		return true, true, w, h, buf.Bytes(), nil, nil
	}

	tiles = make([]TilePatch, 0, len(dirty))
	var buf bytes.Buffer
	for _, d := range dirty {
		buf.Reset()
		sub := src.SubImage(image.Rect(b.Min.X+d.x, b.Min.Y+d.y, b.Min.X+d.x+d.tw, b.Min.Y+d.y+d.th))
		if encErr := jpeg.Encode(&buf, sub, &jpeg.Options{Quality: quality}); encErr != nil {
			return false, false, 0, 0, nil, nil, encErr
		}
		jb := make([]byte, buf.Len())
		copy(jb, buf.Bytes())
		tiles = append(tiles, TilePatch{
			X:    d.x,
			Y:    d.y,
			W:    d.tw,
			H:    d.th,
			JPEG: jb,
		})
	}
	return true, false, w, h, nil, tiles, nil
}

func hashTileRGBA(img *image.RGBA, x, y, w, h int) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	var hash uint64 = offset64
	pix := img.Pix
	stride := img.Stride
	// Sample every 2nd pixel across every 2nd row for ultra-fast change detection (<0.2ms for 1080p)
	for row := y; row < y+h; row += 2 {
		rowOff := row * stride
		for col := x; col < x+w; col += 2 {
			i := rowOff + col*4
			v := uint64(pix[i]) | (uint64(pix[i+1]) << 8) | (uint64(pix[i+2]) << 16)
			hash ^= v
			hash *= prime64
		}
	}
	return hash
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
