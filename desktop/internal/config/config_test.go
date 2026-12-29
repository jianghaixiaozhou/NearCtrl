package config

import (
	"path/filepath"
	"testing"
)

func TestLoadAndSaveConfig(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.json")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(cfg.DeviceID) != 9 {
		t.Fatalf("expected 9-digit device ID, got %q", cfg.DeviceID)
	}
	if !cfg.TempEnabled || !cfg.AutoRotateTemp {
		t.Fatalf("expected temporary code enabled with auto-rotate by default")
	}

	cfg.PermanentHash = "abcdef"
	cfg.PermanentEnabled = true
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("second Load failed: %v", err)
	}
	if reloaded.DeviceID != cfg.DeviceID || reloaded.PermanentHash != "abcdef" || !reloaded.PermanentEnabled {
		t.Fatalf("reloaded config mismatch: %+v", reloaded)
	}
}
