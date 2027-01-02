package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/testutil"
)

func TestAppService_DemoInspectorAndOpenFolder(t *testing.T) {
	root := testutil.TempDir(t)
	configDir := filepath.Join(root, "config")
	csgoDir := filepath.Join(root, "Counter-Strike Global Offensive", "game", "csgo")
	cfgDir := filepath.Join(csgoDir, "cfg")
	replaysDir := filepath.Join(csgoDir, "replays")

	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("mkdir cfg: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "autoexec.cfg"), []byte("echo ok\n"), 0o644); err != nil {
		t.Fatalf("write autoexec: %v", err)
	}

	appSvc := NewAppServiceWithConfigDir(configDir)
	appSvc.SetContext(context.Background())
	if err := appSvc.SetCS2Path(cfgDir); err != nil {
		t.Fatalf("SetCS2Path failed: %v", err)
	}

	var openedPaths []string
	appSvc.SetPathOpener(func(targetPath string) error {
		openedPaths = append(openedPaths, targetPath)
		return nil
	})

	// Before replays/ exists, OpenDemoFolder should fall back to game/csgo
	if err := appSvc.OpenDemoFolder(); err != nil {
		t.Fatalf("OpenDemoFolder fallback failed: %v", err)
	}
	if len(openedPaths) != 1 || openedPaths[0] != csgoDir {
		t.Fatalf("expected fallback open of %q, got %v", csgoDir, openedPaths)
	}

	// Create replays/ and demo files
	if err := os.MkdirAll(replaysDir, 0o755); err != nil {
		t.Fatalf("mkdir replays: %v", err)
	}
	if err := os.WriteFile(filepath.Join(replaysDir, "match01.dem"), []byte("demo-payload-1"), 0o644); err != nil {
		t.Fatalf("write dem: %v", err)
	}
	if err := os.WriteFile(filepath.Join(replaysDir, "match01.dem.info"), []byte("sidecar"), 0o644); err != nil {
		t.Fatalf("write info: %v", err)
	}

	// Now OpenDemoFolder should open replays/
	if err := appSvc.OpenDemoFolder(); err != nil {
		t.Fatalf("OpenDemoFolder(replays) failed: %v", err)
	}
	if len(openedPaths) != 2 || openedPaths[1] != replaysDir {
		t.Fatalf("expected replays dir %q opened, got %v", replaysDir, openedPaths)
	}

	// ScanDemoFiles via AppService
	report, err := appSvc.ScanDemoFiles()
	if err != nil {
		t.Fatalf("ScanDemoFiles failed: %v", err)
	}
	if report.TotalCount != 1 || report.Items[0].RelPath != "replays/match01.dem" || !report.Items[0].HasInfoSidecar {
		t.Fatalf("unexpected demo report: %+v", report)
	}

	// DeleteDemoFiles via AppService
	delRes, err := appSvc.DeleteDemoFiles([]string{"replays/match01.dem", "../cfg/autoexec.cfg"})
	if err != nil {
		t.Fatalf("DeleteDemoFiles failed: %v", err)
	}
	if delRes.DeletedCount != 1 || delRes.SidecarsDeleted != 1 || len(delRes.FailedRelPaths) != 1 {
		t.Fatalf("unexpected delete result: %+v", delRes)
	}
	if _, err := os.Stat(filepath.Join(cfgDir, "autoexec.cfg")); err != nil {
		t.Fatalf("autoexec.cfg must remain untouched: %v", err)
	}
}
