package backup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

func setupNestedGameCFGEnv(t *testing.T) (*Service, string, string, string) {
	t.Helper()
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	cfgDir := filepath.Join(steamDir, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}

	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	outsideDir := filepath.Join(testutil.TempDir(t), "outside_cfg")
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outsideDir, "secret.cfg"), []byte("echo outside"), 0o644); err != nil {
		t.Fatal(err)
	}

	return svc, cfgDir, backupDir, outsideDir
}

func writeNestedFile(t *testing.T, baseDir, relSlash, content string) {
	t.Helper()
	full := filepath.Join(baseDir, filepath.FromSlash(relSlash))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBackupGameCFG_AllAndCustomPreserveSubdirsAndSkipExcluded(t *testing.T) {
	svc, cfgDir, backupDir, outsideDir := setupNestedGameCFGEnv(t)

	// Depths 0..3 valid files
	writeNestedFile(t, cfgDir, "autoexec.cfg", "echo root")
	writeNestedFile(t, cfgDir, "boot.vcfg", "boot")
	writeNestedFile(t, cfgDir, "mycfg/nades.cfg", "echo nades")
	writeNestedFile(t, cfgDir, "mycfg/pwa_userconfig123.cfg", "pwa")
	writeNestedFile(t, cfgDir, "a/b/smoke.vcfg", "smoke")
	writeNestedFile(t, cfgDir, "a/b/f5eautoexec.cfg", "fivee")
	writeNestedFile(t, cfgDir, "a/b/c/deep.txt", "deep-notes")
	writeNestedFile(t, cfgDir, "a/b/c/gamemode_competitive.cfg", "valve-deep")

	// Excluded: depth 4, hidden dot-dirs, disallowed ext, symlinks/junctions
	writeNestedFile(t, cfgDir, "a/b/c/d/too_deep.cfg", "skip-depth-4")
	writeNestedFile(t, cfgDir, ".git/config.cfg", "skip-hidden-root")
	writeNestedFile(t, cfgDir, "mycfg/.hidden/skip.cfg", "skip-hidden-nested")
	writeNestedFile(t, cfgDir, "mycfg/readme.md", "skip-ext")
	createDirSymlinkOrJunction(t, outsideDir, filepath.Join(cfgDir, "linked_dir"))
	_ = os.Symlink(filepath.Join(outsideDir, "secret.cfg"), filepath.Join(cfgDir, "linked_file.cfg"))

	// 1. Mode "all"
	allCount, allChanges, err := svc.BackupGameCFGWithReport("all", nil)
	if err != nil {
		t.Fatalf("BackupGameCFGWithReport(all) failed: %v", err)
	}
	if allCount != 8 {
		t.Fatalf("all mode count = %d, want 8 (changes=%+v)", allCount, allChanges)
	}

	versions, err := svc.ListGameCFGVersions()
	if err != nil || len(versions) == 0 {
		t.Fatalf("ListGameCFGVersions failed: %v %v", versions, err)
	}
	verDir := filepath.Join(backupDir, "cs2_cfg_versions", versions[0])
	mirrorDir := filepath.Join(backupDir, "cs2_cfg")

	for _, rel := range []string{
		"autoexec.cfg",
		"boot.vcfg",
		"mycfg/nades.cfg",
		"mycfg/pwa_userconfig123.cfg",
		"a/b/smoke.vcfg",
		"a/b/f5eautoexec.cfg",
		"a/b/c/deep.txt",
		"a/b/c/gamemode_competitive.cfg",
	} {
		if _, err := os.Stat(filepath.Join(verDir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("version dir missing %s: %v", rel, err)
		}
		if _, err := os.Stat(filepath.Join(mirrorDir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("mirror dir missing %s: %v", rel, err)
		}
	}
	for _, excluded := range []string{
		"a/b/c/d/too_deep.cfg",
		".git/config.cfg",
		"mycfg/.hidden/skip.cfg",
		"mycfg/readme.md",
		"linked_dir/secret.cfg",
		"linked_file.cfg",
	} {
		if _, err := os.Stat(filepath.Join(mirrorDir, filepath.FromSlash(excluded))); err == nil {
			t.Errorf("excluded file %s should NOT be in mirror", excluded)
		}
	}

	// Verify log changes use POSIX relative paths
	changeKeys := make(map[string]bool, len(allChanges))
	for _, ch := range allChanges {
		changeKeys[ch.Key] = true
		if strings.Contains(ch.Key, `\`) {
			t.Errorf("change key must use POSIX slash, got %q", ch.Key)
		}
	}
	if !changeKeys["mycfg/nades.cfg"] || !changeKeys["a/b/c/deep.txt"] {
		t.Errorf("expected POSIX nested keys in changes, got %v", changeKeys)
	}

	// 2. Mode "custom"
	customCount, customChanges, err := svc.BackupGameCFGWithReport("custom", nil)
	if err != nil {
		t.Fatalf("BackupGameCFGWithReport(custom) failed: %v", err)
	}
	if customCount != 4 {
		t.Fatalf("custom mode count = %d, want 4 (changes=%+v)", customCount, customChanges)
	}
	for _, rel := range []string{"autoexec.cfg", "mycfg/nades.cfg", "a/b/smoke.vcfg", "a/b/c/deep.txt"} {
		if _, err := os.Stat(filepath.Join(mirrorDir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("custom mirror missing player file %s: %v", rel, err)
		}
	}
	for _, nonPlayer := range []string{"boot.vcfg", "mycfg/pwa_userconfig123.cfg", "a/b/f5eautoexec.cfg", "a/b/c/gamemode_competitive.cfg"} {
		if _, err := os.Stat(filepath.Join(mirrorDir, filepath.FromSlash(nonPlayer))); err == nil {
			t.Errorf("custom mirror should exclude non-player file %s", nonPlayer)
		}
	}
}

func TestBackupGameCFG_SelectedPreservesSubdirsAndRejectsTraversal(t *testing.T) {
	svc, cfgDir, backupDir, outsideDir := setupNestedGameCFGEnv(t)

	writeNestedFile(t, cfgDir, "autoexec.cfg", "echo root")
	writeNestedFile(t, cfgDir, "mycfg/nades.cfg", "echo nades")
	writeNestedFile(t, cfgDir, "a/b/c/deep.cfg", "echo deep")
	createDirSymlinkOrJunction(t, outsideDir, filepath.Join(cfgDir, "linked_dir"))
	_ = os.Symlink(filepath.Join(outsideDir, "secret.cfg"), filepath.Join(cfgDir, "linked_file.cfg"))

	// Selected with mix of POSIX relative path, slash-joined full path, and OS full path
	selected := []string{
		"mycfg/nades.cfg",
		filepath.ToSlash(cfgDir) + "/a/b/c/deep.cfg",
		filepath.Join(cfgDir, "autoexec.cfg"),
	}
	count, changes, err := svc.BackupGameCFGWithReport("selected", selected)
	if err != nil {
		t.Fatalf("BackupGameCFGWithReport(selected) failed: %v", err)
	}
	if count != 3 {
		t.Fatalf("selected count = %d, want 3 (changes=%+v)", count, changes)
	}

	mirrorDir := filepath.Join(backupDir, "cs2_cfg")
	versions, _ := svc.ListGameCFGVersions()
	verDir := filepath.Join(backupDir, "cs2_cfg_versions", versions[0])

	for _, rel := range []string{"autoexec.cfg", "mycfg/nades.cfg", "a/b/c/deep.cfg"} {
		gotVer, err := os.ReadFile(filepath.Join(verDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Errorf("selected version dir missing %s: %v", rel, err)
		}
		gotMir, err := os.ReadFile(filepath.Join(mirrorDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Errorf("selected mirror dir missing %s: %v", rel, err)
		}
		if string(gotVer) != string(gotMir) {
			t.Errorf("version vs mirror mismatch for %s", rel)
		}
	}
	// Ensure nested files were NOT flattened to root
	if _, err := os.Stat(filepath.Join(mirrorDir, "nades.cfg")); err == nil {
		t.Errorf("mycfg/nades.cfg must NOT be flattened to root nades.cfg")
	}

	// Verify traversal / outside / symlink selections are rejected fail-closed
	beforeVersions := len(versions)
	badSelections := []struct {
		name string
		path string
	}{
		{"dotdot slash", "../outside.cfg"},
		{"dotdot backslash", `..\outside.cfg`},
		{"nested traversal", "mycfg/../../outside.cfg"},
		{"outside absolute", filepath.Join(outsideDir, "secret.cfg")},
		{"unix absolute", "/etc/passwd.cfg"},
		{"drive relative", "C:secret.cfg"},
		{"null byte", "mycfg/nades\x00.cfg"},
		{"symlink dir escape", "linked_dir/secret.cfg"},
	}

	for _, tc := range badSelections {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := svc.BackupGameCFGWithReport("selected", []string{"autoexec.cfg", tc.path}); err == nil {
				t.Fatalf("expected error rejecting %s (%q), got nil", tc.name, tc.path)
			}
		})
	}

	// If OS permitted creating a file symlink, ensure it is also rejected
	if fi, lErr := os.Lstat(filepath.Join(cfgDir, "linked_file.cfg")); lErr == nil && fi.Mode()&os.ModeSymlink != 0 {
		if _, _, err := svc.BackupGameCFGWithReport("selected", []string{"linked_file.cfg"}); err == nil {
			t.Fatalf("expected error rejecting symlinked file in selected backup, got nil")
		}
	}

	afterVersions, _ := svc.ListGameCFGVersions()
	if len(afterVersions) != beforeVersions {
		t.Errorf("rejected selected backups should not leave empty version dirs: before=%d after=%d", beforeVersions, len(afterVersions))
	}
}

func TestRestoreAndRollbackGameCFG_NestedSubdirectoriesPreserveSiblings(t *testing.T) {
	svc, cfgDir, _, _ := setupNestedGameCFGEnv(t)

	writeNestedFile(t, cfgDir, "autoexec.cfg", "echo v1-root")
	writeNestedFile(t, cfgDir, "mycfg/nades.cfg", "echo v1-nades")
	writeNestedFile(t, cfgDir, "mycfg/keep_sibling.cfg", "echo keep-me")
	writeNestedFile(t, cfgDir, "a/b/c/deep.cfg", "echo v1-deep")

	// Backup selected subset (omitting mycfg/keep_sibling.cfg)
	count, err := svc.BackupGameCFG("selected", []string{"autoexec.cfg", "mycfg/nades.cfg", "a/b/c/deep.cfg"})
	if err != nil || count != 3 {
		t.Fatalf("BackupGameCFG(selected) = %d, %v", count, err)
	}

	// Mutate live files
	writeNestedFile(t, cfgDir, "autoexec.cfg", "echo mutated-root")
	writeNestedFile(t, cfgDir, "mycfg/nades.cfg", "echo mutated-nades")
	writeNestedFile(t, cfgDir, "a/b/c/deep.cfg", "echo mutated-deep")

	restoredCount, err := svc.RestoreGameCFG()
	if err != nil {
		t.Fatalf("RestoreGameCFG failed: %v", err)
	}
	if restoredCount != 3 {
		t.Errorf("RestoreGameCFG count = %d, want 3", restoredCount)
	}

	// Restored files have v1 content
	for rel, want := range map[string]string{
		"autoexec.cfg":       "echo v1-root",
		"mycfg/nades.cfg":    "echo v1-nades",
		"a/b/c/deep.cfg":     "echo v1-deep",
		"mycfg/keep_sibling.cfg": "echo keep-me", // sibling MUST survive!
	} {
		got, err := os.ReadFile(filepath.Join(cfgDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("missing %s after restore: %v", rel, err)
		}
		if string(got) != want {
			t.Errorf("%s after restore = %q, want %q", rel, string(got), want)
		}
	}

	// Rollback restores pre-restore mutated state
	rbCount, err := svc.RollbackGameCFG()
	if err != nil {
		t.Fatalf("RollbackGameCFG failed: %v", err)
	}
	if rbCount < 3 {
		t.Errorf("RollbackGameCFG count = %d, want >= 3", rbCount)
	}
	gotNades, _ := os.ReadFile(filepath.Join(cfgDir, "mycfg", "nades.cfg"))
	if string(gotNades) != "echo mutated-nades" {
		t.Errorf("mycfg/nades.cfg after rollback = %q, want %q", string(gotNades), "echo mutated-nades")
	}
}

func TestRestoreGameCFGVersion_RemoteNestedSubdirectories(t *testing.T) {
	svc, cfgDir, backupDir, _ := setupNestedGameCFGEnv(t)

	writeNestedFile(t, cfgDir, "autoexec.cfg", "echo old-local")
	remoteID := "remote_20261230_120000"
	remoteCfgDir := filepath.Join(backupDir, "userdata_backup", remoteID, "cfg")
	writeNestedFile(t, remoteCfgDir, "mycfg/nades.cfg", "echo remote-nades")
	writeNestedFile(t, remoteCfgDir, "a/b/c/deep.cfg", "echo remote-deep")

	versions, err := svc.ListGameCFGVersions()
	if err != nil {
		t.Fatalf("ListGameCFGVersions failed: %v", err)
	}
	found := false
	for _, v := range versions {
		if v == remoteID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected %s in ListGameCFGVersions(), got %v", remoteID, versions)
	}

	count, changes, err := svc.RestoreGameCFGVersionWithReport(remoteID)
	if err != nil {
		t.Fatalf("RestoreGameCFGVersionWithReport(%s) failed: %v", remoteID, err)
	}
	if count != 2 {
		t.Errorf("restored count = %d, want 2 (changes=%+v)", count, changes)
	}
	for rel, want := range map[string]string{
		"mycfg/nades.cfg": "echo remote-nades",
		"a/b/c/deep.cfg":  "echo remote-deep",
	} {
		got, err := os.ReadFile(filepath.Join(cfgDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("missing restored remote file %s: %v", rel, err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, want %q", rel, string(got), want)
		}
	}
}
