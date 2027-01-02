package backup

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"cs2backup/internal/testutil"
)

func TestGetAccountBackupSummary_SnapshotsAndTimezoneComparison(t *testing.T) {
	backupDir := testutil.TempDir(t)
	accountID := "123456789"

	snapDir := filepath.Join(backupDir, "snapshots", accountID)
	if err := os.MkdirAll(snapDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	// Note: 2026-03-01T18:00:00Z is later than 2026-03-01T20:00:00+08:00 (which is 12:00:00Z).
	manifest := SnapshotManifest{
		AccountID: accountID,
		Snapshots: []SnapshotInfo{
			{ID: "snap1", AccountID: accountID, CreatedAt: "2026-03-01T20:00:00+08:00"},
			{ID: "snap2", AccountID: accountID, CreatedAt: "2026-03-01T18:00:00Z"},
			{ID: "snap3", AccountID: accountID, CreatedAt: "2026-02-28T10:00:00Z"},
		},
	}
	data, _ := json.MarshalIndent(manifest, "", "  ")
	if err := os.WriteFile(filepath.Join(snapDir, "snapshot_manifest.json"), data, 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	lastAt, count := GetAccountBackupSummary(backupDir, accountID)
	if count != 3 {
		t.Errorf("snapshotCount = %d, want 3", count)
	}
	if lastAt != "2026-03-01T18:00:00Z" {
		t.Errorf("lastBackupAt = %q, want %q", lastAt, "2026-03-01T18:00:00Z")
	}
}

func TestGetAccountBackupSummary_MirrorFallbackAndReadOnly(t *testing.T) {
	backupDir := testutil.TempDir(t)
	accountID := "987654321"

	// Create mirror with backup_meta.json and 730/ but NO snapshot manifest.
	mirrorDir := filepath.Join(backupDir, "userdata_backup", accountID)
	if err := os.MkdirAll(filepath.Join(mirrorDir, "730"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	meta := MirrorMetadata{
		AccountID: accountID,
		UpdatedAt: "2026-04-10T09:30:00+08:00",
	}
	metaBytes, _ := json.MarshalIndent(meta, "", "  ")
	if err := os.WriteFile(filepath.Join(mirrorDir, "backup_meta.json"), metaBytes, 0o644); err != nil {
		t.Fatalf("write mirror meta: %v", err)
	}

	lastAt, count := GetAccountBackupSummary(backupDir, accountID)
	if count != 0 {
		t.Errorf("snapshotCount = %d, want 0 (mirror fallback)", count)
	}
	if lastAt != "2026-04-10T09:30:00+08:00" {
		t.Errorf("lastBackupAt = %q, want %q", lastAt, "2026-04-10T09:30:00+08:00")
	}

	// Must remain strictly read-only (must NOT auto-import v0-legacy snapshot).
	if _, err := os.Stat(filepath.Join(backupDir, "snapshots", accountID)); !os.IsNotExist(err) {
		t.Errorf("GetAccountBackupSummary must not create snapshots dir on read, err=%v", err)
	}
}

func TestGetAccountBackupSummary_NeverBackedUpAndInvalidID(t *testing.T) {
	backupDir := testutil.TempDir(t)

	if lastAt, count := GetAccountBackupSummary(backupDir, "555555"); lastAt != "" || count != 0 {
		t.Errorf("expected ('', 0) for unbacked account, got (%q, %d)", lastAt, count)
	}
	if lastAt, count := GetAccountBackupSummary(backupDir, "../evil"); lastAt != "" || count != 0 {
		t.Errorf("expected ('', 0) for traversal account ID, got (%q, %d)", lastAt, count)
	}
	if lastAt, count := GetAccountBackupSummary("", "555555"); lastAt != "" || count != 0 {
		t.Errorf("expected ('', 0) for empty backup path, got (%q, %d)", lastAt, count)
	}
}

func TestGetBackedUpAccounts_IncludesWebDAVPulledSnapshotOnlyAccount(t *testing.T) {
	_, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatalf("SetBackupPath: %v", err)
	}

	// Simulate a fresh PC after WebDAV pull: NO userdata_backup/ directory exists at all,
	// only snapshots/<accountID>/<snapID>/ + snapshot_manifest.json registered via RegisterImportedSnapshot.
	const pulledAcct = "777888"
	const snapID = "20270102_100000"
	snapDir := filepath.Join(backupDir, "snapshots", pulledAcct, snapID, "local", "cfg")
	if err := os.MkdirAll(snapDir, 0o755); err != nil {
		t.Fatalf("mkdir snapDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(snapDir, "cs2_user_keys_0_slot0.vcfg"), []byte("pulled"), 0o644); err != nil {
		t.Fatalf("write pulled cfg: %v", err)
	}
	if err := svc.RegisterImportedSnapshot(pulledAcct, SnapshotInfo{
		ID:         snapID,
		AccountID:  pulledAcct,
		CreatedAt:  "2027-01-02T10:00:00Z",
		Note:       "pulled from WebDAV",
		TotalFiles: 1,
		TotalBytes: 6,
		FileHashes: map[string]string{"local/cfg/cs2_user_keys_0_slot0.vcfg": "abc"},
	}); err != nil {
		t.Fatalf("RegisterImportedSnapshot: %v", err)
	}

	// Also plant a pre-restore-only safety snapshot on another account (must NOT appear)
	// and a non-numeric cs2_cfg snapshot dir (must NOT appear).
	const preRestoreOnlyAcct = "888999"
	preDir := filepath.Join(backupDir, "snapshots", preRestoreOnlyAcct, "20270102_100001")
	if err := os.MkdirAll(preDir, 0o755); err != nil {
		t.Fatalf("mkdir preDir: %v", err)
	}
	if err := svc.RegisterImportedSnapshot(preRestoreOnlyAcct, SnapshotInfo{
		ID:        "20270102_100001",
		AccountID: preRestoreOnlyAcct,
		CreatedAt: "2027-01-02T10:00:01Z",
		Note:      preRestoreAutoSnapshotNote,
	}); err != nil {
		t.Fatalf("RegisterImportedSnapshot(pre-restore): %v", err)
	}
	if err := os.MkdirAll(filepath.Join(backupDir, "snapshots", "cs2_cfg", "20270102_100002"), 0o755); err != nil {
		t.Fatalf("mkdir cs2_cfg: %v", err)
	}

	accounts, err := svc.GetBackedUpAccounts()
	if err != nil {
		t.Fatalf("GetBackedUpAccounts: %v", err)
	}
	if len(accounts) != 1 || accounts[0] != pulledAcct {
		t.Fatalf("GetBackedUpAccounts = %v, want [%s]", accounts, pulledAcct)
	}

	lastAt, count := svc.GetAccountBackupSummary(pulledAcct)
	if lastAt != "2027-01-02T10:00:00Z" || count != 1 {
		t.Fatalf("GetAccountBackupSummary = (%q, %d), want (2027-01-02T10:00:00Z, 1)", lastAt, count)
	}
}

func TestRegisterImportedSnapshot_ConcurrentWithServiceSnapshotOps(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatalf("SetBackupPath: %v", err)
	}
	if err := svc.SetRetentionLimit(0); err != nil {
		t.Fatalf("SetRetentionLimit: %v", err)
	}

	const accountID = "123456"
	setupTestSteamUserdata(t, steamDir, accountID)

	// Seed an initial snapshot to exercise concurrent UpdateSnapshotNote/ToggleSnapshotPin.
	initial, err := svc.CreateSnapshot(accountID, "initial")
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}

	const importCount = 8
	var wg sync.WaitGroup
	errCh := make(chan error, importCount+4)

	for i := 0; i < importCount; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			id := fmt.Sprintf("webdav_imp_%02d", i)
			if err := svc.RegisterImportedSnapshot(accountID, SnapshotInfo{
				ID:        id,
				AccountID: accountID,
				CreatedAt: time.Now().Add(time.Duration(i) * time.Second).Format(time.RFC3339),
				Note:      fmt.Sprintf("imported %d", i),
			}); err != nil {
				errCh <- err
			}
		}()
	}

	wg.Add(2)
	go func() {
		defer wg.Done()
		if _, err := svc.UpdateSnapshotNote(accountID, initial.ID, "updated note"); err != nil {
			errCh <- err
		}
	}()
	go func() {
		defer wg.Done()
		if _, err := svc.ToggleSnapshotPin(accountID, initial.ID); err != nil {
			errCh <- err
		}
	}()

	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatalf("concurrent snapshot manifest op failed: %v", e)
	}

	snaps, err := svc.GetSnapshots(accountID)
	if err != nil {
		t.Fatalf("GetSnapshots: %v", err)
	}
	if len(snaps) != 1+importCount {
		t.Fatalf("lost manifest update: got %d snapshots, want %d", len(snaps), 1+importCount)
	}
}
