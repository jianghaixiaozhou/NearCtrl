package video

import (
	"errors"
	"fmt"
	"image"
	"math"
	"sync"
	"time"

	kolovideo "github.com/ciranda-dev/kolo-video"
	"github.com/ciranda-dev/kolo-video/h264"
)

var ErrH264Unavailable = errors.New("h264 hardware/system encoder unavailable")

// EncodedPacket is a single H.264 Annex-B access unit.
type EncodedPacket struct {
	Data      []byte
	Keyframe  bool
	Timestamp time.Duration
	Duration  time.Duration
}

var (
	h264AvailOnce sync.Once
	h264AvailVal  bool
)

// H264Available reports whether the local OS provides a usable H.264 encoder
// (Windows Media Foundation or macOS VideoToolbox). Result is cached once and panic-safe.
func H264Available() bool {
	h264AvailOnce.Do(func() {
		defer func() {
			if r := recover(); r != nil {
				h264AvailVal = false
			}
		}()
		caps := h264.Capabilities()
		h264AvailVal = caps.Encode.Available
	})
	return h264AvailVal
}

// H264Encoder wraps kolo-video's OS-native H.264 encoder with automatic even-size
// scaling, Level 5.1 macroblock clamping, live bitrate adjustment, and seamless
// reconfiguration on resolution changes.
type H264Encoder struct {
	mu       sync.Mutex
	enc      *h264.Encoder
	width    int
	height   int
	fps      float64
	bitrate  int
	hardware bool
}

func NewH264Encoder() *H264Encoder {
	return &H264Encoder{}
}

func (e *H264Encoder) Hardware() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.hardware
}

func (e *H264Encoder) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.enc != nil {
		_ = e.enc.Close()
		e.enc = nil
	}
}

func (e *H264Encoder) SetBitrate(bps int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if bps < 300_000 {
		bps = 300_000
	}
	e.bitrate = bps
	if e.enc != nil {
		_ = e.enc.SetBitrate(bps)
	}
}

// clampH264Dimensions enforces even dimensions and H.264 Level 5.1 macroblock limits
// (<= 36864 MBs/frame and <= 950000 MBs/sec) so Media Foundation / VideoToolbox never rejects config.
func clampH264Dimensions(sw, sh int, scale float64, fps int) (int, int) {
	tw := int(float64(sw) * scale)
	th := int(float64(sh) * scale)
	if tw < 64 {
		tw = 64
	}
	if th < 64 {
		th = 64
	}
	if tw > 3840 {
		th = th * 3840 / tw
		tw = 3840
	}
	if th > 2160 {
		tw = tw * 2160 / th
		th = 2160
	}
	if fps < 10 {
		fps = 10
	}
	mbs := ((tw + 15) / 16) * ((th + 15) / 16)
	maxMBsForFPS := 920000 / fps
	if maxMBsForFPS > 34000 {
		maxMBsForFPS = 34000
	}
	if mbs > maxMBsForFPS && maxMBsForFPS > 0 {
		ratio := math.Sqrt(float64(maxMBsForFPS) / float64(mbs))
		tw = int(float64(tw) * ratio)
		th = int(float64(th) * ratio)
	}
	tw &^= 1
	th &^= 1
	if tw < 64 {
		tw = 64
	}
	if th < 64 {
		th = 64
	}
	return tw, th
}

// EncodeRGBA scales img to even dimensions if needed, converts to I420, and encodes H.264 Annex-B packets.
func (e *H264Encoder) EncodeRGBA(img *image.RGBA, scale float64, fps int, bitrateBps int, ts, dur time.Duration, forceKeyframe bool) ([]EncodedPacket, int, int, error) {
	if img == nil {
		return nil, 0, 0, nil
	}
	if fps < 10 {
		fps = 10
	}
	if fps > 60 {
		fps = 60
	}
	if bitrateBps < 300_000 {
		bitrateBps = 300_000
	}

	sb := img.Bounds()
	tw, th := clampH264Dimensions(sb.Dx(), sb.Dy(), scale, fps)
	src := img
	if tw != sb.Dx() || th != sb.Dy() {
		src = scaleRGBA(img, tw, th)
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	needReinit := e.enc == nil || e.width != tw || e.height != th
	if needReinit {
		if e.enc != nil {
			_ = e.enc.Close()
			e.enc = nil
		}
		enc, err := h264.NewEncoder(h264.Config{
			Width:            tw,
			Height:           th,
			FrameRate:        float64(fps),
			Bitrate:          bitrateBps,
			KeyframeInterval: 2 * time.Second,
			Profile:          h264.ConstrainedBaseline,
		})
		if err != nil {
			return nil, 0, 0, fmt.Errorf("%w: %v", ErrH264Unavailable, err)
		}
		e.enc = enc
		e.width = tw
		e.height = th
		e.fps = float64(fps)
		e.bitrate = bitrateBps
		e.hardware = enc.Hardware()
		forceKeyframe = true
	} else if e.bitrate != bitrateBps {
		e.bitrate = bitrateBps
		_ = e.enc.SetBitrate(bitrateBps)
	}

	frame, err := kolovideo.FromRGBA(tw, th, src.Pix, src.Stride)
	if err != nil {
		return nil, 0, 0, err
	}
	frame.Timestamp = ts
	frame.Duration = dur

	pkts, err := e.enc.Encode(frame, forceKeyframe)
	if err != nil {
		return nil, 0, 0, err
	}
	out := make([]EncodedPacket, len(pkts))
	for i, p := range pkts {
		out[i] = EncodedPacket{
			Data:      p.Data,
			Keyframe:  p.Keyframe,
			Timestamp: p.Timestamp,
			Duration:  p.Duration,
		}
	}
	return out, tw, th, nil
}

func scaleRGBA(src *image.RGBA, dw, dh int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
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
