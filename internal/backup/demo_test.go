package backup

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/testutil"
)

func TestScanAndDeleteDemoFiles(t *testing.T) {
	root := testutil.TempDir(t)
	csgoDir := filepath.Join(root, "Counter-Strike Global Offensive", "game", "csgo")
	cfgDir := filepath.Join(csgoDir, "cfg")
	replaysDir := filepath.Join(csgoDir, "replays")

	for _, d := range []string{cfgDir, replaysDir, filepath.Join(replaysDir, "nested.dem")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	writeAged := func(p, content string, daysOld int) {
		t.Helper()
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
		ts := time.Now().Add(-time.Duration(daysOld) * 24 * time.Hour)
		if err := os.Chtimes(p, ts, ts); err != nil {
			t.Fatalf("chtimes %s: %v", p, err)
		}
	}

	// Whitelisted demos + matching sidecars
	match1Dem := filepath.Join(replaysDir, "match730_0001.dem")
	match1Info := filepath.Join(replaysDir, "match730_0001.dem.info")
	writeAged(match1Dem, "01234567890123456789", 10) // 20 bytes
	writeAged(match1Info, "info-sidecar", 10)         // 12 bytes

	match2Dem := filepath.Join(replaysDir, "match730_0002.DEM")
	writeAged(match2Dem, "small", 2) // 5 bytes, no sidecar

	manualDem := filepath.Join(csgoDir, "pov_manual.dem")
	writeAged(manualDem, "012345678901234567890123456789", 35) // 30 bytes
	_ = atomicfile.SetReadOnly(manualDem, true)

	// Non-demo files MUST NOT be scanned or deleted
	orphanInfo := filepath.Join(replaysDir, "orphan.dem.info")
	writeAged(orphanInfo, "orphan", 20)
	replaysTxt := filepath.Join(replaysDir, "notes.txt")
	writeAged(replaysTxt, "keep me", 20)
	pakFile := filepath.Join(csgoDir, "pak01_dir.vpk")
	writeAged(pakFile, "game-data", 20)
	autoexec := filepath.Join(cfgDir, "autoexec.cfg")
	writeAged(autoexec, "sensitivity 1.5", 20)

	report, err := ScanDemoFiles(cfgDir)
	if err != nil {
		t.Fatalf("ScanDemoFiles failed: %v", err)
	}
	if report.ReplaysDir != replaysDir {
		t.Errorf("ReplaysDir = %q, want %q", report.ReplaysDir, replaysDir)
	}
	if report.TotalCount != 3 {
		t.Fatalf("TotalCount = %d, want 3 (%+v)", report.TotalCount, report.Items)
	}
	// TotalBytes = (20+12) + 5 + 30 = 67
	if report.TotalBytes != 67 {
		t.Errorf("TotalBytes = %d, want 67", report.TotalBytes)
	}
	// Sorted by total bytes descending: match1 (32) -> manual (30) -> match2 (5)
	if report.Items[0].RelPath != "replays/match730_0001.dem" || !report.Items[0].HasInfoSidecar || report.Items[0].InfoSizeBytes != 12 {
		t.Errorf("unexpected items[0]: %+v", report.Items[0])
	}
	if report.Items[0].AgeDays < 9 || report.Items[0].AgeDays > 11 {
		t.Errorf("unexpected items[0].AgeDays = %d", report.Items[0].AgeDays)
	}
	if report.Items[1].RelPath != "csgo/pov_manual.dem" || report.Items[1].Folder != DemoFolderCSGO {
		t.Errorf("unexpected items[1]: %+v", report.Items[1])
	}
	if report.Items[2].RelPath != "replays/match730_0002.DEM" || report.Items[2].HasInfoSidecar {
		t.Errorf("unexpected items[2]: %+v", report.Items[2])
	}

	// Attempt deleting valid demos alongside malicious/disallowed paths
	delRes, err := DeleteDemoFiles(cfgDir, []string{
		"replays/match730_0001.dem",
		"replays/match730_0001.dem", // duplicate must be ignored
		"csgo/pov_manual.dem",       // read-only demo must be deleted cleanly
		"replays/missing.dem",       // missing -> skipped
		"../cfg/autoexec.cfg",       // traversal -> rejected
		"replays/../cfg/autoexec.cfg",
		"cfg/autoexec.cfg",
		"replays/notes.txt",       // non-.dem -> rejected
		"replays/orphan.dem.info", // sidecar cannot be deleted directly -> rejected
		"csgo/pak01_dir.vpk",      // non-.dem -> rejected
		autoexec,                  // absolute path -> rejected
	})
	if err != nil {
		t.Fatalf("DeleteDemoFiles failed: %v", err)
	}
	if delRes.DeletedCount != 2 {
		t.Errorf("DeletedCount = %d, want 2 (%+v)", delRes.DeletedCount, delRes)
	}
	if delRes.SidecarsDeleted != 1 {
		t.Errorf("SidecarsDeleted = %d, want 1", delRes.SidecarsDeleted)
	}
	// Freed: 20 + 12 + 30 = 62
	if delRes.FreedBytes != 62 {
		t.Errorf("FreedBytes = %d, want 62", delRes.FreedBytes)
	}
	if len(delRes.SkippedRelPaths) != 1 || delRes.SkippedRelPaths[0] != "replays/missing.dem" {
		t.Errorf("unexpected SkippedRelPaths: %+v", delRes.SkippedRelPaths)
	}
	if len(delRes.FailedRelPaths) != 7 {
		t.Errorf("expected 7 rejected invalid paths in FailedRelPaths, got %d (%+v)", len(delRes.FailedRelPaths), delRes.FailedRelPaths)
	}

	// Deleted files and matching sidecar are gone
	for _, gone := range []string{match1Dem, match1Info, manualDem} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("expected %s to be deleted", gone)
		}
	}
	// Unselected demos and non-demo files remain untouched
	for _, kept := range []string{match2Dem, orphanInfo, replaysTxt, pakFile, autoexec} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("expected %s to remain intact, err=%v", kept, err)
		}
	}
}

func TestScanDemoFiles_MissingReplaysDir(t *testing.T) {
	root := testutil.TempDir(t)
	csgoDir := filepath.Join(root, "game", "csgo")
	cfgDir := filepath.Join(csgoDir, "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	manualDem := filepath.Join(csgoDir, "only_manual.dem")
	if err := os.WriteFile(manualDem, []byte("demo"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	report, err := ScanDemoFiles(cfgDir)
	if err != nil {
		t.Fatalf("ScanDemoFiles should not fail when replays/ does not exist: %v", err)
	}
	if report.TotalCount != 1 || report.Items[0].RelPath != "csgo/only_manual.dem" {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestDemoFiles_SkipsSymlinks(t *testing.T) {
	root := testutil.TempDir(t)
	csgoDir := filepath.Join(root, "game", "csgo")
	cfgDir := filepath.Join(csgoDir, "cfg")
	replaysDir := filepath.Join(csgoDir, "replays")
	for _, d := range []string{cfgDir, replaysDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
	}

	outsideTarget := filepath.Join(root, "precious.bin")
	outsideSidecar := filepath.Join(root, "precious_sidecar.bin")
	if err := os.WriteFile(outsideTarget, []byte("keep-target"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	if err := os.WriteFile(outsideSidecar, []byte("keep-sidecar"), 0o644); err != nil {
		t.Fatalf("write sidecar: %v", err)
	}

	// Symlinked .dem
	linkDem := filepath.Join(replaysDir, "escape.dem")
	if err := os.Symlink(outsideTarget, linkDem); err != nil {
		t.Skipf("symlink creation unavailable in this environment: %v", err)
	}

	// Real .dem with symlinked .dem.info sidecar
	realDem := filepath.Join(replaysDir, "real.dem")
	if err := os.WriteFile(realDem, []byte("real-demo"), 0o644); err != nil {
		t.Fatalf("write real dem: %v", err)
	}
	linkInfo := filepath.Join(replaysDir, "real.dem.info")
	if err := os.Symlink(outsideSidecar, linkInfo); err != nil {
		t.Skipf("symlink creation unavailable in this environment: %v", err)
	}

	report, err := ScanDemoFiles(cfgDir)
	if err != nil {
		t.Fatalf("ScanDemoFiles failed: %v", err)
	}
	if report.TotalCount != 1 || report.Items[0].Name != "real.dem" {
		t.Fatalf("expected only real.dem scanned, got %+v", report.Items)
	}
	if report.Items[0].HasInfoSidecar {
		t.Errorf("symlinked .dem.info must not be reported as sidecar")
	}
	if report.SkippedSymlinks < 2 {
		t.Errorf("expected SkippedSymlinks >= 2 (demo symlink + sidecar symlink), got %d", report.SkippedSymlinks)
	}

	delRes, err := DeleteDemoFiles(cfgDir, []string{"replays/escape.dem", "replays/real.dem"})
	if err != nil {
		t.Fatalf("DeleteDemoFiles failed: %v", err)
	}
	if delRes.DeletedCount != 1 || delRes.SidecarsDeleted != 0 {
		t.Errorf("expected 1 real demo deleted and 0 symlink sidecars deleted, got %+v", delRes)
	}
	if delRes.SkippedSymlinks < 2 {
		t.Errorf("expected SkippedSymlinks >= 2 during delete, got %d", delRes.SkippedSymlinks)
	}
	// Symlink targets and symlinked sidecar link must remain intact
	for _, kept := range []string{outsideTarget, outsideSidecar, linkDem, linkInfo} {
		if _, err := os.Lstat(kept); err != nil {
			t.Errorf("expected %s to remain untouched, err=%v", kept, err)
		}
	}
}

func TestDeleteDemoFiles_RecordsSidecarDeleteErrors(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("open-file sharing lock on os.Remove is Windows-specific")
	}

	root := testutil.TempDir(t)
	csgoDir := filepath.Join(root, "game", "csgo")
	cfgDir := filepath.Join(csgoDir, "cfg")
	replaysDir := filepath.Join(csgoDir, "replays")
	for _, d := range []string{cfgDir, replaysDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
	}

	demPath := filepath.Join(replaysDir, "locked_sidecar.dem")
	infoPath := filepath.Join(replaysDir, "locked_sidecar.dem.info")
	if err := os.WriteFile(demPath, []byte("demo-bytes"), 0o644); err != nil {
		t.Fatalf("write dem: %v", err)
	}
	if err := os.WriteFile(infoPath, []byte("sidecar-bytes"), 0o644); err != nil {
		t.Fatalf("write sidecar: %v", err)
	}

	// Keep the sidecar open so Windows os.Remove fails with a sharing violation.
	f, err := os.Open(infoPath)
	if err != nil {
		t.Fatalf("open sidecar: %v", err)
	}
	defer f.Close()

	res, err := DeleteDemoFiles(cfgDir, []string{"replays/locked_sidecar.dem"})
	if err != nil {
		t.Fatalf("DeleteDemoFiles failed: %v", err)
	}
	if res.DeletedCount != 1 {
		t.Fatalf("expected .dem deleted, got %+v", res)
	}
	if res.SidecarsDeleted != 0 {
		t.Fatalf("expected SidecarsDeleted=0 while sidecar is locked, got %+v", res)
	}
	foundSidecarErr := false
	for _, fail := range res.FailedRelPaths {
		if strings.Contains(fail, "replays/locked_sidecar.dem.info") {
			foundSidecarErr = true
			break
		}
	}
	if !foundSidecarErr {
		t.Fatalf("expected locked sidecar delete error recorded in FailedRelPaths, got %+v", res.FailedRelPaths)
	}
}
