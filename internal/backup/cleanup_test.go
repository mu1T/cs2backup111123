package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"cs2backup/internal/testutil"
)

func TestScanAndCleanBackupResidue(t *testing.T) {
	root := testutil.TempDir(t)
	backupDir := filepath.Join(root, "backup")
	deletedDir := filepath.Join(backupDir, "deleted_cfg")
	cfgDir := filepath.Join(root, "game", "csgo", "cfg")
	subCfgDir := filepath.Join(cfgDir, "sub")
	steamDir := filepath.Join(root, "steam")
	acctCfgDir := filepath.Join(steamDir, "userdata", "123456", "config")

	for _, d := range []string{deletedDir, subCfgDir, acctCfgDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	writeWithAge := func(p, content string, daysOld int) string {
		t.Helper()
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
		ts := time.Now().Add(-time.Duration(daysOld) * 24 * time.Hour)
		if err := os.Chtimes(p, ts, ts); err != nil {
			t.Fatalf("chtimes %s: %v", p, err)
		}
		return p
	}

	// Removable residue files
	oldDeleted := writeWithAge(filepath.Join(deletedDir, "123456_20250101_120000_old.cfg.bak"), "old-del", 30)
	newDeleted := writeWithAge(filepath.Join(deletedDir, "123456_20260101_120000_new.cfg.bak"), "new-del", 2)
	gameBak := writeWithAge(filepath.Join(cfgDir, "autoexec.cfg.txt.bak.20250101_120000"), "game-bak", 15)
	subBak := writeWithAge(filepath.Join(subCfgDir, "practice.cfg.bak.20250102_080000_2"), "sub-bak", 10)
	vdfBak := writeWithAge(filepath.Join(acctCfgDir, "localconfig.vdf.bak.20250103_090000"), "vdf-bak", 20)

	// Read-only residue should still be removed cleanly
	_ = os.Chmod(gameBak, 0o444)

	// Non-backup user files MUST NEVER be matched or deleted
	keepAutoexec := writeWithAge(filepath.Join(cfgDir, "autoexec.cfg"), "sensitivity 1.5", 40)
	keepUserBakCfg := writeWithAge(filepath.Join(cfgDir, "my.bak.cfg"), "echo hi", 40)
	keepLocalVDF := writeWithAge(filepath.Join(acctCfgDir, "localconfig.vdf"), "\"UserLocalConfigStore\" {}", 40)
	keepDeletedNonBak := writeWithAge(filepath.Join(deletedDir, "readme.txt"), "keep", 40)

	// 1. Preview all (minAgeDays = 0)
	preview, err := ScanBackupResidue(backupDir, cfgDir, steamDir, 0)
	if err != nil {
		t.Fatalf("ScanBackupResidue(0): %v", err)
	}
	if preview.TotalFiles != 5 {
		t.Fatalf("expected 5 residue files, got %d (%+v)", preview.TotalFiles, preview.Items)
	}
	if preview.TotalBytes <= 0 {
		t.Fatalf("expected positive total bytes, got %d", preview.TotalBytes)
	}
	if len(preview.Groups) != 3 {
		t.Fatalf("expected 3 groups, got %d", len(preview.Groups))
	}

	// 2. Preview older than 14 days (should match oldDeleted, gameBak, vdfBak)
	preview14, err := ScanBackupResidue(backupDir, cfgDir, steamDir, 14)
	if err != nil {
		t.Fatalf("ScanBackupResidue(14): %v", err)
	}
	if preview14.TotalFiles != 3 {
		t.Fatalf("expected 3 residue files >= 14d, got %d (%+v)", preview14.TotalFiles, preview14.Items)
	}

	// 3. Clean older than 14 days
	clean14, err := CleanBackupResidue(backupDir, cfgDir, steamDir, 14)
	if err != nil {
		t.Fatalf("CleanBackupResidue(14): %v", err)
	}
	if clean14.DeletedFiles != 3 || len(clean14.FailedPaths) != 0 {
		t.Fatalf("expected 3 deleted / 0 failed, got %+v", clean14)
	}
	for _, removed := range []string{oldDeleted, gameBak, vdfBak} {
		if _, err := os.Stat(removed); !os.IsNotExist(err) {
			t.Errorf("expected %s to be deleted", removed)
		}
	}
	for _, kept := range []string{newDeleted, subBak, keepAutoexec, keepUserBakCfg, keepLocalVDF, keepDeletedNonBak} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("expected %s to be preserved, err=%v", kept, err)
		}
	}

	// 4. Clean remaining (minAgeDays = 0)
	cleanAll, err := CleanBackupResidue(backupDir, cfgDir, steamDir, 0)
	if err != nil {
		t.Fatalf("CleanBackupResidue(0): %v", err)
	}
	if cleanAll.DeletedFiles != 2 {
		t.Fatalf("expected 2 remaining residue files deleted, got %+v", cleanAll)
	}
	for _, kept := range []string{keepAutoexec, keepUserBakCfg, keepLocalVDF, keepDeletedNonBak} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("non-backup file %s must never be deleted, err=%v", kept, err)
		}
	}
}

func TestScanBackupResidue_SkipsSymlinks(t *testing.T) {
	root := testutil.TempDir(t)
	backupDir := filepath.Join(root, "backup")
	deletedDir := filepath.Join(backupDir, "deleted_cfg")
	if err := os.MkdirAll(deletedDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	outsideFile := filepath.Join(root, "important.cfg")
	if err := os.WriteFile(outsideFile, []byte("precious"), 0o644); err != nil {
		t.Fatalf("write outside: %v", err)
	}

	linkPath := filepath.Join(deletedDir, "escape.bak")
	if err := os.Symlink(outsideFile, linkPath); err != nil {
		t.Skipf("symlink creation unavailable in this environment: %v", err)
	}

	preview, err := ScanBackupResidue(backupDir, "", "", 0)
	if err != nil {
		t.Fatalf("ScanBackupResidue: %v", err)
	}
	if preview.TotalFiles != 0 {
		t.Fatalf("symlink must not be included in cleanup preview, got %+v", preview.Items)
	}
	if preview.SkippedCount == 0 {
		t.Fatalf("expected SkippedCount > 0 for symlink")
	}

	res, err := CleanBackupResidue(backupDir, "", "", 0)
	if err != nil {
		t.Fatalf("CleanBackupResidue: %v", err)
	}
	if res.DeletedFiles != 0 {
		t.Fatalf("expected 0 deleted files, got %+v", res)
	}
	if _, err := os.Stat(outsideFile); err != nil {
		t.Fatalf("outside target must stay intact: %v", err)
	}
}

func TestIsTimestampedBakName(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"autoexec.cfg.txt.bak.20260101_120000", true},
		{"localconfig.vdf.bak.20260101_120000", true},
		{"autoexec.cfg.bak.20260101_120000_2", true},
		{"autoexec.cfg.bak.20260101", true},
		{"autoexec.cfg", false},
		{"my.bak.cfg", false},
		{"notes.bak.txt", false},
		{"backup.bak", false},
	}
	for _, tc := range cases {
		if got := isTimestampedBakName(tc.name); got != tc.want {
			t.Errorf("isTimestampedBakName(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}
