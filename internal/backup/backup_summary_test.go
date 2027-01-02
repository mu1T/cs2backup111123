package backup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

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
