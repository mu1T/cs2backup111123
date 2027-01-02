package backup

import (
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/testutil"
)

func setupIntegritySnapshot(t *testing.T) (steamDir, backupDir, accountID, snapID string) {
	t.Helper()
	root := testutil.TempDir(t)
	steamDir = filepath.Join(root, "steam")
	backupDir = filepath.Join(root, "backup")
	accountID = "123456"

	cfgDir := filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("mkdir cfgDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "cs2_user_convars_0_slot0.vcfg"), []byte("convars-v1"), 0o644); err != nil {
		t.Fatalf("write convars: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "cs2_user_keys_0_slot0.vcfg"), []byte("keys-v1"), 0o644); err != nil {
		t.Fatalf("write keys: %v", err)
	}

	snap, err := CreateSnapshot(steamDir, backupDir, accountID, "integrity-test")
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	return steamDir, backupDir, accountID, snap.ID
}

func TestVerifySnapshotIntegrity_AllStatuses(t *testing.T) {
	_, backupDir, accountID, snapID := setupIntegritySnapshot(t)

	// 1. Clean healthy snapshot
	rep, err := VerifySnapshotIntegrity(backupDir, accountID, snapID)
	if err != nil {
		t.Fatalf("VerifySnapshotIntegrity clean: %v", err)
	}
	if !rep.Healthy || rep.OKCount != 2 || rep.TotalChecked != 2 || rep.MissingCount != 0 || rep.TamperedCount != 0 || rep.ExtraCount != 0 {
		t.Fatalf("expected healthy 2/2, got %+v", rep)
	}
	for _, f := range rep.Files {
		if f.Status != IntegrityStatusOK || len(f.ExpectedPrefix) != 12 || f.ExpectedPrefix != f.ActualPrefix {
			t.Fatalf("unexpected ok file entry: %+v", f)
		}
	}

	// 2. Introduce tampered, missing, and extra files
	snapDir := filepath.Join(backupDir, "snapshots", accountID, snapID)
	convarsPath := filepath.Join(snapDir, "local", "cfg", "cs2_user_convars_0_slot0.vcfg")
	keysPath := filepath.Join(snapDir, "local", "cfg", "cs2_user_keys_0_slot0.vcfg")
	extraPath := filepath.Join(snapDir, "local", "cfg", "extra_untracked.txt")

	if err := os.WriteFile(convarsPath, []byte("corrupted-data"), 0o644); err != nil {
		t.Fatalf("tamper convars: %v", err)
	}
	if err := os.Remove(keysPath); err != nil {
		t.Fatalf("remove keys: %v", err)
	}
	if err := os.WriteFile(extraPath, []byte("surprise"), 0o644); err != nil {
		t.Fatalf("write extra: %v", err)
	}

	rep2, err := VerifySnapshotIntegrity(backupDir, accountID, snapID)
	if err != nil {
		t.Fatalf("VerifySnapshotIntegrity mutated: %v", err)
	}
	if rep2.Healthy {
		t.Fatalf("expected unhealthy snapshot after tampering")
	}
	if rep2.TamperedCount != 1 || rep2.MissingCount != 1 || rep2.ExtraCount != 1 || rep2.OKCount != 0 || rep2.TotalChecked != 3 {
		t.Fatalf("unexpected counts: %+v", rep2)
	}
	if rep2.Files[0].Status != IntegrityStatusTampered || rep2.Files[0].ExpectedPrefix == rep2.Files[0].ActualPrefix {
		t.Fatalf("expected tampered entry first with mismatched hash prefixes, got %+v", rep2.Files[0])
	}
	if rep2.Files[1].Status != IntegrityStatusMissing {
		t.Fatalf("expected missing entry second, got %+v", rep2.Files[1])
	}
	if rep2.Files[2].Status != IntegrityStatusExtra {
		t.Fatalf("expected extra entry third, got %+v", rep2.Files[2])
	}
}

func TestVerifySnapshotIntegrity_GuardsZipSlipAndTraversal(t *testing.T) {
	_, backupDir, accountID, snapID := setupIntegritySnapshot(t)

	// Reject snapshotID traversal
	if _, err := VerifySnapshotIntegrity(backupDir, accountID, "../escape"); err == nil {
		t.Fatalf("expected error for snapshotID traversal")
	}
	// Reject accountID traversal
	if _, err := VerifySnapshotIntegrity(backupDir, "../escape", snapID); err == nil {
		t.Fatalf("expected error for accountID traversal")
	}

	// Inject Zip-Slip entry into manifest
	m, err := loadManifest(backupDir, accountID)
	if err != nil {
		t.Fatalf("loadManifest: %v", err)
	}
	m.Snapshots[0].FileHashes["../../outside.txt"] = "deadbeefdeadbeef"
	if err := saveManifest(backupDir, accountID, m); err != nil {
		t.Fatalf("saveManifest: %v", err)
	}

	rep, err := VerifySnapshotIntegrity(backupDir, accountID, snapID)
	if err != nil {
		t.Fatalf("VerifySnapshotIntegrity with zip-slip entry: %v", err)
	}
	if rep.Healthy || rep.TamperedCount != 1 || rep.SkippedCount != 1 {
		t.Fatalf("expected zip-slip manifest entry to fail closed as tampered+skipped, got %+v", rep)
	}
}
