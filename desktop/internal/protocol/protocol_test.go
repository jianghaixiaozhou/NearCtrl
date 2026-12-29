package protocol

import (
	"bytes"
	"testing"
)

func TestJPEGFrameCodec(t *testing.T) {
	payload := []byte{0xff, 0xd8, 0x01, 0x02, 0xff, 0xd9}
	encoded := EncodeJPEGFrame(1920, 1080, payload)

	w, h, got, err := DecodeJPEGFrame(encoded)
	if err != nil {
		t.Fatalf("DecodeJPEGFrame failed: %v", err)
	}
	if w != 1920 || h != 1080 {
		t.Fatalf("expected 1920x1080, got %dx%d", w, h)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload mismatch")
	}

	if _, _, _, err := DecodeJPEGFrame([]byte{0x02, 0, 1, 0, 1}); err != ErrInvalidFrame {
		t.Fatalf("expected ErrInvalidFrame, got %v", err)
	}
}
