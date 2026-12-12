package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/testutil"
)

func TestStore_DefaultsAndPreservesOtherFields(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Seed existing config.json with unrelated keys.
	seed := `{"steam_path": "C:/Steam", "backup_retention": 12}`
	if err := os.WriteFile(filepath.Join(configDir, "config.json"), []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}

	store := NewStore(configDir)
	regState := false
	store.SetAutoStartHooksForTesting(
		func() (bool, error) { return regState, nil },
		func(enabled bool) error {
			regState = enabled
			return nil
		},
	)

	// Missing keys fall back to defaults.
	got := store.Load()
	want := DefaultSettings()
	if got != want {
		t.Fatalf("Load() = %+v, want %+v", got, want)
	}

	// Save updated settings.
	updated := AppSettings{
		AutoStart:      true,
		MinimizeToTray: false,
		SniffChanges:   false,
	}
	if err := store.Save(updated); err != nil {
		t.Fatalf("Save() failed: %v", err)
	}
	if !regState {
		t.Fatalf("expected applyAutoStart(true) to update OS state")
	}

	// Reload returns saved values.
	reloaded := store.Load()
	if reloaded != updated {
		t.Fatalf("reloaded = %+v, want %+v", reloaded, updated)
	}

	// Existing keys in config.json must be preserved.
	rawBytes, err := os.ReadFile(filepath.Join(configDir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]interface{}
	if err := json.Unmarshal(rawBytes, &raw); err != nil {
		t.Fatal(err)
	}
	if raw["steam_path"] != "C:/Steam" {
		t.Errorf("steam_path clobbered: %v", raw["steam_path"])
	}
	if raw["backup_retention"] != float64(12) {
		t.Errorf("backup_retention clobbered: %v", raw["backup_retention"])
	}
}

func TestStore_SaveFailsWhenAutoStartFails(t *testing.T) {
	tempDir := testutil.TempDir(t)
	store := NewStore(filepath.Join(tempDir, "config"))
	store.SetAutoStartHooksForTesting(
		func() (bool, error) { return false, nil },
		func(bool) error { return errors.New("registry denied") },
	)

	if err := store.Save(AppSettings{AutoStart: true, MinimizeToTray: true, SniffChanges: true}); err == nil {
		t.Fatalf("expected error when applyAutoStart fails")
	}
}
