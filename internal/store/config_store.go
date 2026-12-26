package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"cs2backup/internal/atomicfile"
)

// ConfigStore is the single mutex-guarded owner of config/config.json (ADR-0007).
// All unknown JSON keys are preserved across read-modify-write updates (ADR-0006).
type ConfigStore struct {
	mu           sync.RWMutex
	configDir    string
	configPath   string
	steamPathSeq atomic.Uint64
}

// NewConfigStore creates or opens a ConfigStore backed by <configDir>/config.json.
func NewConfigStore(configDir string) (*ConfigStore, error) {
	if configDir == "" {
		configDir = "config"
	}
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create config dir %s: %w", configDir, err)
	}
	return &ConfigStore{
		configDir:  configDir,
		configPath: filepath.Join(configDir, "config.json"),
	}, nil
}

// ConfigPath returns the path to the managed config.json file.
func (s *ConfigStore) ConfigPath() string {
	return s.configPath
}

// SteamPathSeq returns a monotonically increasing sequence number bumped whenever
// steam_path is updated through this store, allowing dependent services (such as
// backup.Service) to observe updates without manual mirroring.
func (s *ConfigStore) SteamPathSeq() uint64 {
	return s.steamPathSeq.Load()
}

// ReadRaw returns a shallow copy of the current JSON object in config.json.
// If the file does not exist or cannot be parsed, an empty map is returned.
func (s *ConfigStore) ReadRaw() (map[string]interface{}, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.readRawLocked()
}

func (s *ConfigStore) readRawLocked() (map[string]interface{}, error) {
	raw := make(map[string]interface{})
	data, err := os.ReadFile(s.configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return raw, nil
		}
		return raw, err
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return make(map[string]interface{}), err
	}
	if raw == nil {
		raw = make(map[string]interface{})
	}
	return raw, nil
}

// Update executes an atomic read-modify-write cycle on config.json under the store's mutex.
func (s *ConfigStore) Update(mutate func(raw map[string]interface{}) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(s.configPath), 0o755); err != nil {
		return err
	}

	raw, err := s.readRawLocked()
	if err != nil {
		return fmt.Errorf("failed to read existing %s: %w", s.configPath, err)
	}
	if err := mutate(raw); err != nil {
		return err
	}

	data, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	_, err = atomicfile.Write(s.configPath, data, atomicfile.Options{Mode: 0o644})
	return err
}

func (s *ConfigStore) getString(key string) string {
	raw, err := s.ReadRaw()
	if err != nil {
		return ""
	}
	if v, ok := raw[key].(string); ok {
		return v
	}
	return ""
}

func (s *ConfigStore) setString(key, value string) error {
	return s.Update(func(raw map[string]interface{}) error {
		raw[key] = value
		return nil
	})
}

func (s *ConfigStore) GetSteamPath() string {
	return s.getString("steam_path")
}

func (s *ConfigStore) SetSteamPath(steamPath string) error {
	if err := s.setString("steam_path", steamPath); err != nil {
		return err
	}
	s.steamPathSeq.Add(1)
	return nil
}

func (s *ConfigStore) GetBackupPath() string {
	return s.getString("backup_path")
}

func (s *ConfigStore) SetBackupPath(backupPath string) error {
	return s.setString("backup_path", backupPath)
}

func (s *ConfigStore) GetCS2Path() string {
	return s.getString("cs2_path")
}

func (s *ConfigStore) SetCS2Path(cs2Path string) error {
	return s.setString("cs2_path", cs2Path)
}

// GetBackupRetention returns nil if unset, or a pointer to the configured integer (0 = unlimited).
func (s *ConfigStore) GetBackupRetention() *int {
	raw, err := s.ReadRaw()
	if err != nil {
		return nil
	}
	val, exists := raw["backup_retention"]
	if !exists || val == nil {
		return nil
	}
	switch v := val.(type) {
	case float64:
		n := int(v)
		return &n
	case int:
		n := v
		return &n
	}
	return nil
}

func (s *ConfigStore) SetBackupRetention(n int) error {
	return s.Update(func(raw map[string]interface{}) error {
		raw["backup_retention"] = n
		return nil
	})
}
