package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jianghaixiaozhou/NearCtrl/desktop/internal/auth"
)

const (
	DefaultDiscoveryPort = 48900
	DefaultServicePort   = 48901
	MaxRecentDevices     = 15
)

type RecentDevice struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Address    string `json:"address"`
	LastUsedAt int64  `json:"last_used_at"`
}

type Config struct {
	DeviceID         string         `json:"device_id"`
	DeviceName       string         `json:"device_name"`
	ServicePort      int            `json:"service_port"`
	DiscoveryPort    int            `json:"discovery_port"`
	TempEnabled      bool           `json:"temp_enabled"`
	AutoRotateTemp   bool           `json:"auto_rotate_temp"`
	PermanentHash    string         `json:"permanent_hash"`
	PermanentEnabled bool           `json:"permanent_enabled"`
	RecentDevices    []RecentDevice `json:"recent_devices,omitempty"`
}

func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "NearCtrl", "config.json"), nil
}

func Load(path string) (*Config, error) {
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "NearCtrl-PC"
	}

	cfg := &Config{
		DeviceName:       hostname,
		ServicePort:      DefaultServicePort,
		DiscoveryPort:    DefaultDiscoveryPort,
		TempEnabled:      true,
		AutoRotateTemp:   true,
		PermanentEnabled: false,
	}

	data, err := os.ReadFile(path)
	if err == nil {
		if unmarshalErr := json.Unmarshal(data, cfg); unmarshalErr != nil {
			return nil, unmarshalErr
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	if len(auth.NormalizeDeviceID(cfg.DeviceID)) != auth.DeviceIDLength {
		id, genErr := auth.GenerateDeviceID()
		if genErr != nil {
			return nil, genErr
		}
		cfg.DeviceID = id
	} else {
		cfg.DeviceID = auth.NormalizeDeviceID(cfg.DeviceID)
	}
	if cfg.DeviceName == "" {
		cfg.DeviceName = hostname
	}
	if cfg.ServicePort <= 0 {
		cfg.ServicePort = DefaultServicePort
	}
	if cfg.DiscoveryPort <= 0 {
		cfg.DiscoveryPort = DefaultDiscoveryPort
	}

	return cfg, Save(path, cfg)
}

func Save(path string, cfg *Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

// UpsertRecent adds or moves a recently connected device to the top of the list.
func (c *Config) UpsertRecent(dev RecentDevice) {
	cleanID := auth.NormalizeDeviceID(dev.ID)
	addr := strings.TrimSpace(dev.Address)
	if len(cleanID) != auth.DeviceIDLength || addr == "" {
		return
	}
	name := strings.TrimSpace(dev.Name)
	if name == "" {
		name = auth.FormatDeviceID(cleanID)
	}
	ts := dev.LastUsedAt
	if ts <= 0 {
		ts = time.Now().UnixMilli()
	}

	updated := make([]RecentDevice, 0, MaxRecentDevices)
	updated = append(updated, RecentDevice{
		ID:         cleanID,
		Name:       name,
		Address:    addr,
		LastUsedAt: ts,
	})
	for _, existing := range c.RecentDevices {
		if auth.NormalizeDeviceID(existing.ID) == cleanID {
			continue
		}
		updated = append(updated, existing)
		if len(updated) >= MaxRecentDevices {
			break
		}
	}
	c.RecentDevices = updated
}

// RemoveRecent deletes a device from the recent list by device ID.
func (c *Config) RemoveRecent(id string) bool {
	cleanID := auth.NormalizeDeviceID(id)
	out := make([]RecentDevice, 0, len(c.RecentDevices))
	removed := false
	for _, existing := range c.RecentDevices {
		if auth.NormalizeDeviceID(existing.ID) == cleanID {
			removed = true
			continue
		}
		out = append(out, existing)
	}
	c.RecentDevices = out
	return removed
}
