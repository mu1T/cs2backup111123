package settings

import (
	"fmt"
	"sync"

	"cs2backup/internal/store"
)

// CS2 launch server constants used when launching CS2 after switching Steam accounts.
const (
	CS2LaunchServerDefault      = ""
	CS2LaunchServerPerfectWorld = "perfectworld"
	CS2LaunchServerWorldwide    = "worldwide"
)

// NormalizeCS2LaunchServer clamps unknown server modes back to empty (respect account launch options).
func NormalizeCS2LaunchServer(raw string) string {
	switch raw {
	case CS2LaunchServerPerfectWorld, CS2LaunchServerWorldwide:
		return raw
	default:
		return CS2LaunchServerDefault
	}
}

// AppSettings holds user-configurable desktop behavior preferences persisted in config/config.json.
type AppSettings struct {
	AutoStart            bool   `json:"auto_start"`
	MinimizeToTray       bool   `json:"minimize_to_tray"`
	SniffChanges         bool   `json:"sniff_changes"`
	AutoBackupOnCS2Exit  bool   `json:"auto_backup_on_cs2_exit"`
	LaunchCS2AfterSwitch bool   `json:"launch_cs2_after_switch"`
	CS2LaunchServer      string `json:"cs2_launch_server"`
}

// DefaultSettings returns the out-of-the-box defaults for new installations.
func DefaultSettings() AppSettings {
	return AppSettings{
		AutoStart:            false,
		MinimizeToTray:       true,
		SniffChanges:         true,
		AutoBackupOnCS2Exit:  true,
		LaunchCS2AfterSwitch: false,
		CS2LaunchServer:      CS2LaunchServerDefault,
	}
}

// Store manages persistence of AppSettings in config/config.json and OS autostart registration.
type Store struct {
	mu       sync.RWMutex
	cfgStore *store.ConfigStore

	// Injectable hooks for deterministic unit tests (never touch host registry in tests).
	readAutoStart  func() (bool, error)
	applyAutoStart func(enabled bool) error
}

// NewStore creates a settings store backed by <configDir>/config.json.
func NewStore(configDir string) *Store {
	if configDir == "" {
		configDir = "config"
	}
	cs, _ := store.NewConfigStore(configDir)
	return NewStoreWithConfigStore(cs)
}

// NewStoreWithConfigStore creates a settings store sharing an existing ConfigStore.
func NewStoreWithConfigStore(cfgStore *store.ConfigStore) *Store {
	return &Store{
		cfgStore:       cfgStore,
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
	cfgStore := s.cfgStore
	readAutoStart := s.readAutoStart
	s.mu.RUnlock()

	cfg := DefaultSettings()

	if cfgStore != nil {
		if raw, err := cfgStore.ReadRaw(); err == nil && raw != nil {
			if v, ok := raw["auto_start"].(bool); ok {
				cfg.AutoStart = v
			}
			if v, ok := raw["minimize_to_tray"].(bool); ok {
				cfg.MinimizeToTray = v
			}
			if v, ok := raw["sniff_changes"].(bool); ok {
				cfg.SniffChanges = v
			}
			if v, ok := raw["auto_backup_on_cs2_exit"].(bool); ok {
				cfg.AutoBackupOnCS2Exit = v
			}
			if v, ok := raw["launch_cs2_after_switch"].(bool); ok {
				cfg.LaunchCS2AfterSwitch = v
			}
			if v, ok := raw["cs2_launch_server"].(string); ok {
				cfg.CS2LaunchServer = NormalizeCS2LaunchServer(v)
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

// IsAutoBackupOnCS2ExitEnabled reads auto_backup_on_cs2_exit from config.json
// without invoking OS autostart registry hooks, keeping background polling isolated and lightweight.
func (s *Store) IsAutoBackupOnCS2ExitEnabled() bool {
	s.mu.RLock()
	cfgStore := s.cfgStore
	s.mu.RUnlock()

	enabled := DefaultSettings().AutoBackupOnCS2Exit
	if cfgStore != nil {
		if raw, err := cfgStore.ReadRaw(); err == nil && raw != nil {
			if v, ok := raw["auto_backup_on_cs2_exit"].(bool); ok {
				return v
			}
		}
	}
	return enabled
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

	if s.cfgStore == nil {
		return fmt.Errorf("config store not initialized")
	}

	return s.cfgStore.Update(func(raw map[string]interface{}) error {
		raw["auto_start"] = cfg.AutoStart
		raw["minimize_to_tray"] = cfg.MinimizeToTray
		raw["sniff_changes"] = cfg.SniffChanges
		raw["auto_backup_on_cs2_exit"] = cfg.AutoBackupOnCS2Exit
		raw["launch_cs2_after_switch"] = cfg.LaunchCS2AfterSwitch
		raw["cs2_launch_server"] = NormalizeCS2LaunchServer(cfg.CS2LaunchServer)
		return nil
	})
}
