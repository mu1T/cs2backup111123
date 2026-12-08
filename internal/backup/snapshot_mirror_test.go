package backup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

func TestSyncLegacyMirrorAtomic_ReplacesExistingAndCleansTemp(t *testing.T) {
	tmp := testutil.TempDir(t)
	srcDir := filepath.Join(tmp, "src")
	dstDir := filepath.Join(tmp, "userdata_backup", "12345", "730")

	if err := os.MkdirAll(filepath.Join(dstDir, "local", "cfg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dstDir, "local", "cfg", "cs2_video.txt"), []byte("old-video"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dstDir, "stale.txt"), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(srcDir, "local", "cfg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "local", "cfg", "cs2_video.txt"), []byte("new-video"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "fresh.txt"), []byte("fresh"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := syncLegacyMirrorAtomic(srcDir, dstDir); err != nil {
		t.Fatalf("syncLegacyMirrorAtomic failed: %v", err)
	}

	gotVideo, err := os.ReadFile(filepath.Join(dstDir, "local", "cfg", "cs2_video.txt"))
	if err != nil {
		t.Fatalf("read updated mirror failed: %v", err)
	}
	if string(gotVideo) != "new-video" {
		t.Errorf("expected 'new-video', got %q", string(gotVideo))
	}
	if _, err := os.Stat(filepath.Join(dstDir, "stale.txt")); !os.IsNotExist(err) {
		t.Errorf("expected stale.txt to be removed after atomic swap")
	}
	if _, err := os.Stat(filepath.Join(dstDir, "fresh.txt")); err != nil {
		t.Errorf("expected fresh.txt to exist in mirror: %v", err)
	}

	// Ensure no leftover .tmp.* or .old.* siblings
	entries, err := os.ReadDir(filepath.Dir(dstDir))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp.") || strings.Contains(e.Name(), ".old.") {
			t.Errorf("unexpected leftover temp/old directory: %s", e.Name())
		}
	}
}

func TestSyncLegacyMirrorAtomic_FirstCreationWhenDstMissing(t *testing.T) {
	tmp := testutil.TempDir(t)
	srcDir := filepath.Join(tmp, "src")
	dstDir := filepath.Join(tmp, "userdata_backup", "54321", "730")

	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "a.cfg"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := syncLegacyMirrorAtomic(srcDir, dstDir); err != nil {
		t.Fatalf("syncLegacyMirrorAtomic failed on initial creation: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dstDir, "a.cfg"))
	if err != nil {
		t.Fatalf("expected mirror file: %v", err)
	}
	if string(got) != "hello" {
		t.Errorf("expected 'hello', got %q", string(got))
	}
}

func TestSyncLegacyMirrorAtomic_FailurePreservesExistingMirror(t *testing.T) {
	tmp := testutil.TempDir(t)
	missingSrc := filepath.Join(tmp, "does-not-exist")
	dstDir := filepath.Join(tmp, "userdata_backup", "99999", "730")

	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dstDir, "precious.cfg"), []byte("precious old mirror"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := syncLegacyMirrorAtomic(missingSrc, dstDir)
	if err == nil {
		t.Fatal("expected error when srcDir does not exist, got nil")
	}

	got, readErr := os.ReadFile(filepath.Join(dstDir, "precious.cfg"))
	if readErr != nil {
		t.Fatalf("existing mirror was damaged or removed on failure: %v", readErr)
	}
	if string(got) != "precious old mirror" {
		t.Errorf("existing mirror content changed: got %q", string(got))
	}

	entries, err := os.ReadDir(filepath.Dir(dstDir))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp.") || strings.Contains(e.Name(), ".old.") {
			t.Errorf("unexpected leftover temp/old directory on failure: %s", e.Name())
		}
	}
}

func TestCreateSnapshotWithRetention_PropagatesMirrorError(t *testing.T) {
	tmp := testutil.TempDir(t)
	steamPath := filepath.Join(tmp, "Steam")
	backupPath := filepath.Join(tmp, "Backup")
	accountID := "22222"

	setupTestSteamUserdata(t, steamPath, accountID)

	// Place a regular file at userdata_backup/<accountID> so creating .../730 fails
	mirrorParent := filepath.Join(backupPath, "userdata_backup")
	if err := os.MkdirAll(mirrorParent, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mirrorParent, accountID), []byte("blocker"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, _, err := CreateSnapshotWithRetention(steamPath, backupPath, accountID, "should-report-mirror-err", DefaultRetentionLimit)
	if err == nil {
		t.Fatal("expected CreateSnapshotWithRetention to surface mirror refresh error, got nil")
	}
}
