package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"cs2backup/internal/testutil"
)

func TestConfigStore_PreservesUnknownKeysAndHandlesConcurrentWrites(t *testing.T) {
	configDir := testutil.TempDir(t)
	cfgPath := filepath.Join(configDir, "config.json")

	// Seed legacy unknown keys (ADR-0006 compatibility)
	seed := `{"legacy_python_key": "keep-me", "custom_flag": true}`
	if err := os.WriteFile(cfgPath, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}

	cs, err := NewConfigStore(configDir)
	if err != nil {
		t.Fatalf("NewConfigStore failed: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		for i := 0; i < 10; i++ {
			_ = cs.SetSteamPath(`D:\Steam`)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 10; i++ {
			_ = cs.SetBackupPath(`D:\CS2Backup`)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 10; i++ {
			_ = cs.SetBackupRetention(15)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 10; i++ {
			_ = cs.Update(func(raw map[string]interface{}) error {
				raw["auto_start"] = true
				raw["minimize_to_tray"] = false
				return nil
			})
		}
	}()
	wg.Wait()

	// All fields + legacy keys must coexist without any lost update.
	if got := cs.GetSteamPath(); got != `D:\Steam` {
		t.Fatalf("GetSteamPath() = %q, want %q", got, `D:\Steam`)
	}
	if got := cs.GetBackupPath(); got != `D:\CS2Backup` {
		t.Fatalf("GetBackupPath() = %q, want %q", got, `D:\CS2Backup`)
	}
	if got := cs.GetBackupRetention(); got == nil || *got != 15 {
		t.Fatalf("GetBackupRetention() = %v, want 15", got)
	}

	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("config.json corrupted: %v", err)
	}
	if raw["legacy_python_key"] != "keep-me" {
		t.Errorf("legacy key lost: %+v", raw)
	}
	if raw["auto_start"] != true || raw["minimize_to_tray"] != false {
		t.Errorf("app settings lost: %+v", raw)
	}
}

func TestConfigStore_SteamPathSeqAdvancesOnWrite(t *testing.T) {
	cs, err := NewConfigStore(testutil.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}

	seq0 := cs.SteamPathSeq()
	if err := cs.SetSteamPath(`C:\Steam`); err != nil {
		t.Fatal(err)
	}
	seq1 := cs.SteamPathSeq()
	if seq1 <= seq0 {
		t.Fatalf("expected SteamPathSeq to advance after SetSteamPath: %d -> %d", seq0, seq1)
	}
}

func TestConfigStore_UpdateAbortsOnCorruptJSONInsteadOfWiping(t *testing.T) {
	configDir := testutil.TempDir(t)
	cfgPath := filepath.Join(configDir, "config.json")
	corrupt := `{"legacy_key": "preserve", BROKEN`
	if err := os.WriteFile(cfgPath, []byte(corrupt), 0o644); err != nil {
		t.Fatal(err)
	}

	cs, err := NewConfigStore(configDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := cs.SetSteamPath(`D:\Steam`); err == nil {
		t.Fatalf("expected Update to fail on corrupt JSON instead of overwriting")
	}
	after, _ := os.ReadFile(cfgPath)
	if string(after) != corrupt {
		t.Fatalf("corrupt config.json should remain untouched on aborted Update, got %q", string(after))
	}
}

func TestConfigStore_LANSettingsRoundtripAndPreservesUnknownKeys(t *testing.T) {
	configDir := testutil.TempDir(t)
	cfgPath := filepath.Join(configDir, "config.json")

	seed := `{"legacy_python_key": "keep-me", "custom_flag": true, "steam_path": "D:\\Steam"}`
	if err := os.WriteFile(cfgPath, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}

	cs, err := NewConfigStore(configDir)
	if err != nil {
		t.Fatalf("NewConfigStore failed: %v", err)
	}

	// Initial unset state
	initial := cs.GetLANSettings()
	if initial.Port != 0 || initial.ShareName != "" || initial.BindAddress != "" || initial.RateLimit != 0 || initial.PINEnabled != nil || len(initial.ManualDevices) != 0 {
		t.Fatalf("expected zero LANSettings initially, got %+v", initial)
	}

	pinDisabled := false
	err = cs.UpdateLANSettings(func(s *LANSettings) {
		s.Port = 9876
		s.ShareName = "Desk-PC"
		s.BindAddress = "10.147.20.5"
		s.RateLimit = 5 * 1024 * 1024
		s.PINEnabled = &pinDisabled
		s.ManualDevices = []ManualDeviceConfig{
			{IP: "192.168.1.10", Port: 8765, Name: "Teammate"},
			{IP: "10.0.0.2", Port: 8766},
		}
	})
	if err != nil {
		t.Fatalf("UpdateLANSettings failed: %v", err)
	}

	// Reload from fresh ConfigStore instance to verify disk persistence
	cs2, err := NewConfigStore(configDir)
	if err != nil {
		t.Fatalf("reopen NewConfigStore failed: %v", err)
	}
	got := cs2.GetLANSettings()
	if got.Port != 9876 || got.ShareName != "Desk-PC" || got.BindAddress != "10.147.20.5" || got.RateLimit != 5*1024*1024 {
		t.Fatalf("LANSettings scalar mismatch: %+v", got)
	}
	if got.PINEnabled == nil || *got.PINEnabled != false {
		t.Fatalf("expected PINEnabled=&false, got %v", got.PINEnabled)
	}
	if len(got.ManualDevices) != 2 || got.ManualDevices[0].IP != "192.168.1.10" || got.ManualDevices[0].Name != "Teammate" || got.ManualDevices[1].Port != 8766 {
		t.Fatalf("ManualDevices mismatch: %+v", got.ManualDevices)
	}

	// Verify nested "lan_settings" key and ADR-0006 unknown top-level key preservation
	rawBytes, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]interface{}
	if err := json.Unmarshal(rawBytes, &raw); err != nil {
		t.Fatalf("config.json invalid JSON: %v", err)
	}
	if raw["legacy_python_key"] != "keep-me" || raw["custom_flag"] != true || raw["steam_path"] != `D:\Steam` {
		t.Fatalf("ADR-0006 top-level keys lost or mutated: %+v", raw)
	}
	if _, ok := raw["lan_settings"].(map[string]interface{}); !ok {
		t.Fatalf("expected nested 'lan_settings' JSON object, got %T (%v)", raw["lan_settings"], raw["lan_settings"])
	}

	// Partial update preserves untouched LANSettings fields
	pinEnabled := true
	err = cs2.UpdateLANSettings(func(s *LANSettings) {
		s.PINEnabled = &pinEnabled
		s.ManualDevices = s.ManualDevices[:1]
	})
	if err != nil {
		t.Fatalf("second UpdateLANSettings failed: %v", err)
	}
	got2 := cs2.GetLANSettings()
	if got2.Port != 9876 || got2.ShareName != "Desk-PC" || got2.PINEnabled == nil || !*got2.PINEnabled || len(got2.ManualDevices) != 1 {
		t.Fatalf("partial UpdateLANSettings did not preserve fields: %+v", got2)
	}
}
