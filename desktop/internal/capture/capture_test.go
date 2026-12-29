package capture

import "testing"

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
