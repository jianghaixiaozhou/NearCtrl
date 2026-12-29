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
	cfg.UpsertRecent(RecentDevice{ID: "123 456 789", Name: "Office-PC", Address: "100.88.1.5:48901"})
	cfg.UpsertRecent(RecentDevice{ID: "987654321", Name: "Home-PC", Address: "100.88.1.9:48901"})
	cfg.UpsertRecent(RecentDevice{ID: "123456789", Name: "Office-PC-2", Address: "100.88.1.6:48901"})

	if len(cfg.RecentDevices) != 2 {
		t.Fatalf("expected 2 deduplicated recent devices, got %d", len(cfg.RecentDevices))
	}
	if cfg.RecentDevices[0].ID != "123456789" || cfg.RecentDevices[0].Address != "100.88.1.6:48901" {
		t.Fatalf("expected updated device at top, got %+v", cfg.RecentDevices[0])
	}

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
	if len(reloaded.RecentDevices) != 2 || reloaded.RecentDevices[0].Name != "Office-PC-2" {
		t.Fatalf("reloaded recent devices mismatch: %+v", reloaded.RecentDevices)
	}
	if !reloaded.RemoveRecent("123456789") || len(reloaded.RecentDevices) != 1 {
		t.Fatalf("RemoveRecent failed: %+v", reloaded.RecentDevices)
	}
}
