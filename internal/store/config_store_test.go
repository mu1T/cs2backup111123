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
