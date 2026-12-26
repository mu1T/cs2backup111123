package backup

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/testutil"
)

func TestClassifyUserdataFile(t *testing.T) {
	tests := []struct {
		relPath string
		want    string
	}{
		{"local/cfg/cs2_user_keys_0_slot0.vcfg", RestoreCategoryKeys},
		{"LOCAL\\CFG\\CS2_USER_KEYS.VCFG", RestoreCategoryKeys},
		{"local/cfg/cs2_user_convars_0_slot0.vcfg", RestoreCategoryConvars},
		{"local/cfg/CS2_USER_CONVARS.vcfg", RestoreCategoryConvars},
		{"local/cfg/cs2_video.txt", RestoreCategoryVideo},
		{"./local/cfg/CS2_VIDEO.TXT", RestoreCategoryVideo},
		{"local/cfg/cs2_machine_convars.vcfg", RestoreCategoryMachine},
		{"local/cfg/cs2_machine_convars_0_slot0.vcfg", RestoreCategoryMachine},
		{"local/cfg/autoexec.cfg", RestoreCategoryOther},
		{"local/cfg/subdir/cs2_video.txt", RestoreCategoryOther},
		{"remote/cfg/cs2_user_keys_0_slot0.vcfg", RestoreCategoryOther},
		{"remote/cs2_custom.dat", RestoreCategoryOther},
	}

	for _, tc := range tests {
		if got := ClassifyUserdataFile(tc.relPath); got != tc.want {
			t.Errorf("ClassifyUserdataFile(%q) = %q, want %q", tc.relPath, got, tc.want)
		}
	}
}

func TestIsFullRestoreSelection(t *testing.T) {
	if !IsFullRestoreSelection(nil) {
		t.Error("nil categories should be treated as full restore")
	}
	if !IsFullRestoreSelection([]string{}) {
		t.Error("empty categories should be treated as full restore")
	}
	if !IsFullRestoreSelection([]string{"keys", "convars", "video", "machine", "other"}) {
		t.Error("all 5 categories should be treated as full restore")
	}
	if !IsFullRestoreSelection([]string{"KEYS", "convars", "Video", "machine", "other", "keys"}) {
		t.Error("case-insensitive / duplicate full selection should be treated as full restore")
	}
	if IsFullRestoreSelection([]string{"keys", "convars", "machine", "other"}) {
		t.Error("4 categories without video should NOT be treated as full restore")
	}
	if IsFullRestoreSelection([]string{"video"}) {
		t.Error("single category should NOT be treated as full restore")
	}
}

func writeTestFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}
}

func readTestFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

func TestCopyDirFiltered(t *testing.T) {
	tmp := testutil.TempDir(t)
	src := filepath.Join(tmp, "src")
	dst := filepath.Join(tmp, "dst")

	writeTestFiles(t, src, map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg":    "src-keys",
		"local/cfg/cs2_user_convars_0_slot0.vcfg": "src-convars",
		"local/cfg/cs2_video.txt":                 "src-video",
		"local/cfg/cs2_machine_convars.vcfg":      "src-machine",
		"remote/extra.dat":                        "src-other",
	})
	writeTestFiles(t, dst, map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "dst-keys",
		"local/cfg/cs2_video.txt":              "dst-video-keep",
		"remote/keep_only_in_dst.dat":          "dst-only",
	})

	selected := map[string]bool{
		RestoreCategoryKeys:    true,
		RestoreCategoryConvars: true,
	}
	if err := CopyDirFiltered(src, dst, selected); err != nil {
		t.Fatalf("CopyDirFiltered failed: %v", err)
	}

	if got := string(readTestFile(t, filepath.Join(dst, "local", "cfg", "cs2_user_keys_0_slot0.vcfg"))); got != "src-keys" {
		t.Errorf("keys should be overwritten, got %q", got)
	}
	if got := string(readTestFile(t, filepath.Join(dst, "local", "cfg", "cs2_user_convars_0_slot0.vcfg"))); got != "src-convars" {
		t.Errorf("convars should be copied, got %q", got)
	}
	if got := string(readTestFile(t, filepath.Join(dst, "local", "cfg", "cs2_video.txt"))); got != "dst-video-keep" {
		t.Errorf("video should remain unchanged, got %q", got)
	}
	if got := string(readTestFile(t, filepath.Join(dst, "remote", "keep_only_in_dst.dat"))); got != "dst-only" {
		t.Errorf("unselected dst-only file should be preserved, got %q", got)
	}
	if _, err := os.Stat(filepath.Join(dst, "local", "cfg", "cs2_machine_convars.vcfg")); !os.IsNotExist(err) {
		t.Errorf("unselected machine file should not be copied")
	}
}

func TestService_RestoreUserSelective_PreservesVideoAndSupportsRollback(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	const srcAcc = "111000"
	const dstAcc = "222000"

	srcRoot := filepath.Join(steamDir, "userdata", srcAcc, "730")
	dstRoot := filepath.Join(steamDir, "userdata", dstAcc, "730")

	writeTestFiles(t, srcRoot, map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg":    "SRC_KEYS",
		"local/cfg/cs2_user_convars_0_slot0.vcfg": "SRC_CONVARS",
		"local/cfg/cs2_video.txt":                 "SRC_VIDEO_1920x1080",
		"local/cfg/cs2_machine_convars.vcfg":      "SRC_MACHINE",
		"remote/notes.txt":                        "SRC_OTHER",
	})
	origVideoBytes := []byte("DST_VIDEO_1280x960\r\nexact-bytes")
	writeTestFiles(t, dstRoot, map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg":    "DST_KEYS",
		"local/cfg/cs2_user_convars_0_slot0.vcfg": "DST_CONVARS",
		"local/cfg/cs2_video.txt":                 string(origVideoBytes),
		"local/cfg/cs2_machine_convars.vcfg":      "DST_MACHINE",
		"remote/dst_only_extra.txt":               "DST_EXTRA_KEEP",
	})

	if err := svc.BackupUser(srcAcc); err != nil {
		t.Fatalf("BackupUser failed: %v", err)
	}

	// Selective restore without video
	err = svc.RestoreUserSelective(dstAcc, srcAcc, []string{
		RestoreCategoryKeys,
		RestoreCategoryConvars,
		RestoreCategoryMachine,
		RestoreCategoryOther,
	})
	if err != nil {
		t.Fatalf("RestoreUserSelective failed: %v", err)
	}

	// Video must remain byte-for-byte identical
	gotVideo := readTestFile(t, filepath.Join(dstRoot, "local", "cfg", "cs2_video.txt"))
	if !bytes.Equal(gotVideo, origVideoBytes) {
		t.Fatalf("cs2_video.txt modified: got %q, want %q", gotVideo, origVideoBytes)
	}
	// Selected categories must be updated
	if got := string(readTestFile(t, filepath.Join(dstRoot, "local", "cfg", "cs2_user_keys_0_slot0.vcfg"))); got != "SRC_KEYS" {
		t.Errorf("keys = %q, want SRC_KEYS", got)
	}
	if got := string(readTestFile(t, filepath.Join(dstRoot, "local", "cfg", "cs2_user_convars_0_slot0.vcfg"))); got != "SRC_CONVARS" {
		t.Errorf("convars = %q, want SRC_CONVARS", got)
	}
	if got := string(readTestFile(t, filepath.Join(dstRoot, "local", "cfg", "cs2_machine_convars.vcfg"))); got != "SRC_MACHINE" {
		t.Errorf("machine = %q, want SRC_MACHINE", got)
	}
	if got := string(readTestFile(t, filepath.Join(dstRoot, "remote", "notes.txt"))); got != "SRC_OTHER" {
		t.Errorf("other = %q, want SRC_OTHER", got)
	}
	// Extra file in dst must NOT be cleared during selective restore
	if got := string(readTestFile(t, filepath.Join(dstRoot, "remote", "dst_only_extra.txt"))); got != "DST_EXTRA_KEEP" {
		t.Errorf("extra dst file should be preserved, got %q", got)
	}

	// Pre-restore rollback archive & auto snapshot must exist
	if !svc.HasUserRollback(dstAcc) {
		t.Fatal("expected HasUserRollback to be true after selective restore")
	}
	snaps, err := svc.GetSnapshots(dstAcc)
	if err != nil {
		t.Fatalf("GetSnapshots failed: %v", err)
	}
	if len(snaps) == 0 || snaps[0].Note != "还原前自动留底" {
		t.Fatalf("expected pre-restore auto snapshot, got %+v", snaps)
	}

	// One-click rollback must restore original pre-restore state
	if err := svc.RollbackUserRestore(dstAcc); err != nil {
		t.Fatalf("RollbackUserRestore failed: %v", err)
	}
	if got := string(readTestFile(t, filepath.Join(dstRoot, "local", "cfg", "cs2_user_keys_0_slot0.vcfg"))); got != "DST_KEYS" {
		t.Errorf("after rollback keys = %q, want DST_KEYS", got)
	}
	if got := readTestFile(t, filepath.Join(dstRoot, "local", "cfg", "cs2_video.txt")); !bytes.Equal(got, origVideoBytes) {
		t.Errorf("after rollback video mismatch")
	}
}

func TestService_RestoreUserSelective_SelfRestoreDoesNotClobberSourceMirror(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	const acc = "333000"
	root := filepath.Join(steamDir, "userdata", acc, "730")
	writeTestFiles(t, root, map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "BACKUP_KEYS",
		"local/cfg/cs2_video.txt":              "BACKUP_VIDEO",
	})
	if err := svc.BackupUser(acc); err != nil {
		t.Fatalf("BackupUser failed: %v", err)
	}

	// Mutate live files
	writeTestFiles(t, root, map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "LIVE_KEYS_CHANGED",
		"local/cfg/cs2_video.txt":              "LIVE_VIDEO_KEEP",
	})

	// Self selective restore of keys only
	if err := svc.RestoreUserSelective(acc, acc, []string{RestoreCategoryKeys}); err != nil {
		t.Fatalf("self RestoreUserSelective failed: %v", err)
	}

	if got := string(readTestFile(t, filepath.Join(root, "local", "cfg", "cs2_user_keys_0_slot0.vcfg"))); got != "BACKUP_KEYS" {
		t.Errorf("keys = %q, want BACKUP_KEYS (source mirror must not be clobbered before restore)", got)
	}
	if got := string(readTestFile(t, filepath.Join(root, "local", "cfg", "cs2_video.txt"))); got != "LIVE_VIDEO_KEEP" {
		t.Errorf("video = %q, want LIVE_VIDEO_KEEP", got)
	}
}

func TestService_RestoreVersionSelective_AndFullRestore(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	const acc = "444000"
	root := filepath.Join(steamDir, "userdata", acc, "730")
	writeTestFiles(t, root, map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "SNAP_KEYS",
		"local/cfg/cs2_video.txt":              "SNAP_VIDEO",
	})
	snap, err := svc.CreateSnapshot(acc, "基线快照")
	if err != nil {
		t.Fatalf("CreateSnapshot failed: %v", err)
	}

	// Mutate live directory + add an extra file
	writeTestFiles(t, root, map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "LIVE_KEYS",
		"local/cfg/cs2_video.txt":              "LIVE_VIDEO",
		"remote/live_extra.dat":                "LIVE_EXTRA",
	})

	// 1. Selective restore: only keys
	res, err := svc.RestoreVersionSelective(acc, snap.ID, []string{RestoreCategoryKeys})
	if err != nil {
		t.Fatalf("RestoreVersionSelective failed: %v", err)
	}
	if !res.Selective {
		t.Errorf("expected Selective=true")
	}
	if len(res.Categories) != 1 || res.Categories[0] != RestoreCategoryKeys {
		t.Errorf("unexpected categories: %+v", res.Categories)
	}
	if got := string(readTestFile(t, filepath.Join(root, "local", "cfg", "cs2_user_keys_0_slot0.vcfg"))); got != "SNAP_KEYS" {
		t.Errorf("keys = %q, want SNAP_KEYS", got)
	}
	if got := string(readTestFile(t, filepath.Join(root, "local", "cfg", "cs2_video.txt"))); got != "LIVE_VIDEO" {
		t.Errorf("video = %q, want LIVE_VIDEO", got)
	}
	if got := string(readTestFile(t, filepath.Join(root, "remote", "live_extra.dat"))); got != "LIVE_EXTRA" {
		t.Errorf("extra file should survive selective restore, got %q", got)
	}

	// 2. Full restore (empty categories) should clear extra live file and restore video
	resFull, err := svc.RestoreVersionSelective(acc, snap.ID, nil)
	if err != nil {
		t.Fatalf("RestoreVersionSelective full failed: %v", err)
	}
	if resFull.Selective {
		t.Errorf("expected Selective=false for full restore")
	}
	if got := string(readTestFile(t, filepath.Join(root, "local", "cfg", "cs2_video.txt"))); got != "SNAP_VIDEO" {
		t.Errorf("video = %q, want SNAP_VIDEO", got)
	}
	if _, err := os.Stat(filepath.Join(root, "remote", "live_extra.dat")); !os.IsNotExist(err) {
		t.Errorf("extra live file should be removed during full restore")
	}
}

func TestService_RestoreSelective_InvalidCategory(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	_ = svc.SetBackupPath(backupDir)

	if err := svc.RestoreUserSelective("123", "123", []string{"invalid_cat"}); err == nil {
		t.Fatal("expected error for unknown category")
	}
	if _, err := svc.RestoreVersionSelective("123", "v1", []string{"invalid_cat"}); err == nil {
		t.Fatal("expected error for unknown category")
	}
}

func TestService_RestoreUserSelective_OverwritesReadOnlyVideoConfig(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	const srcAcc = "111001"
	const dstAcc = "222001"

	srcRoot := filepath.Join(steamDir, "userdata", srcAcc, "730")
	dstRoot := filepath.Join(steamDir, "userdata", dstAcc, "730")

	writeTestFiles(t, srcRoot, map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "SRC_KEYS",
		"local/cfg/cs2_video.txt":              "SRC_VIDEO_NEW",
	})
	writeTestFiles(t, dstRoot, map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "DST_KEYS",
		"local/cfg/cs2_video.txt":              "DST_VIDEO_LOCKED",
	})

	srcVideo := filepath.Join(srcRoot, "local", "cfg", "cs2_video.txt")
	dstVideo := filepath.Join(dstRoot, "local", "cfg", "cs2_video.txt")
	if err := os.Chmod(srcVideo, 0o444); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(srcVideo, 0o644) }()
	if err := os.Chmod(dstVideo, 0o444); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(dstVideo, 0o644) }()

	if err := svc.BackupUser(srcAcc); err != nil {
		t.Fatalf("BackupUser failed: %v", err)
	}

	// Partial selective restore (2 of 5 categories -> CopyDirFiltered path) with locked dst cs2_video.txt.
	if err := svc.RestoreUserSelective(dstAcc, srcAcc, []string{RestoreCategoryKeys, RestoreCategoryVideo}); err != nil {
		t.Fatalf("RestoreUserSelective onto read-only cs2_video.txt failed: %v", err)
	}

	if got := string(readTestFile(t, dstVideo)); got != "SRC_VIDEO_NEW" {
		t.Fatalf("dst cs2_video.txt = %q, want %q", got, "SRC_VIDEO_NEW")
	}
}
