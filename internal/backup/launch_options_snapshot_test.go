package backup

import (
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/steam"
	"cs2backup/internal/testutil"
)

func writeTestLocalConfigVDF(t *testing.T, steamPath, accountID, launchOpts string) string {
	t.Helper()
	cfgDir := filepath.Join(steamPath, "userdata", accountID, "config")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	vdf := `"UserLocalConfigStore"
{
	"Software"
	{
		"Valve"
		{
			"Steam"
			{
				"Apps"
				{
					"570"
					{
						"LaunchOptions"		"-dota-keep"
					}
					"730"
					{
						"LaunchOptions"		"` + launchOpts + `"
					}
				}
			}
		}
	}
}
`
	p := filepath.Join(cfgDir, "localconfig.vdf")
	if err := os.WriteFile(p, []byte(vdf), 0o644); err != nil {
		t.Fatalf("write localconfig.vdf: %v", err)
	}
	return p
}

func TestSnapshotAndMirror_CapturesLaunchOptionsWithoutCopyingVDF(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	const acc = "100100"
	setupTestSteamUserdata(t, steamDir, acc)
	writeTestLocalConfigVDF(t, steamDir, acc, "-freq 240 +exec autoexec.cfg")

	snap, err := svc.CreateSnapshot(acc, "带启动项快照")
	if err != nil {
		t.Fatalf("CreateSnapshot failed: %v", err)
	}
	if !snap.LaunchOptionsCaptured {
		t.Fatalf("expected LaunchOptionsCaptured=true")
	}
	if snap.LaunchOptions != "-freq 240 +exec autoexec.cfg" {
		t.Fatalf("LaunchOptions = %q, want %q", snap.LaunchOptions, "-freq 240 +exec autoexec.cfg")
	}

	// Ensure snapshot_manifest.json persisted both fields
	snaps, err := svc.GetSnapshots(acc)
	if err != nil || len(snaps) != 1 {
		t.Fatalf("GetSnapshots = (%+v, %v)", snaps, err)
	}
	if !snaps[0].LaunchOptionsCaptured || snaps[0].LaunchOptions != "-freq 240 +exec autoexec.cfg" {
		t.Fatalf("persisted snapshot launch options mismatch: %+v", snaps[0])
	}

	// ADR-0017: raw localconfig.vdf must NEVER be copied into snapshot or mirror directories
	snapDir := filepath.Join(backupDir, "snapshots", acc, snap.ID)
	mirrorDir := filepath.Join(backupDir, "userdata_backup", acc)
	for _, root := range []string{snapDir, mirrorDir} {
		_ = filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr == nil && info != nil && !info.IsDir() && filepath.Base(path) == "localconfig.vdf" {
				t.Errorf("ADR-0017 violation: localconfig.vdf found inside backup at %s", path)
			}
			return nil
		})
	}

	// Mirror metadata must expose captured launch options via GetBackedUpLaunchOptions
	metas, err := svc.GetBackedUpLaunchOptions()
	if err != nil {
		t.Fatalf("GetBackedUpLaunchOptions failed: %v", err)
	}
	var found *BackupLaunchOptionsMeta
	for i := range metas {
		if metas[i].AccountID == acc {
			found = &metas[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("expected mirror metadata for %s, got %+v", acc, metas)
	}
	if !found.LaunchOptionsCaptured || found.LaunchOptions != "-freq 240 +exec autoexec.cfg" {
		t.Fatalf("mirror launch options mismatch: %+v", found)
	}
}

func TestSnapshotAndMirror_CapturesEmptyLaunchOptionsDistinctFromLegacy(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	const acc = "100200"
	setupTestSteamUserdata(t, steamDir, acc)
	writeTestLocalConfigVDF(t, steamDir, acc, "")

	snap, err := svc.CreateSnapshot(acc, "空启动项快照")
	if err != nil {
		t.Fatalf("CreateSnapshot failed: %v", err)
	}
	if !snap.LaunchOptionsCaptured {
		t.Fatalf("expected LaunchOptionsCaptured=true even when launch options are empty")
	}
	if snap.LaunchOptions != "" {
		t.Fatalf("expected empty LaunchOptions, got %q", snap.LaunchOptions)
	}

	// Legacy manifest without launch_options_captured must deserialize as false
	const legacyAcc = "100300"
	manifestDir := filepath.Join(backupDir, "snapshots", legacyAcc)
	if err := os.MkdirAll(manifestDir, 0o755); err != nil {
		t.Fatal(err)
	}
	legacyJSON := `{
  "account_id": "100300",
  "snapshots": [
    {
      "id": "20260101_000000",
      "account_id": "100300",
      "created_at": "2026-01-01T00:00:00Z",
      "note": "v2.3 legacy",
      "total_files": 1,
      "total_bytes": 10,
      "file_hashes": {"local/cfg/cs2_video.txt": "deadbeef"}
    }
  ]
}`
	if err := os.WriteFile(filepath.Join(manifestDir, "snapshot_manifest.json"), []byte(legacyJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	// Also create a legacy mirror without backup_meta.json
	legacyMirror730 := filepath.Join(backupDir, "userdata_backup", legacyAcc, "730", "local", "cfg")
	if err := os.MkdirAll(legacyMirror730, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyMirror730, "cs2_video.txt"), []byte("v"), 0o644); err != nil {
		t.Fatal(err)
	}

	legacySnaps, err := svc.GetSnapshots(legacyAcc)
	if err != nil || len(legacySnaps) != 1 {
		t.Fatalf("GetSnapshots(legacy) = (%+v, %v)", legacySnaps, err)
	}
	if legacySnaps[0].LaunchOptionsCaptured {
		t.Fatalf("expected legacy snapshot LaunchOptionsCaptured=false")
	}

	opts, captured := LoadMirrorLaunchOptions(backupDir, legacyAcc)
	if captured || opts != "" {
		t.Fatalf("expected legacy mirror LaunchOptionsCaptured=false, got (%q, %v)", opts, captured)
	}

	// Ensure unused import check isn't triggered if TempDir not called directly
	_ = testutil.TempDir
}

func TestRestoreLaunchOptions_SnapshotSelectiveAndRollback(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	const acc = "200100"
	setupTestSteamUserdata(t, steamDir, acc)
	vdfPath := writeTestLocalConfigVDF(t, steamDir, acc, "-freq 240 +exec autoexec.cfg")

	snap, err := svc.CreateSnapshot(acc, "带启动项")
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}

	// Mutate both 730 files and LaunchOptions
	keysFile := filepath.Join(steamDir, "userdata", acc, "730", "local", "cfg", "cs2_user_keys.vcfg")
	if err := os.WriteFile(keysFile, []byte(`"bindings" { "space" "+jump" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	mgr := steam.NewLaunchOptionsManager(steamDir)
	if err := mgr.SetLaunchOptions(acc, "-novid -high"); err != nil {
		t.Fatal(err)
	}

	// 1. Selective restore WITHOUT launch_options (5 file categories) -> leaves LaunchOptions untouched
	resSkipLO, err := svc.RestoreVersionSelective(acc, snap.ID, []string{
		RestoreCategoryKeys,
		RestoreCategoryConvars,
		RestoreCategoryVideo,
		RestoreCategoryMachine,
		RestoreCategoryOther,
	})
	if err != nil {
		t.Fatalf("RestoreVersionSelective(5 file cats): %v", err)
	}
	if !resSkipLO.Selective {
		t.Errorf("expected Selective=true when source captured launch_options but caller excluded it")
	}
	if resSkipLO.LaunchOptionsRestored {
		t.Errorf("expected LaunchOptionsRestored=false when launch_options excluded")
	}
	if got, _ := mgr.GetLaunchOptions(acc); got != "-novid -high" {
		t.Fatalf("expected LaunchOptions unchanged (-novid -high), got %q", got)
	}
	rbInfoNoLO, err := svc.GetUserRollbackInfo(acc)
	if err != nil {
		t.Fatalf("GetUserRollbackInfo: %v", err)
	}
	if !rbInfoNoLO.HasRollback || !rbInfoNoLO.HasFilesRollback || rbInfoNoLO.HasLaunchOptions {
		t.Fatalf("unexpected rollback info without launch options: %+v", rbInfoNoLO)
	}

	// Mutate keys again and restore WITH all 6 categories (including launch_options)
	if err := os.WriteFile(keysFile, []byte(`"bindings" { "k" "+jump" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	resFull, err := svc.RestoreVersionSelective(acc, snap.ID, []string{
		RestoreCategoryKeys,
		RestoreCategoryConvars,
		RestoreCategoryVideo,
		RestoreCategoryMachine,
		RestoreCategoryOther,
		RestoreCategoryLaunchOptions,
	})
	if err != nil {
		t.Fatalf("RestoreVersionSelective(all 6): %v", err)
	}
	if resFull.Selective {
		t.Errorf("expected Selective=false when all 6 categories selected")
	}
	if !resFull.LaunchOptionsRestored {
		t.Errorf("expected LaunchOptionsRestored=true")
	}
	if got, _ := mgr.GetLaunchOptions(acc); got != "-freq 240 +exec autoexec.cfg" {
		t.Fatalf("LaunchOptions = %q, want %q", got, "-freq 240 +exec autoexec.cfg")
	}
	// Verify AppID 570 was preserved in localconfig.vdf
	rawVDF, err := os.ReadFile(vdfPath)
	if err != nil || string(rawVDF) == "" {
		t.Fatalf("read localconfig.vdf: %v", err)
	}
	if !containsString(string(rawVDF), "-dota-keep") {
		t.Fatalf("expected AppID 570 launch options to remain intact")
	}

	// Verify rollback info recorded pre-restore launch options (-novid -high)
	rbInfo, err := svc.GetUserRollbackInfo(acc)
	if err != nil {
		t.Fatalf("GetUserRollbackInfo: %v", err)
	}
	if !rbInfo.HasRollback || !rbInfo.HasFilesRollback || !rbInfo.HasLaunchOptions || rbInfo.PreviousLaunchOptions != "-novid -high" {
		t.Fatalf("unexpected rollback info: %+v", rbInfo)
	}

	// Test RollbackUserRestoreSkipLaunchOptions -> restores files, leaves launch options as restored value
	if err := svc.RollbackUserRestoreSkipLaunchOptions(acc); err != nil {
		t.Fatalf("RollbackUserRestoreSkipLaunchOptions: %v", err)
	}
	if gotKeys, _ := os.ReadFile(keysFile); string(gotKeys) != `"bindings" { "k" "+jump" }` {
		t.Fatalf("expected keys rolled back, got %q", string(gotKeys))
	}
	if gotLO, _ := mgr.GetLaunchOptions(acc); gotLO != "-freq 240 +exec autoexec.cfg" {
		t.Fatalf("expected launch options untouched by skip-rollback, got %q", gotLO)
	}

	// Full RollbackUserRestore -> restores pre-restore launch options too!
	if err := svc.RollbackUserRestore(acc); err != nil {
		t.Fatalf("RollbackUserRestore: %v", err)
	}
	if gotLO, _ := mgr.GetLaunchOptions(acc); gotLO != "-novid -high" {
		t.Fatalf("expected rollback to restore LaunchOptions %q, got %q", "-novid -high", gotLO)
	}
}

func TestRestoreLaunchOptions_EmptyCapturedClearsAndOnlyLaunchOptionsLeavesFilesUntouched(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	const acc = "200200"
	setupTestSteamUserdata(t, steamDir, acc)
	writeTestLocalConfigVDF(t, steamDir, acc, "")

	emptySnap, err := svc.CreateSnapshot(acc, "空启动项")
	if err != nil {
		t.Fatal(err)
	}

	// Now set live LaunchOptions & mutate keys
	mgr := steam.NewLaunchOptionsManager(steamDir)
	if err := mgr.SetLaunchOptions(acc, "-freq 360 -noreflex"); err != nil {
		t.Fatal(err)
	}
	keysFile := filepath.Join(steamDir, "userdata", acc, "730", "local", "cfg", "cs2_user_keys.vcfg")
	if err := os.WriteFile(keysFile, []byte("LIVE_KEYS_UNCHANGED"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Restore ONLY launch_options category
	res, err := svc.RestoreVersionSelective(acc, emptySnap.ID, []string{RestoreCategoryLaunchOptions})
	if err != nil {
		t.Fatalf("RestoreVersionSelective(launch_options only): %v", err)
	}
	if !res.LaunchOptionsRestored {
		t.Errorf("expected LaunchOptionsRestored=true when clearing to captured empty string")
	}
	if gotLO, _ := mgr.GetLaunchOptions(acc); gotLO != "" {
		t.Fatalf("expected LaunchOptions cleared to empty string, got %q", gotLO)
	}
	// 730 files must NOT have been overwritten
	if gotKeys, _ := os.ReadFile(keysFile); string(gotKeys) != "LIVE_KEYS_UNCHANGED" {
		t.Fatalf("730 files should remain untouched when restoring only launch_options, got %q", string(gotKeys))
	}

	// Rollback must restore previous launch options without clobbering 730
	rbInfo, err := svc.GetUserRollbackInfo(acc)
	if err != nil {
		t.Fatal(err)
	}
	if !rbInfo.HasRollback || rbInfo.HasFilesRollback || !rbInfo.HasLaunchOptions || rbInfo.PreviousLaunchOptions != "-freq 360 -noreflex" {
		t.Fatalf("unexpected rollback info for launch_options-only restore: %+v", rbInfo)
	}
	if err := svc.RollbackUserRestore(acc); err != nil {
		t.Fatalf("RollbackUserRestore: %v", err)
	}
	if gotLO, _ := mgr.GetLaunchOptions(acc); gotLO != "-freq 360 -noreflex" {
		t.Fatalf("rollback LaunchOptions = %q, want %q", gotLO, "-freq 360 -noreflex")
	}
	if gotKeys, _ := os.ReadFile(keysFile); string(gotKeys) != "LIVE_KEYS_UNCHANGED" {
		t.Fatalf("keys should still be LIVE_KEYS_UNCHANGED after launch-options-only rollback, got %q", string(gotKeys))
	}
}

func TestRestoreLaunchOptions_LegacyUncapturedLeavesTargetUntouched(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	const acc = "200300"
	setupTestSteamUserdata(t, steamDir, acc)
	writeTestLocalConfigVDF(t, steamDir, acc, "-keep-my-options")

	// Create a legacy snapshot (without launch_options_captured)
	snapID := "20260101_000000"
	snapCfgDir := filepath.Join(backupDir, "snapshots", acc, snapID, "local", "cfg")
	if err := os.MkdirAll(snapCfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(snapCfgDir, "cs2_video.txt"), []byte("LEGACY_VIDEO"), 0o644); err != nil {
		t.Fatal(err)
	}
	legacyManifest := `{
  "account_id": "200300",
  "snapshots": [
    {
      "id": "20260101_000000",
      "account_id": "200300",
      "created_at": "2026-01-01T00:00:00Z",
      "note": "legacy",
      "total_files": 1,
      "total_bytes": 12,
      "file_hashes": {"local/cfg/cs2_video.txt": "abc"}
    }
  ]
}`
	if err := os.WriteFile(filepath.Join(backupDir, "snapshots", acc, "snapshot_manifest.json"), []byte(legacyManifest), 0o644); err != nil {
		t.Fatal(err)
	}

	// Full restore of legacy snapshot -> must NOT touch LaunchOptions
	res, err := svc.RestoreVersionSelective(acc, snapID, nil)
	if err != nil {
		t.Fatalf("RestoreVersionSelective(legacy): %v", err)
	}
	if res.LaunchOptionsRestored {
		t.Errorf("legacy snapshot must not report LaunchOptionsRestored=true")
	}
	mgr := steam.NewLaunchOptionsManager(steamDir)
	if got, _ := mgr.GetLaunchOptions(acc); got != "-keep-my-options" {
		t.Fatalf("legacy snapshot modified LaunchOptions: got %q, want %q", got, "-keep-my-options")
	}

	// Explicitly requesting launch_options on legacy snapshot -> safely ignored
	res2, err := svc.RestoreVersionSelective(acc, snapID, []string{RestoreCategoryVideo, RestoreCategoryLaunchOptions})
	if err != nil {
		t.Fatalf("RestoreVersionSelective(legacy + explicit launch_options): %v", err)
	}
	if res2.LaunchOptionsRestored {
		t.Errorf("explicit launch_options on legacy snapshot must be ignored safely")
	}
	if got, _ := mgr.GetLaunchOptions(acc); got != "-keep-my-options" {
		t.Fatalf("legacy snapshot cleared LaunchOptions: got %q, want %q", got, "-keep-my-options")
	}

	// Legacy remote/mirror without backup_meta.json or launch_options_captured -> must NOT touch LaunchOptions
	const legacySrc = "remote_20260101_000000"
	legacyRemote730 := filepath.Join(backupDir, "userdata_backup", legacySrc, "730", "local", "cfg")
	if err := os.MkdirAll(legacyRemote730, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyRemote730, "cs2_video.txt"), []byte("REMOTE_OLD"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RestoreUserSelectiveWithReport(acc, legacySrc, nil); err != nil {
		t.Fatalf("RestoreUserSelectiveWithReport(legacy remote): %v", err)
	}
	if got, _ := mgr.GetLaunchOptions(acc); got != "-keep-my-options" {
		t.Fatalf("legacy mirror restore touched LaunchOptions: got %q", got)
	}
}

func TestRestoreLaunchOptions_MirrorAndRemoteBackup(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	const targetAcc = "300100"
	const remoteID = "remote_20261230_120000"
	setupTestSteamUserdata(t, steamDir, targetAcc)
	writeTestLocalConfigVDF(t, steamDir, targetAcc, "-old-opt")

	// Prepare imported remote backup with captured LaunchOptions in remote_info.json
	remoteDir := filepath.Join(backupDir, "userdata_backup", remoteID)
	if err := os.MkdirAll(filepath.Join(remoteDir, "730", "local", "cfg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(remoteDir, "730", "local", "cfg", "cs2_video.txt"), []byte("REMOTE_VID"), 0o644); err != nil {
		t.Fatal(err)
	}
	remoteInfo := `{
  "account_id": "remote_20261230_120000",
  "username": "Peer",
  "source_name": "PeerPC",
  "download_time": "2026-12-30 12:00:00",
  "type": "portable",
  "launch_options": "-freq 240 +exec autoexec.cfg",
  "launch_options_captured": true
}`
	if err := os.WriteFile(filepath.Join(remoteDir, "remote_info.json"), []byte(remoteInfo), 0o644); err != nil {
		t.Fatal(err)
	}

	// Restore from remote backup (full restore) -> writes LaunchOptions automatically!
	res, err := svc.RestoreUserSelectiveWithReport(targetAcc, remoteID, nil)
	if err != nil {
		t.Fatalf("RestoreUserSelectiveWithReport(remote): %v", err)
	}
	if !res.LaunchOptionsRestored {
		t.Fatalf("expected LaunchOptionsRestored=true from imported remote backup")
	}
	mgr := steam.NewLaunchOptionsManager(steamDir)
	if got, _ := mgr.GetLaunchOptions(targetAcc); got != "-freq 240 +exec autoexec.cfg" {
		t.Fatalf("LaunchOptions = %q, want %q", got, "-freq 240 +exec autoexec.cfg")
	}

	// Rollback restores -old-opt!
	if err := svc.RollbackUserRestore(targetAcc); err != nil {
		t.Fatalf("RollbackUserRestore: %v", err)
	}
	if got, _ := mgr.GetLaunchOptions(targetAcc); got != "-old-opt" {
		t.Fatalf("after rollback LaunchOptions = %q, want %q", got, "-old-opt")
	}
}

func TestLaunchOptionsOnlyRestoreAndRollback_NoOrphanMetaOrPhantomBackedUpAccount(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	const srcAcc = "400100"
	const unbackedTarget = "400200"

	// Back up source account (creates userdata_backup/400100/730 + backup_meta.json)
	setupTestSteamUserdata(t, steamDir, srcAcc)
	writeTestLocalConfigVDF(t, steamDir, srcAcc, "-freq 240 +exec pro.cfg")
	if err := svc.BackupUser(srcAcc); err != nil {
		t.Fatalf("BackupUser(src) failed: %v", err)
	}

	// Target account has live Steam files & LaunchOptions, but NO backup mirror yet.
	setupTestSteamUserdata(t, steamDir, unbackedTarget)
	writeTestLocalConfigVDF(t, steamDir, unbackedTarget, "-old-opt")

	// Launch-options-only restore from srcAcc onto unbackedTarget
	res, err := svc.RestoreUserSelectiveWithReport(unbackedTarget, srcAcc, []string{RestoreCategoryLaunchOptions})
	if err != nil {
		t.Fatalf("RestoreUserSelectiveWithReport(launch_options only) failed: %v", err)
	}
	if !res.LaunchOptionsRestored {
		t.Fatalf("expected LaunchOptionsRestored=true")
	}
	mgr := steam.NewLaunchOptionsManager(steamDir)
	if got, _ := mgr.GetLaunchOptions(unbackedTarget); got != "-freq 240 +exec pro.cfg" {
		t.Fatalf("target LaunchOptions = %q, want %q", got, "-freq 240 +exec pro.cfg")
	}

	// Must NOT have created orphan backup_meta.json under userdata_backup/400200
	orphanMeta := filepath.Join(backupDir, "userdata_backup", unbackedTarget, "backup_meta.json")
	if _, statErr := os.Stat(orphanMeta); !os.IsNotExist(statErr) {
		t.Fatalf("expected no orphan backup_meta.json at %s, statErr=%v", orphanMeta, statErr)
	}

	// GetBackedUpAccounts must NOT list unbackedTarget
	accounts, err := svc.GetBackedUpAccounts()
	if err != nil {
		t.Fatalf("GetBackedUpAccounts failed: %v", err)
	}
	if len(accounts) != 1 || accounts[0] != srcAcc {
		t.Fatalf("GetBackedUpAccounts = %v, want [%s]", accounts, srcAcc)
	}

	// Rollback launch-options-only restore must also NOT create orphan backup_meta.json
	if err := svc.RollbackUserRestore(unbackedTarget); err != nil {
		t.Fatalf("RollbackUserRestore failed: %v", err)
	}
	if got, _ := mgr.GetLaunchOptions(unbackedTarget); got != "-old-opt" {
		t.Fatalf("after rollback LaunchOptions = %q, want %q", got, "-old-opt")
	}
	if _, statErr := os.Stat(orphanMeta); !os.IsNotExist(statErr) {
		t.Fatalf("rollback created orphan backup_meta.json at %s", orphanMeta)
	}

	// Even if a pre-existing orphan metadata directory lacks 730/, GetBackedUpAccounts must ignore it.
	const preExistingOrphan = "400999"
	orphanDir := filepath.Join(backupDir, "userdata_backup", preExistingOrphan)
	if err := os.MkdirAll(orphanDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orphanDir, "backup_meta.json"), []byte(`{"account_id":"400999","launch_options":"-novid","launch_options_captured":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	accountsAfter, err := svc.GetBackedUpAccounts()
	if err != nil {
		t.Fatalf("GetBackedUpAccounts failed: %v", err)
	}
	if len(accountsAfter) != 1 || accountsAfter[0] != srcAcc {
		t.Fatalf("orphan numeric dir leaked into GetBackedUpAccounts: got %v, want [%s]", accountsAfter, srcAcc)
	}
}

func TestLaunchMeta_RejectsPathTraversalAccountID(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	badIDs := []string{
		"..",
		"../evil",
		`..\evil`,
		"123/456",
		`123\456`,
		filepath.Join(backupDir, "userdata_backup", "123"),
	}
	for _, bad := range badIDs {
		if err := writeMirrorMetadata(backupDir, bad, "s1", "-novid", true); err == nil {
			t.Errorf("writeMirrorMetadata(%q) should have failed", bad)
		}
		if err := saveUserRollbackMetadata(backupDir, bad, UserRollbackMetadata{LaunchOptionsModified: true}); err == nil {
			t.Errorf("saveUserRollbackMetadata(%q) should have failed", bad)
		}
		if _, err := svc.GetUserRollbackInfo(bad); err == nil {
			t.Errorf("GetUserRollbackInfo(%q) should have failed", bad)
		}
		if opts, captured := LoadMirrorLaunchOptions(backupDir, bad); captured || opts != "" {
			t.Errorf("LoadMirrorLaunchOptions(%q) = (%q, %v), want empty/false", bad, opts, captured)
		}
		if opts, captured := LoadSnapshotLaunchOptions(backupDir, bad, "snap1"); captured || opts != "" {
			t.Errorf("LoadSnapshotLaunchOptions(%q) = (%q, %v), want empty/false", bad, opts, captured)
		}
	}

	// Ensure no escaped evil file was written in backupDir or parent.
	if _, err := os.Stat(filepath.Join(backupDir, "evil", "backup_meta.json")); !os.IsNotExist(err) {
		t.Fatalf("traversal wrote outside userdata_backup")
	}
}

func containsString(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexString(s, sub) >= 0)
}

func indexString(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
