package backup

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

// #4: BackupGameCFGWithReport uses atomic mirror swap so a mirror rotation failure
// preserves the previous cs2_cfg mirror intact and leaves no leftover temp dirs.
func TestBackupGameCFGWithReport_AtomicMirrorSyncPreservesPreviousOnFailure(t *testing.T) {
	cfgDir := filepath.Join(testutil.TempDir(t), "game", "csgo", "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	backupDir := testutil.TempDir(t)

	svc, err := NewService(testutil.TempDir(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(testutil.TempDir(t))
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetCS2Path(cfgDir); err != nil {
		t.Fatal(err)
	}

	// First backup populates cs2_cfg mirror with two files.
	if err := os.WriteFile(filepath.Join(cfgDir, "precious.cfg"), []byte("old-precious"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "locked.cfg"), []byte("old-locked"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.BackupGameCFGWithReport("all", nil); err != nil {
		t.Fatalf("first BackupGameCFGWithReport failed: %v", err)
	}

	// Update live cfg and remove locked.cfg from live so a second backup would replace mirror contents.
	if err := os.WriteFile(filepath.Join(cfgDir, "precious.cfg"), []byte("new-precious"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Verify normal atomic replacement works and leaves no .tmp.* or .old.* siblings.
	if _, _, err := svc.BackupGameCFGWithReport("all", nil); err != nil {
		t.Fatalf("second BackupGameCFGWithReport failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(backupDir, "cs2_cfg", "precious.cfg"))
	if err != nil {
		t.Fatalf("read updated mirror failed: %v", err)
	}
	if string(got) != "new-precious" {
		t.Fatalf("expected new-precious, got %q", string(got))
	}
	entries, _ := os.ReadDir(backupDir)
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp.") || strings.Contains(e.Name(), ".old.") {
			t.Errorf("unexpected leftover temp/old mirror sibling: %s", e.Name())
		}
	}

	// On Windows, holding an open file handle inside cs2_cfg blocks directory rename
	// (syncLegacyMirrorAtomic rotation). Under the old os.RemoveAll + CopyDir code,
	// precious.cfg would be deleted even though locked.cfg could not be removed.
	// With atomic mirror sync, precious.cfg MUST remain intact!
	if runtime.GOOS == "windows" {
		if err := os.WriteFile(filepath.Join(cfgDir, "precious.cfg"), []byte("v3-precious"), 0o644); err != nil {
			t.Fatal(err)
		}
		lockHandle, err := os.Open(filepath.Join(backupDir, "cs2_cfg", "locked.cfg"))
		if err != nil {
			t.Fatalf("open lock file failed: %v", err)
		}
		defer lockHandle.Close()

		_, _, backupErr := svc.BackupGameCFGWithReport("all", nil)
		if backupErr == nil {
			t.Fatal("expected mirror sync error while mirror file is locked on Windows")
		}
		if !strings.Contains(backupErr.Error(), "刷新镜像失败") {
			t.Errorf("expected mirror refresh error message, got: %v", backupErr)
		}

		// Previous mirror's unlocked file must NOT have been wiped by os.RemoveAll!
		preserved, readErr := os.ReadFile(filepath.Join(backupDir, "cs2_cfg", "precious.cfg"))
		if readErr != nil {
			t.Fatalf("previous mirror precious.cfg was destroyed on failure: %v", readErr)
		}
		if string(preserved) != "new-precious" {
			t.Errorf("expected previous mirror content 'new-precious', got %q", string(preserved))
		}

		// No leftover .tmp.* / .old.* siblings after failure.
		entries, _ = os.ReadDir(backupDir)
		for _, e := range entries {
			if strings.Contains(e.Name(), ".tmp.") || strings.Contains(e.Name(), ".old.") {
				t.Errorf("unexpected leftover sibling after failed swap: %s", e.Name())
			}
		}
	}
}

// #8-core: GetBackedUpAccounts excludes cfg-only remote_*; ListRemoteBackupDirs includes all remote_*.
func TestRemoteBackups_BackedUpAccountsVsListRemoteDirs(t *testing.T) {
	_, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	userdataBackup := filepath.Join(backupDir, "userdata_backup")
	// Numeric account
	_ = os.MkdirAll(filepath.Join(userdataBackup, "12345", "730"), 0o755)
	// Remote backup with 730 only
	_ = os.MkdirAll(filepath.Join(userdataBackup, "remote_20260401_100000", "730"), 0o755)
	// Remote backup with BOTH 730 and cfg
	_ = os.MkdirAll(filepath.Join(userdataBackup, "remote_20260402_100000", "730"), 0o755)
	_ = os.MkdirAll(filepath.Join(userdataBackup, "remote_20260402_100000", "cfg"), 0o755)
	// Remote backup with CFG ONLY (no 730)
	_ = os.MkdirAll(filepath.Join(userdataBackup, "remote_20260403_100000", "cfg"), 0o755)

	accounts, err := svc.GetBackedUpAccounts()
	if err != nil {
		t.Fatalf("GetBackedUpAccounts failed: %v", err)
	}
	wantAccounts := []string{"12345", "remote_20260401_100000", "remote_20260402_100000"}
	if len(accounts) != len(wantAccounts) {
		t.Fatalf("GetBackedUpAccounts mismatch: got %v, want %v", accounts, wantAccounts)
	}
	for i, w := range wantAccounts {
		if accounts[i] != w {
			t.Errorf("accounts[%d] = %q, want %q", i, accounts[i], w)
		}
	}

	remotes, err := svc.ListRemoteBackupDirs()
	if err != nil {
		t.Fatalf("ListRemoteBackupDirs failed: %v", err)
	}
	wantRemotes := []string{
		"remote_20260403_100000",
		"remote_20260402_100000",
		"remote_20260401_100000",
	}
	if len(remotes) != len(wantRemotes) {
		t.Fatalf("ListRemoteBackupDirs mismatch: got %v, want %v", remotes, wantRemotes)
	}
	for i, w := range wantRemotes {
		if remotes[i] != w {
			t.Errorf("remotes[%d] = %q, want %q", i, remotes[i], w)
		}
	}
}

// #8-core: ListGameCFGVersions includes remote_* dirs that have cfg/, and RestoreGameCFGVersionWithReport
// restores them into game/csgo/cfg while rejecting path traversal.
func TestGameCFGVersions_IncludesAndRestoresRemoteCFG(t *testing.T) {
	cfgDir := filepath.Join(testutil.TempDir(t), "game", "csgo", "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	backupDir := testutil.TempDir(t)

	svc, err := NewService(testutil.TempDir(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(testutil.TempDir(t))
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetCS2Path(cfgDir); err != nil {
		t.Fatal(err)
	}

	// Only a remote cfg backup exists (no cs2_cfg_versions directory yet!).
	remoteWithCfg := filepath.Join(backupDir, "userdata_backup", "remote_20260403_120000", "cfg")
	if err := os.MkdirAll(remoteWithCfg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(remoteWithCfg, "autoexec.cfg"), []byte("echo from-remote-cfg"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Remote without cfg/ should NOT appear in ListGameCFGVersions.
	if err := os.MkdirAll(filepath.Join(backupDir, "userdata_backup", "remote_20260401_120000", "730"), 0o755); err != nil {
		t.Fatal(err)
	}

	versions, err := svc.ListGameCFGVersions()
	if err != nil {
		t.Fatalf("ListGameCFGVersions failed: %v", err)
	}
	if len(versions) != 1 || versions[0] != "remote_20260403_120000" {
		t.Fatalf("expected [remote_20260403_120000], got %v", versions)
	}

	// Seed live cfg so rollback + restore diff work cleanly.
	if err := os.WriteFile(filepath.Join(cfgDir, "autoexec.cfg"), []byte("echo old-local"), 0o644); err != nil {
		t.Fatal(err)
	}

	count, _, err := svc.RestoreGameCFGVersionWithReport("remote_20260403_120000")
	if err != nil {
		t.Fatalf("RestoreGameCFGVersionWithReport(remote) failed: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 file restored, got %d", count)
	}
	got, err := os.ReadFile(filepath.Join(cfgDir, "autoexec.cfg"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "echo from-remote-cfg" {
		t.Errorf("expected remote cfg content, got %q", string(got))
	}

	// Path traversal and malformed remote IDs must be rejected.
	for _, bad := range []string{"../evil", `..\evil`, "remote_../evil", "remote_a/b", `remote_a\b`, "remote_"} {
		if _, _, err := svc.RestoreGameCFGVersionWithReport(bad); err == nil {
			t.Errorf("expected error for invalid versionID %q, got nil", bad)
		}
	}
}

// #8-core: RestoreUserSelectiveWithReport returns a friendly Chinese error when targeting
// a cfg-only remote_* backup (guiding user to Game CFG restore).
func TestRestoreUserSelectiveWithReport_FriendlyErrorOnCfgOnlyRemote(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	remoteID := "remote_20260403_150000"
	if err := os.MkdirAll(filepath.Join(backupDir, "userdata_backup", remoteID, "cfg"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err = svc.RestoreUserSelectiveWithReport("123456", remoteID, nil)
	if err == nil {
		t.Fatal("expected error restoring cfg-only remote backup as userdata, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "通用 CFG") {
		t.Errorf("expected friendly Chinese message mentioning 通用 CFG, got: %s", msg)
	}
}

// #12-core: DeleteRemoteBackup validates remote_ prefix + single-segment traversal and deletes cleanly.
func TestDeleteRemoteBackup_ValidationAndDeletion(t *testing.T) {
	_, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	userdataBackup := filepath.Join(backupDir, "userdata_backup")
	// Protected local numeric account backup that must NEVER be deleted.
	localDir := filepath.Join(userdataBackup, "123456")
	_ = os.MkdirAll(filepath.Join(localDir, "730"), 0o755)
	// Valid remote backup containing a read-only file.
	remoteID := "remote_20260403_180000"
	remoteDir := filepath.Join(userdataBackup, remoteID)
	_ = os.MkdirAll(filepath.Join(remoteDir, "730", "local", "cfg"), 0o755)
	roFile := filepath.Join(remoteDir, "730", "local", "cfg", "cs2_video.txt")
	if err := os.WriteFile(roFile, []byte("locked"), 0o444); err != nil {
		t.Fatal(err)
	}

	// Reject non-remote_, bare remote_, and traversal attempts.
	invalidIDs := []string{
		"",
		"123456",
		"remote_",
		"../remote_20260403_180000",
		`..\remote_20260403_180000`,
		"remote_a/b",
		`remote_a\b`,
		"remote_..foo",
		"remote_../123456",
		"remote_foo:bar",
	}
	for _, bad := range invalidIDs {
		if err := svc.DeleteRemoteBackup(bad); err == nil {
			t.Errorf("DeleteRemoteBackup(%q) should have failed, got nil", bad)
		}
	}

	// Missing remote backup returns error.
	if err := svc.DeleteRemoteBackup("remote_nonexistent"); err == nil {
		t.Error("expected error deleting non-existent remote backup")
	}

	// Local numeric backup must still exist.
	if _, err := os.Stat(localDir); err != nil {
		t.Fatalf("local backup should remain untouched: %v", err)
	}

	// Valid remote backup is deleted cleanly (even with read-only files inside).
	if err := svc.DeleteRemoteBackup(remoteID); err != nil {
		t.Fatalf("DeleteRemoteBackup(%q) failed: %v", remoteID, err)
	}
	if _, err := os.Stat(remoteDir); !os.IsNotExist(err) {
		t.Fatalf("expected remote backup directory to be deleted, stat err=%v", err)
	}
}

func TestDeleteRemoteBackup_RejectsSymlinkOrJunction(t *testing.T) {
	_, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	userdataBackup := filepath.Join(backupDir, "userdata_backup")
	if err := os.MkdirAll(userdataBackup, 0o755); err != nil {
		t.Fatal(err)
	}

	outsideDir := filepath.Join(testutil.TempDir(t), "outside_target")
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	preciousFile := filepath.Join(outsideDir, "precious.txt")
	if err := os.WriteFile(preciousFile, []byte("do-not-delete"), 0o644); err != nil {
		t.Fatal(err)
	}

	linkID := "remote_symlink_test"
	linkPath := filepath.Join(userdataBackup, linkID)
	if err := os.Symlink(outsideDir, linkPath); err != nil {
		if runtime.GOOS != "windows" {
			t.Skipf("os.Symlink unavailable: %v", err)
		}
		// On Windows without Developer Mode / admin rights, NTFS directory junctions
		// still create a reparse point (os.ModeSymlink under os.Lstat) without elevation.
		if out, jErr := exec.Command("cmd", "/C", "mklink", "/J", linkPath, outsideDir).CombinedOutput(); jErr != nil {
			t.Skipf("neither symlink nor junction available: %v (%s)", jErr, string(out))
		}
	}

	// Ensure our test link is indeed recognized as os.ModeSymlink by os.Lstat.
	lfi, err := os.Lstat(linkPath)
	if err != nil {
		t.Fatalf("Lstat on created link failed: %v", err)
	}
	if lfi.Mode()&os.ModeSymlink == 0 {
		t.Skipf("created link does not report os.ModeSymlink (mode=%v)", lfi.Mode())
	}

	if err := svc.DeleteRemoteBackup(linkID); err == nil {
		t.Fatalf("expected DeleteRemoteBackup to reject symlink/junction %q, got nil", linkID)
	}

	// Verify neither the link target nor its contents were harmed.
	got, err := os.ReadFile(preciousFile)
	if err != nil {
		t.Fatalf("outside target file was harmed: %v", err)
	}
	if string(got) != "do-not-delete" {
		t.Errorf("outside target file modified: got %q", string(got))
	}
}
