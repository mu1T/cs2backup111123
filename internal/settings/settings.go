package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"cs2backup/internal/atomicfile"
)

// AppSettings holds user-configurable desktop behavior preferences persisted in config/config.json.
type AppSettings struct {
	AutoStart      bool `json:"auto_start"`
	MinimizeToTray bool `json:"minimize_to_tray"`
	SniffChanges   bool `json:"sniff_changes"`
}

// DefaultSettings returns the out-of-the-box defaults for new installations.
func DefaultSettings() AppSettings {
	return AppSettings{
		AutoStart:      false,
		MinimizeToTray: true,
		SniffChanges:   true,
	}
}

// Store manages persistence of AppSettings in config/config.json and OS autostart registration.
type Store struct {
	mu         sync.RWMutex
	configPath string

	// Injectable hooks for deterministic unit tests (never touch host registry in tests).
	readAutoStart  func() (bool, error)
	applyAutoStart func(enabled bool) error
}

// NewStore creates a settings store backed by <configDir>/config.json.
func NewStore(configDir string) *Store {
	if configDir == "" {
		configDir = "config"
	}
	return &Store{
		configPath:     filepath.Join(configDir, "config.json"),
		readAutoStart:  readAutoStartOS,
		applyAutoStart: applyAutoStartOS,
	}
}

// SetAutoStartHooksForTesting overrides OS autostart hooks for deterministic testing.
func (s *Store) SetAutoStartHooksForTesting(readFn func() (bool, error), applyFn func(bool) error) {
	s.mu.Lock()
	s.readAutoStart = readFn
	s.applyAutoStart = applyFn
	s.mu.Unlock()
}

// Load reads AppSettings from config/config.json, filling missing keys with defaults
// and reconciling AutoStart with the OS registry when available.
func (s *Store) Load() AppSettings {
	s.mu.RLock()
	configPath := s.configPath
	readAutoStart := s.readAutoStart
	s.mu.RUnlock()

	cfg := DefaultSettings()

	if data, err := os.ReadFile(configPath); err == nil {
		var raw map[string]interface{}
		if json.Unmarshal(data, &raw) == nil && raw != nil {
			if v, ok := raw["auto_start"].(bool); ok {
				cfg.AutoStart = v
			}
			if v, ok := raw["minimize_to_tray"].(bool); ok {
				cfg.MinimizeToTray = v
			}
			if v, ok := raw["sniff_changes"].(bool); ok {
				cfg.SniffChanges = v
			}
		}
	}

	if readAutoStart != nil {
		if enabled, err := readAutoStart(); err == nil {
			cfg.AutoStart = enabled
		}
	}

	return cfg
}

// Save applies the OS autostart setting and persists AppSettings into config/config.json
// without clobbering any other keys stored in that file.
func (s *Store) Save(cfg AppSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.applyAutoStart != nil {
		if err := s.applyAutoStart(cfg.AutoStart); err != nil {
			return err
		}
	}

	if err := os.MkdirAll(filepath.Dir(s.configPath), 0o755); err != nil {
		return err
	}

	raw := make(map[string]interface{})
	if data, err := os.ReadFile(s.configPath); err == nil {
		_ = json.Unmarshal(data, &raw)
	}

	raw["auto_start"] = cfg.AutoStart
	raw["minimize_to_tray"] = cfg.MinimizeToTray
	raw["sniff_changes"] = cfg.SniffChanges

	data, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(s.configPath, data, atomicfile.Options{Mode: 0o644})
	return err
}
