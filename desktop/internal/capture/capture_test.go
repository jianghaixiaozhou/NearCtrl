package capture

import "image"
	"image/color"
	"testing"

func TestCaptureAndEncodeJPEG(t *testing.T) {
	c := New()
	img, err := c.Capture()
	if err != nil {
		t.Fatalf("Capture failed: %v", err)
	}
	w, h, data, err := EncodeJPEG(img, 0.5, 65)
	if err != nil {
		t.Fatalf("EncodeJPEG failed: %v", err)
	}
	if w <= 0 || h <= 0 || len(data) < 100 {
		t.Fatalf("unexpected encoded frame: %dx%d len=%d", w, h, len(data))
	}
}

func TestTileEncoderDelta(t *testing.T) {
	enc := NewTileEncoder(64)
	img := image.NewRGBA(image.Rect(0, 0, 256, 256))
	// First frame must be full
	changed, isFull, w, h, fullJPG, tiles, err := enc.Encode(img, 1.0, 70, false)
	if err != nil || !changed || !isFull || w != 256 || h != 256 || len(fullJPG) == 0 || len(tiles) != 0 {
		t.Fatalf("first frame unexpected: changed=%v full=%v %dx%d jpg=%d tiles=%d err=%v", changed, isFull, w, h, len(fullJPG), len(tiles), err)
	}
	// Identical frame must report unchanged
	changed, _, _, _, _, _, err = enc.Encode(img, 1.0, 70, false)
	if err != nil || changed {
		t.Fatalf("unchanged frame should skip encoding: changed=%v err=%v", changed, err)
	}
	// Modify one 10x10 patch inside tile (0,0)
	for y := 4; y < 14; y++ {
		for x := 4; x < 14; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}
	changed, isFull, _, _, _, tiles, err = enc.Encode(img, 1.0, 70, false)
	if err != nil || !changed || isFull || len(tiles) != 1 {
		t.Fatalf("small change should emit 1 dirty tile: changed=%v full=%v tiles=%d err=%v", changed, isFull, len(tiles), err)
	}
	if tiles[0].X != 0 || tiles[0].Y != 0 || tiles[0].W != 64 || tiles[0].H != 64 {
		t.Fatalf("unexpected tile bounds: %+v", tiles[0])
	}
}
