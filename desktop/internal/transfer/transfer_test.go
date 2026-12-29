package transfer

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestChunkedFileReceiveAndDedupe(t *testing.T) {
	dir := t.TempDir()
	rec := NewReceiver(dir)
	defer rec.AbortAll()

	content := []byte("hello NearCtrl file transfer!")
	if err := rec.Start("tx1", "../../evil\\note.txt", int64(len(content))); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	if err := rec.WriteChunk("tx1", base64.StdEncoding.EncodeToString(content[:10])); err != nil {
		t.Fatalf("WriteChunk 1 failed: %v", err)
	}
	if err := rec.WriteChunk("tx1", base64.StdEncoding.EncodeToString(content[10:])); err != nil {
		t.Fatalf("WriteChunk 2 failed: %v", err)
	}
	saved1, err := rec.Finish("tx1")
	if err != nil {
		t.Fatalf("Finish failed: %v", err)
	}
	if filepath.Dir(saved1) != dir || filepath.Base(saved1) != "note.txt" {
		t.Fatalf("unexpected saved path: %s", saved1)
	}
	got, err := os.ReadFile(saved1)
	if err != nil || string(got) != string(content) {
		t.Fatalf("content mismatch: got=%q err=%v", string(got), err)
	}

	// Second file with same name should auto-rename to "note (1).txt"
	if err := rec.Start("tx2", "note.txt", 3); err != nil {
		t.Fatalf("Start 2 failed: %v", err)
	}
	_ = rec.WriteChunk("tx2", base64.StdEncoding.EncodeToString([]byte("abc")))
	saved2, err := rec.Finish("tx2")
	if err != nil {
		t.Fatalf("Finish 2 failed: %v", err)
	}
	if filepath.Base(saved2) != "note (1).txt" {
		t.Fatalf("expected deduplicated filename, got %s", saved2)
	}
}
