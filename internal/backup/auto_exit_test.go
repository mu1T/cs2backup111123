package backup

import (
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/steam"
)

func setupAutoExitFixture(t *testing.T, accountID, videoContent, launchOpts string) (svc *Service, steamDir, backupDir, videoPath string) {
	t.Helper()
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatalf("SetBackupPath failed: %v", err)
	}

	cfgDir := filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	videoPath = filepath.Join(cfgDir, "cs2_video.txt")
	if err := os.WriteFile(videoPath, []byte(videoContent), 0o644); err != nil {
		t.Fatal(err)
	}

	// Also create a real Game CFG file to verify Auto Exit Snapshot never backs up Game CFG.
	gameCfgDir := filepath.Join(steamDir, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")
	if err := os.MkdirAll(gameCfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gameCfgDir, "autoexec.cfg"), []byte("echo test\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if launchOpts != "" {
		mgr := steam.NewLaunchOptionsManager(steamDir)
		if err := mgr.SetLaunchOptions(accountID, launchOpts); err != nil {
			t.Fatalf("SetLaunchOptions failed: %v", err)
		}
	}

	return svc, steamDir, backupDir, videoPath
}

func TestAutoExitSnapshot_BaselineUnchangedAndNeverTouchesGameCFG(t *testing.T) {
	const accountID = "123456789"
	svc, steamDir, backupDir, _ := setupAutoExitFixture(
		t,
		accountID,
		`"video.cfg" { "setting.defaultres" "1920" }`,
		"-novid -freq 240",
	)

	// 1. Account has no prior backup: creates initial baseline tagged "CS2 退出自动备份".
	res1, err := svc.CreateAutoExitSnapshotIfChanged(accountID, AutoExitSnapshotNote)
	if err != nil {
		t.Fatalf("CreateAutoExitSnapshotIfChanged (baseline) failed: %v", err)
	}
	if !res1.Created || res1.Snapshot == nil {
		t.Fatalf("expected baseline snapshot to be created, got %+v", res1)
	}
	if res1.Snapshot.Note != AutoExitSnapshotNote {
		t.Errorf("snapshot note = %q, want %q", res1.Snapshot.Note, AutoExitSnapshotNote)
	}
	if !res1.Snapshot.LaunchOptionsCaptured || res1.Snapshot.LaunchOptions != "-novid -freq 240" {
		t.Errorf("expected captured launch options '-novid -freq 240', got captured=%v val=%q",
			res1.Snapshot.LaunchOptionsCaptured, res1.Snapshot.LaunchOptions)
	}

	// Mirror and backup_meta.json must be refreshed.
	mirrorVideo := filepath.Join(backupDir, "userdata_backup", accountID, "730", "local", "cfg", "cs2_video.txt")
	if _, err := os.Stat(mirrorVideo); err != nil {
		t.Fatalf("expected account mirror to exist at %s: %v", mirrorVideo, err)
	}
	mirrorLO, mirrorCaptured := LoadMirrorLaunchOptions(backupDir, accountID)
	if !mirrorCaptured || mirrorLO != "-novid -freq 240" {
		t.Errorf("expected mirror launch options '-novid -freq 240', got captured=%v val=%q", mirrorCaptured, mirrorLO)
	}

	// Game CFG must NEVER be backed up by Auto Exit Snapshot.
	if _, err := os.Stat(filepath.Join(backupDir, "cs2_cfg")); !os.IsNotExist(err) {
		t.Errorf("expected Auto Exit Snapshot never to create cs2_cfg mirror")
	}
	if versions, err := svc.ListGameCFGVersions(); err != nil || len(versions) != 0 {
		t.Errorf("expected zero Game CFG versions, got versions=%v err=%v", versions, err)
	}

	// 2. When nothing changed (even if Steam Cloud noise files change), NO new snapshot is created.
	root730 := filepath.Join(steamDir, "userdata", accountID, "730")
	if err := os.WriteFile(filepath.Join(root730, "remotecache.vdf"), []byte("cloud-tick"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root730, "local", "cfg", "keys.vcfg_lastclouded"), []byte("cloud"), 0o644); err != nil {
		t.Fatal(err)
	}

	res2, err := svc.CreateAutoExitSnapshotIfChanged(accountID, AutoExitSnapshotNote)
	if err != nil {
		t.Fatalf("CreateAutoExitSnapshotIfChanged (unchanged) failed: %v", err)
	}
	if res2.Created || res2.Snapshot != nil {
		t.Fatalf("expected no snapshot when unchanged, got %+v", res2)
	}

	snaps, err := svc.GetSnapshots(accountID)
	if err != nil {
		t.Fatalf("GetSnapshots failed: %v", err)
	}
	if len(snaps) != 1 {
		t.Fatalf("expected exactly 1 snapshot after unchanged check, got %d", len(snaps))
	}
}

func TestAutoExitSnapshot_TriggersOnUserdataOrLaunchOptionsOnlyChange(t *testing.T) {
	const accountID = "22334455"
	svc, steamDir, backupDir, videoPath := setupAutoExitFixture(
		t,
		accountID,
		`"video.cfg" { "setting.defaultres" "1920" }`,
		"-novid",
	)
	mgr := steam.NewLaunchOptionsManager(steamDir)

	// Baseline via manual snapshot
	if _, err := svc.CreateSnapshot(accountID, "手动基线"); err != nil {
		t.Fatalf("CreateSnapshot failed: %v", err)
	}

	// 1. Userdata-only change -> creates snapshot
	if err := os.WriteFile(videoPath, []byte(`"video.cfg" { "setting.defaultres" "1280" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	resUD, err := svc.CreateAutoExitSnapshotIfChanged(accountID, AutoExitSnapshotNote)
	if err != nil {
		t.Fatalf("userdata change failed: %v", err)
	}
	if !resUD.Created || resUD.Reason != "userdata_changed" || resUD.Snapshot == nil {
		t.Fatalf("expected userdata_changed snapshot, got %+v", resUD)
	}
	if resUD.Snapshot.Note != AutoExitSnapshotNote {
		t.Errorf("note = %q, want %q", resUD.Snapshot.Note, AutoExitSnapshotNote)
	}

	// 2. Launch Options-only change (Userdata untouched) -> creates snapshot & refreshes mirror metadata
	if err := mgr.SetLaunchOptions(accountID, "-novid +exec autoexec.cfg"); err != nil {
		t.Fatalf("SetLaunchOptions failed: %v", err)
	}
	resLO, err := svc.CreateAutoExitSnapshotIfChanged(accountID, AutoExitSnapshotNote)
	if err != nil {
		t.Fatalf("launch options change failed: %v", err)
	}
	if !resLO.Created || resLO.Reason != "launch_options_changed" || resLO.Snapshot == nil {
		t.Fatalf("expected launch_options_changed snapshot, got %+v", resLO)
	}
	if resLO.Snapshot.LaunchOptions != "-novid +exec autoexec.cfg" || !resLO.Snapshot.LaunchOptionsCaptured {
		t.Errorf("unexpected launch options in snapshot: captured=%v val=%q",
			resLO.Snapshot.LaunchOptionsCaptured, resLO.Snapshot.LaunchOptions)
	}
	mirrorLO, mirrorCap := LoadMirrorLaunchOptions(backupDir, accountID)
	if !mirrorCap || mirrorLO != "-novid +exec autoexec.cfg" {
		t.Errorf("mirror metadata not updated: captured=%v val=%q", mirrorCap, mirrorLO)
	}

	// 3. Clearing Launch Options to empty string is also detected as a real change
	if err := mgr.SetLaunchOptions(accountID, ""); err != nil {
		t.Fatalf("clear LaunchOptions failed: %v", err)
	}
	resClear, err := svc.CreateAutoExitSnapshotIfChanged(accountID, AutoExitSnapshotNote)
	if err != nil {
		t.Fatalf("clear launch options check failed: %v", err)
	}
	if !resClear.Created || resClear.Reason != "launch_options_changed" {
		t.Fatalf("expected snapshot when launch options cleared to empty, got %+v", resClear)
	}
	if !resClear.Snapshot.LaunchOptionsCaptured || resClear.Snapshot.LaunchOptions != "" {
		t.Errorf("expected captured empty launch options, got captured=%v val=%q",
			resClear.Snapshot.LaunchOptionsCaptured, resClear.Snapshot.LaunchOptions)
	}

	// 4. Subsequent check with empty launch options unchanged -> no-op
	resNoop, err := svc.CreateAutoExitSnapshotIfChanged(accountID, AutoExitSnapshotNote)
	if err != nil {
		t.Fatalf("no-op check failed: %v", err)
	}
	if resNoop.Created {
		t.Fatalf("expected no-op when empty launch options unchanged, got %+v", resNoop)
	}
}

func TestAutoExitSnapshot_SharesRetentionLimitAndRespectsPinnedSnapshots(t *testing.T) {
	const accountID = "99887766"
	svc, _, _, videoPath := setupAutoExitFixture(
		t,
		accountID,
		`"video.cfg" { "setting.defaultres" "1920" }`,
		"-freq 240",
	)
	if err := svc.SetRetentionLimit(2); err != nil {
		t.Fatalf("SetRetentionLimit failed: %v", err)
	}

	// Create snap1 and pin it (must survive pruning forever).
	snap1, err := svc.CreateSnapshot(accountID, "黄金配置")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ToggleSnapshotPin(accountID, snap1.ID); err != nil {
		t.Fatal(err)
	}

	// Create snap2 (unpinned).
	if err := os.WriteFile(videoPath, []byte(`"video.cfg" { "setting.defaultres" "1600" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	snap2, err := svc.CreateSnapshot(accountID, "手动2")
	if err != nil {
		t.Fatal(err)
	}

	// Create auto-exit snap3 (unpinned) -> total unpinned = 2 (at limit).
	if err := os.WriteFile(videoPath, []byte(`"video.cfg" { "setting.defaultres" "1440" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	res3, err := svc.CreateAutoExitSnapshotIfChanged(accountID, AutoExitSnapshotNote)
	if err != nil || !res3.Created {
		t.Fatalf("auto snap3 failed: res=%+v err=%v", res3, err)
	}

	// Create auto-exit snap4 (unpinned) -> total unpinned = 3 > 2 -> oldest unpinned (snap2) pruned, pinned snap1 kept!
	if err := os.WriteFile(videoPath, []byte(`"video.cfg" { "setting.defaultres" "1280" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	res4, err := svc.CreateAutoExitSnapshotIfChanged(accountID, AutoExitSnapshotNote)
	if err != nil || !res4.Created {
		t.Fatalf("auto snap4 failed: res=%+v err=%v", res4, err)
	}
	if len(res4.DroppedVersions) != 1 || res4.DroppedVersions[0] != snap2.ID {
		t.Fatalf("expected oldest unpinned snapshot %q to be pruned, got %v", snap2.ID, res4.DroppedVersions)
	}

	snaps, err := svc.GetSnapshots(accountID)
	if err != nil {
		t.Fatal(err)
	}
	// Expected retained: snap4, snap3, and pinned snap1 (3 total: 2 unpinned + 1 pinned exempt).
	if len(snaps) != 3 {
		t.Fatalf("expected 3 snapshots (2 unpinned + 1 pinned), got %d: %+v", len(snaps), snaps)
	}
	foundPinned := false
	for _, s := range snaps {
		if s.ID == snap1.ID && s.Pinned {
			foundPinned = true
		}
		if s.ID == snap2.ID {
			t.Errorf("expected pruned snapshot %s to be absent", snap2.ID)
		}
	}
	if !foundPinned {
		t.Errorf("expected pinned snapshot %s to survive auto-exit pruning", snap1.ID)
	}
}

func TestAutoExitSnapshot_NoFalsePositiveImmediatelyAfterRestore(t *testing.T) {
	const accountID = "55443322"
	svc, steamDir, _, videoPath := setupAutoExitFixture(
		t,
		accountID,
		`"video.cfg" { "setting.defaultres" "1920" }`,
		"-freq 240",
	)
	mgr := steam.NewLaunchOptionsManager(steamDir)

	snap1, err := svc.CreateSnapshot(accountID, "v1")
	if err != nil {
		t.Fatal(err)
	}

	// Change both file & launch options, then restore back to snap1 (which prepends "还原前自动留底" as Snapshots[0]).
	if err := os.WriteFile(videoPath, []byte(`"video.cfg" { "setting.defaultres" "1024" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := mgr.SetLaunchOptions(accountID, "-freq 144"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RestoreVersionSelective(accountID, snap1.ID, nil); err != nil {
		t.Fatalf("RestoreVersionSelective failed: %v", err)
	}

	// Immediately exiting CS2 without changes after restore must NOT create a false-positive snapshot.
	res, err := svc.CreateAutoExitSnapshotIfChanged(accountID, AutoExitSnapshotNote)
	if err != nil {
		t.Fatalf("CreateAutoExitSnapshotIfChanged after restore failed: %v", err)
	}
	if res.Created {
		t.Fatalf("expected no snapshot immediately after restore, got %+v", res)
	}
}

func TestAutoExitSnapshot_LegacyUncapturedSnapshotCompatibility(t *testing.T) {
	const accountID = "44556677"
	svc, steamDir, backupDir, _ := setupAutoExitFixture(
		t,
		accountID,
		`"video.cfg" { "setting.defaultres" "1920" }`,
		"",
	)

	// Create baseline and strip launch_options_captured to simulate a legacy v2.3 snapshot & mirror.
	if _, err := svc.CreateSnapshot(accountID, "legacy"); err != nil {
		t.Fatal(err)
	}
	m, err := loadManifest(backupDir, accountID)
	if err != nil {
		t.Fatal(err)
	}
	m.Snapshots[0].LaunchOptions = ""
	m.Snapshots[0].LaunchOptionsCaptured = false
	if err := saveManifest(backupDir, accountID, m); err != nil {
		t.Fatal(err)
	}
	metaP, err := mirrorMetaPath(backupDir, accountID)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(metaP)

	// When live Launch Options are empty on a legacy snapshot, do NOT create a redundant snapshot.
	resEmpty, err := svc.CreateAutoExitSnapshotIfChanged(accountID, AutoExitSnapshotNote)
	if err != nil {
		t.Fatal(err)
	}
	if resEmpty.Created {
		t.Fatalf("expected no snapshot for legacy backup when live launch options are empty, got %+v", resEmpty)
	}

	// When live Launch Options are non-empty on a legacy snapshot, capture them into a new snapshot.
	mgr := steam.NewLaunchOptionsManager(steamDir)
	if err := mgr.SetLaunchOptions(accountID, "+exec autoexec.cfg"); err != nil {
		t.Fatal(err)
	}
	resNonEmpty, err := svc.CreateAutoExitSnapshotIfChanged(accountID, AutoExitSnapshotNote)
	if err != nil {
		t.Fatal(err)
	}
	if !resNonEmpty.Created || resNonEmpty.Reason != "launch_options_changed" {
		t.Fatalf("expected snapshot capturing non-empty launch options on legacy backup, got %+v", resNonEmpty)
	}
	if !resNonEmpty.Snapshot.LaunchOptionsCaptured || resNonEmpty.Snapshot.LaunchOptions != "+exec autoexec.cfg" {
		t.Fatalf("unexpected captured launch options: %+v", resNonEmpty.Snapshot)
	}
}

func TestAutoExitSnapshot_RejectsPathTraversalAccountID(t *testing.T) {
	svc, steamDir, _, _ := setupAutoExitFixture(t, "123456789", "v", "-novid")

	badIDs := []string{
		"..",
		"../evil",
		`..\evil`,
		"123/456",
		`123\456`,
		filepath.Join(steamDir, "userdata", "123456789"),
	}
	for _, bad := range badIDs {
		if _, err := svc.CreateAutoExitSnapshotIfChanged(bad, AutoExitSnapshotNote); err == nil {
			t.Errorf("CreateAutoExitSnapshotIfChanged(%q) should have failed", bad)
		}
	}
}
