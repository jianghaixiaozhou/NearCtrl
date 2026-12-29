//go:build !windows

package clipboard

import "sync"

type memoryManager struct {
	mu   sync.RWMutex
	text string
}

func New() Manager {
	return &memoryManager{}
}

func (m *memoryManager) GetText() (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.text, nil
}

func (m *memoryManager) SetText(text string) error {
	m.mu.Lock()
	m.text = text
	m.mu.Unlock()
	return nil
}
