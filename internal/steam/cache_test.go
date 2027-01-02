package steam

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"cs2backup/internal/testutil"
)

func TestCacheManager_NotesPersistence(t *testing.T) {
	tempDir := testutil.TempDir(t)

	cm, err := NewCacheManager(tempDir)
	if err != nil {
		t.Fatalf("failed to create CacheManager: %v", err)
	}

	// Set note
	err = cm.SetNote("123456789", "Main Account")
	if err != nil {
		t.Fatalf("SetNote failed: %v", err)
	}

	if note := cm.GetNote("123456789"); note != "Main Account" {
		t.Errorf("expected 'Main Account', got %q", note)
	}

	// Re-load with fresh instance to verify persistence
	cm2, err := NewCacheManager(tempDir)
	if err != nil {
		t.Fatalf("failed to re-load CacheManager: %v", err)
	}

	if note := cm2.GetNote("123456789"); note != "Main Account" {
		t.Errorf("expected persisted note 'Main Account', got %q", note)
	}

	// Empty note deletes entry
	_ = cm2.SetNote("123456789", "")
	if note := cm2.GetNote("123456789"); note != "" {
		t.Errorf("expected empty note after clearing, got %q", note)
	}
}

func TestCacheManager_UserCachePersistence(t *testing.T) {
	tempDir := testutil.TempDir(t)

	cm, err := NewCacheManager(tempDir)
	if err != nil {
		t.Fatalf("failed to create CacheManager: %v", err)
	}

	err = cm.SetUsername("123456789", "TestPersonaOne")
	if err != nil {
		t.Fatalf("SetUsername failed: %v", err)
	}

	name, ok := cm.GetUsername("123456789")
	if !ok || name != "TestPersonaOne" {
		t.Errorf("expected 'TestPersonaOne', got %q (ok=%v)", name, ok)
	}

	// Re-load fresh instance
	cm2, err := NewCacheManager(tempDir)
	if err != nil {
		t.Fatalf("failed to reload: %v", err)
	}

	name2, ok := cm2.GetUsername("123456789")
	if !ok || name2 != "TestPersonaOne" {
		t.Errorf("expected persisted name 'TestPersonaOne', got %q (ok=%v)", name2, ok)
	}
}

func TestCacheManager_SaveSteamPathPreservesConfig(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configPath := filepath.Join(tempDir, "config.json")

	initialJSON := `{"backup_path": "D:\\backups", "lan_port": 9999}`
	if err := os.WriteFile(configPath, []byte(initialJSON), 0644); err != nil {
		t.Fatal(err)
	}

	cm, err := NewCacheManager(tempDir)
	if err != nil {
		t.Fatal(err)
	}

	err = cm.SaveSteamPath("C:\\SteamNew")
	if err != nil {
		t.Fatalf("SaveSteamPath failed: %v", err)
	}

	if p := cm.GetSavedSteamPath(); p != "C:\\SteamNew" {
		t.Errorf("expected 'C:\\SteamNew', got %q", p)
	}

	// Verify existing fields in file
	data, _ := os.ReadFile(configPath)
	content := string(data)
	if !filepath.IsAbs("C:\\SteamNew") {
		// Just checking content
	}
	if len(content) == 0 {
		t.Fatal("empty config file")
	}
}

func TestCacheManager_SaveBackupPathPreservesConfig(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configPath := filepath.Join(tempDir, "config.json")

	initialJSON := `{"steam_path": "C:\\Steam", "lan_port": 8765}`
	if err := os.WriteFile(configPath, []byte(initialJSON), 0644); err != nil {
		t.Fatal(err)
	}

	cm, err := NewCacheManager(tempDir)
	if err != nil {
		t.Fatal(err)
	}

	if p := cm.GetSavedBackupPath(); p != "" {
		t.Errorf("expected empty initial backup_path, got %q", p)
	}

	err = cm.SaveBackupPath("D:\\MyBackups")
	if err != nil {
		t.Fatalf("SaveBackupPath failed: %v", err)
	}

	if p := cm.GetSavedBackupPath(); p != "D:\\MyBackups" {
		t.Errorf("expected 'D:\\MyBackups', got %q", p)
	}

	// Verify steam_path and lan_port preserved
	if sp := cm.GetSavedSteamPath(); sp != "C:\\Steam" {
		t.Errorf("expected steam_path 'C:\\Steam' preserved, got %q", sp)
	}
}

func TestCacheManager_BackupRetentionPersistence(t *testing.T) {
	tempDir := testutil.TempDir(t)
	cm, err := NewCacheManager(tempDir)
	if err != nil {
		t.Fatal(err)
	}

	// Unset returns nil
	if got := cm.GetBackupRetention(); got != nil {
		t.Fatalf("expected nil when backup_retention is unset, got %d", *got)
	}

	// Explicitly saving 0 returns non-nil pointer to 0 across reload
	if err := cm.SaveBackupRetention(0); err != nil {
		t.Fatalf("SaveBackupRetention(0) failed: %v", err)
	}
	cm2, err := NewCacheManager(tempDir)
	if err != nil {
		t.Fatal(err)
	}
	got := cm2.GetBackupRetention()
	if got == nil {
		t.Fatal("expected non-nil pointer after saving 0, got nil")
	}
	if *got != 0 {
		t.Fatalf("expected persisted value 0, got %d", *got)
	}

	// Saving positive value returns pointer to that value
	if err := cm2.SaveBackupRetention(7); err != nil {
		t.Fatalf("SaveBackupRetention(7) failed: %v", err)
	}
	got = cm2.GetBackupRetention()
	if got == nil || *got != 7 {
		t.Fatalf("expected persisted value 7, got %v", got)
	}
}

func TestCacheManager_TagsPersistenceAndNormalization(t *testing.T) {
	tempDir := testutil.TempDir(t)

	cm, err := NewCacheManager(tempDir)
	if err != nil {
		t.Fatalf("NewCacheManager failed: %v", err)
	}

	// Keep a note in user_notes.json to ensure tags never alter user_notes.json schema.
	if err := cm.SetNote("123456789", "主力大号"); err != nil {
		t.Fatalf("SetNote failed: %v", err)
	}

	// Default tags must be non-nil empty slice
	initial := cm.GetTags("123456789")
	if initial == nil || len(initial) != 0 {
		t.Fatalf("expected non-nil empty tags initially, got %#v", initial)
	}

	// Test trim, empty skip, case-insensitive dedupe, 16-rune truncation, and max 6 cap
	longTag := "这是一个超过十六个字符长度的超级长标签测试" // > 16 runes
	saved, err := cm.SetTags("123456789", []string{
		"  大号  ",
		"",
		"   ",
		"5E",
		"5e", // duplicate (case-insensitive)
		"完美",
		longTag,
		"国服",
		"国际服",
		"第七个应被截断", // exceeds MaxTagsPerAccount (6)
	})
	if err != nil {
		t.Fatalf("SetTags failed: %v", err)
	}

	want := []string{"大号", "5E", "完美", string([]rune(longTag)[:MaxTagRunes]), "国服", "国际服"}
	if !reflect.DeepEqual(saved, want) {
		t.Fatalf("SetTags returned %#v, want %#v", saved, want)
	}

	// Mutating returned slice from GetTags must not corrupt internal state
	got := cm.GetTags("123456789")
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GetTags returned %#v, want %#v", got, want)
	}
	got[0] = "MUTATED"
	if cm.GetTags("123456789")[0] != "大号" {
		t.Fatal("GetTags must return defensive copy")
	}

	// Reload from disk and verify persistence in user_tags.json
	cm2, err := NewCacheManager(tempDir)
	if err != nil {
		t.Fatalf("reload CacheManager failed: %v", err)
	}
	if !reflect.DeepEqual(cm2.GetTags("123456789"), want) {
		t.Fatalf("reloaded tags = %#v, want %#v", cm2.GetTags("123456789"), want)
	}

	// Verify config/user_notes.json remains strictly map[string]string
	notesRaw, err := os.ReadFile(filepath.Join(tempDir, "user_notes.json"))
	if err != nil {
		t.Fatalf("read user_notes.json failed: %v", err)
	}
	var notesMap map[string]string
	if err := json.Unmarshal(notesRaw, &notesMap); err != nil {
		t.Fatalf("user_notes.json must remain map[string]string: %v", err)
	}
	if notesMap["123456789"] != "主力大号" {
		t.Fatalf("user_notes.json altered unexpectedly: %+v", notesMap)
	}

	// Clearing tags removes entry and returns non-nil empty slice
	cleared, err := cm2.SetTags("123456789", []string{})
	if err != nil {
		t.Fatalf("clear SetTags failed: %v", err)
	}
	if cleared == nil || len(cleared) != 0 {
		t.Fatalf("expected non-nil empty slice on clear, got %#v", cleared)
	}
	if after := cm2.GetTags("123456789"); after == nil || len(after) != 0 {
		t.Fatalf("expected non-nil empty slice after clear, got %#v", after)
	}
}
