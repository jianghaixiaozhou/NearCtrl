package transfer

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const MaxFileSizeBytes int64 = 512 * 1024 * 1024 // 512 MB safety cap

type session struct {
	fileName string
	tmpPath  string
	file     *os.File
	expected int64
	written  int64
}

// Receiver manages incoming chunked file transfers into a safe local folder.
type Receiver struct {
	baseDir  string
	mu       sync.Mutex
	sessions map[string]*session
}

func DefaultReceiveDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(os.TempDir(), "NearCtrl-Downloads")
	}
	return filepath.Join(home, "Downloads", "NearCtrl")
}

func NewReceiver(baseDir string) *Receiver {
	if strings.TrimSpace(baseDir) == "" {
		baseDir = DefaultReceiveDir()
	}
	return &Receiver{
		baseDir:  baseDir,
		sessions: make(map[string]*session),
	}
}

func (r *Receiver) Start(transferID, rawName string, fileSize int64) error {
	if strings.TrimSpace(transferID) == "" {
		return errors.New("missing transfer_id")
	}
	if fileSize < 0 || fileSize > MaxFileSizeBytes {
		return fmt.Errorf("invalid file size: %d", fileSize)
	}
	safeName := SanitizeFileName(rawName)
	if err := os.MkdirAll(r.baseDir, 0o755); err != nil {
		return err
	}

	tmpPath := filepath.Join(r.baseDir, ".nearctrl-"+SanitizeFileName(transferID)+".part")
	f, err := os.Create(tmpPath)
	if err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if old, ok := r.sessions[transferID]; ok {
		_ = old.file.Close()
		_ = os.Remove(old.tmpPath)
	}
	r.sessions[transferID] = &session{
		fileName: safeName,
		tmpPath:  tmpPath,
		file:     f,
		expected: fileSize,
	}
	return nil
}

func (r *Receiver) WriteChunk(transferID, b64Data string) error {
	data, err := base64.StdEncoding.DecodeString(b64Data)
	if err != nil {
		return fmt.Errorf("decode chunk: %w", err)
	}

	r.mu.Lock()
	s, ok := r.sessions[transferID]
	if !ok {
		r.mu.Unlock()
		return errors.New("unknown transfer_id")
	}
	if s.written+int64(len(data)) > MaxFileSizeBytes {
		r.mu.Unlock()
		return errors.New("file exceeds max size")
	}
	n, err := s.file.Write(data)
	s.written += int64(n)
	r.mu.Unlock()
	return err
}

func (r *Receiver) Finish(transferID string) (string, error) {
	r.mu.Lock()
	s, ok := r.sessions[transferID]
	if !ok {
		r.mu.Unlock()
		return "", errors.New("unknown transfer_id")
	}
	delete(r.sessions, transferID)
	r.mu.Unlock()

	if err := s.file.Close(); err != nil {
		_ = os.Remove(s.tmpPath)
		return "", err
	}

	finalPath := uniquePath(r.baseDir, s.fileName)
	if err := os.Rename(s.tmpPath, finalPath); err != nil {
		_ = os.Remove(s.tmpPath)
		return "", err
	}
	return finalPath, nil
}

func (r *Receiver) AbortAll() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, s := range r.sessions {
		_ = s.file.Close()
		_ = os.Remove(s.tmpPath)
		delete(r.sessions, id)
	}
}

func SanitizeFileName(raw string) string {
	cleaned := strings.ReplaceAll(raw, "\\", "/")
	base := filepath.Base(cleaned)
	base = strings.TrimSpace(base)
	if base == "" || base == "." || base == ".." || base == "/" {
		return "received-file"
	}
	replacer := strings.NewReplacer(":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	return replacer.Replace(base)
}

func uniquePath(dir, name string) string {
	candidate := filepath.Join(dir, name)
	if _, err := os.Stat(candidate); os.IsNotExist(err) {
		return candidate
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; i < 10000; i++ {
		next := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Stat(next); os.IsNotExist(err) {
			return next
		}
	}
	return candidate
}
