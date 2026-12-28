package backup

import (
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/testutil"
)

func TestDetectAccountChanges(t *testing.T) {
	tempDir := testutil.TempDir(t)
	steamDir := filepath.Join(tempDir, "steam")
	backupDir := filepath.Join(tempDir, "backups")
	accountID := "123456789"

	cfgDir := filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatal(err)
	}
	videoFile := filepath.Join(cfgDir, "cs2_video.txt")
	if err := os.WriteFile(videoFile, []byte(`"video.cfg" { "setting.defaultres" "1920" }`), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. Before any backup exists, live files are flagged as unbacked-up changes.
	s1, err := DetectAccountChanges(steamDir, backupDir, accountID)
	if err != nil {
		t.Fatalf("DetectAccountChanges (no backup) failed: %v", err)
	}
	if s1.HasBackup || !s1.HasChanges || s1.AddedCount != 1 || s1.Fingerprint == "" {
		t.Fatalf("unexpected summary before backup: %+v", s1)
	}

	// 2. After creating a backup snapshot, no changes remain.
	if _, err := CreateSnapshot(steamDir, backupDir, accountID, "baseline"); err != nil {
		t.Fatalf("CreateSnapshot failed: %v", err)
	}
	s2, err := DetectAccountChanges(steamDir, backupDir, accountID)
	if err != nil {
		t.Fatalf("DetectAccountChanges (clean) failed: %v", err)
	}
	if !s2.HasBackup || s2.HasChanges || s2.ChangedCount != 0 {
		t.Fatalf("expected clean state after backup, got %+v", s2)
	}

	// 3. Modifying an existing file and adding a new one produces exact counts and a new fingerprint.
	if err := os.WriteFile(videoFile, []byte(`"video.cfg" { "setting.defaultres" "1440" }`), 0644); err != nil {
		t.Fatal(err)
	}
	keysFile := filepath.Join(cfgDir, "cs2_user_keys_0_slot0.vcfg")
	if err := os.WriteFile(keysFile, []byte(`"config" { "bindings" { "f" "+lookatweapon" } }`), 0644); err != nil {
		t.Fatal(err)
	}

	s3, err := DetectAccountChanges(steamDir, backupDir, accountID)
	if err != nil {
		t.Fatalf("DetectAccountChanges (dirty) failed: %v", err)
	}
	if !s3.HasBackup || !s3.HasChanges || s3.ModifiedCount != 1 || s3.AddedCount != 1 || s3.ChangedCount != 2 {
		t.Fatalf("unexpected dirty summary: %+v", s3)
	}
	if s3.Fingerprint == "" || s3.Fingerprint == s1.Fingerprint {
		t.Errorf("expected distinct non-empty fingerprint, got %q", s3.Fingerprint)
	}

	// 4. Deleting a backed-up file is also detected.
	if err := os.Remove(videoFile); err != nil {
		t.Fatal(err)
	}
	s4, err := DetectAccountChanges(steamDir, backupDir, accountID)
	if err != nil {
		t.Fatalf("DetectAccountChanges (deleted) failed: %v", err)
	}
	if !s4.HasChanges || s4.DeletedCount != 1 || s4.AddedCount != 1 {
		t.Fatalf("unexpected deleted summary: %+v", s4)
	}
	if s4.Fingerprint == s3.Fingerprint {
		t.Errorf("expected fingerprint to change after deletion")
	}
}

func TestDetectAccountChanges_NoFalsePositiveAfterRestore(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	const accountID = "987654"
	cfgDir := filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	videoFile := filepath.Join(cfgDir, "cs2_video.txt")
	if err := os.WriteFile(videoFile, []byte(`"video.cfg" { "setting.defaultres" "1920" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	snap1, err := svc.CreateSnapshot(accountID, "v1")
	if err != nil {
		t.Fatal(err)
	}

	// Modify live config and restore back to v1 (which prepends "还原前自动留底" as Snapshots[0])
	if err := os.WriteFile(videoFile, []byte(`"video.cfg" { "setting.defaultres" "1440" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RestoreVersionSelective(accountID, snap1.ID, nil); err != nil {
		t.Fatalf("RestoreVersionSelective failed: %v", err)
	}

	// Immediately after restore, live matches restored mirror -> sniffer must NOT fire false positive.
	afterRestore, err := svc.DetectAccountChanges(accountID)
	if err != nil {
		t.Fatalf("DetectAccountChanges failed: %v", err)
	}
	if !afterRestore.HasBackup || afterRestore.HasChanges || afterRestore.ChangedCount != 0 {
		t.Fatalf("expected zero changes immediately after restore, got %+v", afterRestore)
	}

	// A genuine subsequent edit must still be detected.
	if err := os.WriteFile(videoFile, []byte(`"video.cfg" { "setting.defaultres" "1280" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	afterEdit, err := svc.DetectAccountChanges(accountID)
	if err != nil {
		t.Fatalf("DetectAccountChanges after edit failed: %v", err)
	}
	if !afterEdit.HasChanges || afterEdit.ModifiedCount != 1 {
		t.Fatalf("expected 1 modified file after real edit, got %+v", afterEdit)
	}
}

func TestDetectAccountChanges_IgnoresCloudSyncFilesInLiveAndManifest(t *testing.T) {
	tempDir := testutil.TempDir(t)
	steamDir := filepath.Join(tempDir, "steam")
	backupDir := filepath.Join(tempDir, "backups")
	accountID := "777888"

	root730 := filepath.Join(steamDir, "userdata", accountID, "730")
	cfgDir := filepath.Join(root730, "local", "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}

	videoFile := filepath.Join(cfgDir, "cs2_video.txt")
	if err := os.WriteFile(videoFile, []byte("res 1920"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Seed cloud-sync noise files before snapshot so they are captured inside the snapshot manifest.
	remoteCache := filepath.Join(root730, "remotecache.vdf")
	lastClouded := filepath.Join(cfgDir, "cs2_user_keys_0_slot0.vcfg_lastclouded")
	upperClouded := filepath.Join(cfgDir, "CS2_MACHINE_CONVARS.VCFG_LASTCLOUDED")
	if err := os.WriteFile(remoteCache, []byte("cloud-v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lastClouded, []byte("lastclouded-v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(upperClouded, []byte("upper-v1"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := CreateSnapshot(steamDir, backupDir, accountID, "baseline"); err != nil {
		t.Fatalf("CreateSnapshot failed: %v", err)
	}

	// Mutating / deleting / adding cloud-sync noise files must NOT produce any diff (including Deleted diffs
	// even though the snapshot manifest itself recorded those files).
	if err := os.WriteFile(remoteCache, []byte("cloud-v2-changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(lastClouded); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(upperClouded); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "RemoteCache.VDF"), []byte("nested-case"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "new_file.vcfg_lastclouded"), []byte("new-cloud"), 0o644); err != nil {
		t.Fatal(err)
	}

	summary, err := DetectAccountChanges(steamDir, backupDir, accountID)
	if err != nil {
		t.Fatalf("DetectAccountChanges failed: %v", err)
	}
	if summary.HasChanges || summary.ChangedCount != 0 || summary.AddedCount != 0 || summary.ModifiedCount != 0 || summary.DeletedCount != 0 {
		t.Fatalf("expected cloud-sync files to be ignored in live & manifest, got %+v", summary)
	}

	// Also verify before-any-backup case ignores only-cloud files.
	accountOnlyCloud := "777889"
	onlyCloudDir := filepath.Join(steamDir, "userdata", accountOnlyCloud, "730", "local", "cfg")
	if err := os.MkdirAll(onlyCloudDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(steamDir, "userdata", accountOnlyCloud, "730", "remotecache.vdf"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(onlyCloudDir, "keys.vcfg_lastclouded"), []byte("y"), 0o644)

	noBackupSummary, err := DetectAccountChanges(steamDir, backupDir, accountOnlyCloud)
	if err != nil {
		t.Fatalf("DetectAccountChanges (only cloud) failed: %v", err)
	}
	if noBackupSummary.HasChanges || noBackupSummary.ChangedCount != 0 {
		t.Fatalf("expected no changes when only cloud-sync files exist, got %+v", noBackupSummary)
	}
}

