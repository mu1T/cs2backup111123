package backup

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/steam"
)

const sampleActiveRemoteCacheVDF = `"730"
{
	"ChangeNumber"		"19"
	"cfg/cs2_user_convars_0_slot0.vcfg"
	{
		"root"		"12"
		"size"		"800"
		"remotetime"		"1735000000"
		"persiststate"		"0"
	}
	"cfg/cs2_user_keys_0_slot0.vcfg"
	{
		"root"		"12"
		"size"		"400"
		"remotetime"		"1735000000"
		"persiststate"		"0"
	}
}
`

const sampleDisabledCloudLocalConfigVDF = `"UserLocalConfigStore"
{
	"Software"
	{
		"Valve"
		{
			"Steam"
			{
				"Apps"
				{
					"730"
					{
						"LaunchOptions"		"-freq 240"
						"CloudEnabled"		"0"
					}
				}
			}
		}
	}
}
`

func TestRestoreUserSelectiveWithReport_IncludesSteamCloudStatus(t *testing.T) {
	t.Run("cross-account full restore preserves target cloud status detection even when source lacks remotecache", func(t *testing.T) {
		steamDir, backupDir, configDir := setupTestEnvironment(t)
		svc, err := NewService(configDir, nil)
		if err != nil {
			t.Fatal(err)
		}
		svc.SetSteamPath(steamDir)
		if err := svc.SetBackupPath(backupDir); err != nil {
			t.Fatal(err)
		}

		const srcAcc = "101010"
		const dstAcc = "202020"

		// Source has NO remotecache.vdf
		writeTestFiles(t, filepath.Join(steamDir, "userdata", srcAcc, "730"), map[string]string{
			"local/cfg/cs2_user_keys_0_slot0.vcfg": "SRC_KEYS",
		})
		if err := svc.BackupUser(srcAcc); err != nil {
			t.Fatalf("BackupUser failed: %v", err)
		}

		// Target HAS active remotecache.vdf
		writeTestFiles(t, filepath.Join(steamDir, "userdata", dstAcc, "730"), map[string]string{
			"local/cfg/cs2_user_keys_0_slot0.vcfg": "DST_KEYS",
			"remotecache.vdf":                      sampleActiveRemoteCacheVDF,
		})

		res, err := svc.RestoreUserSelectiveWithReport(dstAcc, srcAcc, nil)
		if err != nil {
			t.Fatalf("RestoreUserSelectiveWithReport failed: %v", err)
		}
		if res == nil || res.SteamCloudStatus == nil {
			t.Fatalf("expected non-nil RestoreResult.SteamCloudStatus, got %+v", res)
		}
		if res.SteamCloudStatus.State != steam.SteamCloudStateActive || !res.SteamCloudStatus.CloudTracked || res.SteamCloudStatus.TrackedFileCount != 2 {
			t.Fatalf("unexpected SteamCloudStatus: %+v", res.SteamCloudStatus)
		}
	})

	t.Run("selective restore leaves remotecache.vdf and localconfig.vdf untouched and reports disabled cloud", func(t *testing.T) {
		steamDir, backupDir, configDir := setupTestEnvironment(t)
		svc, err := NewService(configDir, nil)
		if err != nil {
			t.Fatal(err)
		}
		svc.SetSteamPath(steamDir)
		if err := svc.SetBackupPath(backupDir); err != nil {
			t.Fatal(err)
		}

		const acc = "303030"
		accRoot := filepath.Join(steamDir, "userdata", acc)
		writeTestFiles(t, filepath.Join(accRoot, "730"), map[string]string{
			"local/cfg/cs2_user_keys_0_slot0.vcfg": "BACKUP_KEYS",
			"remotecache.vdf":                      sampleActiveRemoteCacheVDF,
		})
		localCfgPath := filepath.Join(accRoot, "config", "localconfig.vdf")
		writeTestFiles(t, filepath.Dir(localCfgPath), map[string]string{
			"localconfig.vdf": sampleDisabledCloudLocalConfigVDF,
		})
		if err := svc.BackupUser(acc); err != nil {
			t.Fatalf("BackupUser failed: %v", err)
		}

		remoteCachePath := filepath.Join(accRoot, "730", "remotecache.vdf")
		past := time.Date(2025, 5, 1, 8, 0, 0, 0, time.UTC)
		_ = os.Chtimes(remoteCachePath, past, past)
		_ = os.Chtimes(localCfgPath, past, past)
		beforeRemoteInfo, _ := os.Stat(remoteCachePath)
		beforeLocalInfo, _ := os.Stat(localCfgPath)

		res, err := svc.RestoreUserSelectiveWithReport(acc, acc, []string{RestoreCategoryKeys})
		if err != nil {
			t.Fatalf("RestoreUserSelectiveWithReport failed: %v", err)
		}
		if res.SteamCloudStatus == nil || res.SteamCloudStatus.State != steam.SteamCloudStateDisabled || res.SteamCloudStatus.CloudTracked {
			t.Fatalf("expected disabled SteamCloudStatus, got %+v", res.SteamCloudStatus)
		}

		afterRemoteInfo, _ := os.Stat(remoteCachePath)
		afterLocalInfo, _ := os.Stat(localCfgPath)
		if !afterRemoteInfo.ModTime().Equal(beforeRemoteInfo.ModTime()) {
			t.Fatalf("remotecache.vdf mtime changed during selective restore")
		}
		if !afterLocalInfo.ModTime().Equal(beforeLocalInfo.ModTime()) {
			t.Fatalf("localconfig.vdf mtime changed during selective restore")
		}
		gotRemote, _ := os.ReadFile(remoteCachePath)
		if !bytes.Equal(gotRemote, []byte(sampleActiveRemoteCacheVDF)) {
			t.Fatalf("remotecache.vdf content mutated")
		}
	})

	t.Run("absent remotecache reports not_tracked", func(t *testing.T) {
		steamDir, backupDir, configDir := setupTestEnvironment(t)
		svc, err := NewService(configDir, nil)
		if err != nil {
			t.Fatal(err)
		}
		svc.SetSteamPath(steamDir)
		if err := svc.SetBackupPath(backupDir); err != nil {
			t.Fatal(err)
		}

		const acc = "404040"
		writeTestFiles(t, filepath.Join(steamDir, "userdata", acc, "730"), map[string]string{
			"local/cfg/cs2_user_keys_0_slot0.vcfg": "KEYS",
		})
		if err := svc.BackupUser(acc); err != nil {
			t.Fatalf("BackupUser failed: %v", err)
		}

		res, err := svc.RestoreUserSelectiveWithReport(acc, acc, nil)
		if err != nil {
			t.Fatalf("RestoreUserSelectiveWithReport failed: %v", err)
		}
		if res.SteamCloudStatus == nil || res.SteamCloudStatus.State != steam.SteamCloudStateNotTracked || res.SteamCloudStatus.CloudTracked {
			t.Fatalf("expected not_tracked SteamCloudStatus, got %+v", res.SteamCloudStatus)
		}
	})
}

func TestRestoreVersionSelective_IncludesSteamCloudStatus(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	const acc = "505050"
	accRoot := filepath.Join(steamDir, "userdata", acc)
	writeTestFiles(t, filepath.Join(accRoot, "730"), map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "SNAP_KEYS",
		"remotecache.vdf":                      sampleActiveRemoteCacheVDF,
	})

	snap, err := svc.CreateSnapshot(acc, "cloud-test")
	if err != nil {
		t.Fatalf("CreateSnapshot failed: %v", err)
	}

	remoteCachePath := filepath.Join(accRoot, "730", "remotecache.vdf")
	past := time.Date(2025, 4, 1, 9, 0, 0, 0, time.UTC)
	_ = os.Chtimes(remoteCachePath, past, past)
	beforeInfo, _ := os.Stat(remoteCachePath)

	res, err := svc.RestoreVersionSelective(acc, snap.ID, []string{RestoreCategoryKeys})
	if err != nil {
		t.Fatalf("RestoreVersionSelective failed: %v", err)
	}
	if res == nil || res.SteamCloudStatus == nil {
		t.Fatalf("expected non-nil RestoreResult.SteamCloudStatus, got %+v", res)
	}
	if res.SteamCloudStatus.State != steam.SteamCloudStateActive || !res.SteamCloudStatus.CloudTracked || res.SteamCloudStatus.TrackedFileCount != 2 {
		t.Fatalf("unexpected SteamCloudStatus: %+v", res.SteamCloudStatus)
	}

	afterInfo, _ := os.Stat(remoteCachePath)
	if !afterInfo.ModTime().Equal(beforeInfo.ModTime()) {
		t.Fatalf("remotecache.vdf mtime changed during selective snapshot restore")
	}
}

func TestRestoreLaunchOptionsOnly_OmitsSteamCloudStatus(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	const acc = "606060"
	accRoot := filepath.Join(steamDir, "userdata", acc)
	writeTestFiles(t, filepath.Join(accRoot, "730"), map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg": "KEYS_V1",
		"remotecache.vdf":                      sampleActiveRemoteCacheVDF,
	})
	writeTestLocalConfigVDF(t, steamDir, acc, "-freq 240")

	snap, err := svc.CreateSnapshot(acc, "with-lo-and-cloud")
	if err != nil {
		t.Fatalf("CreateSnapshot failed: %v", err)
	}

	// Mutate live LaunchOptions
	mgr := steam.NewLaunchOptionsManager(steamDir)
	if err := mgr.SetLaunchOptions(acc, "-novid"); err != nil {
		t.Fatal(err)
	}

	// 1. Mirror launch-options-only restore -> SteamCloudStatus MUST be nil
	mirrorRes, err := svc.RestoreUserSelectiveWithReport(acc, acc, []string{RestoreCategoryLaunchOptions})
	if err != nil {
		t.Fatalf("RestoreUserSelectiveWithReport(launch_options only) failed: %v", err)
	}
	if mirrorRes.SteamCloudStatus != nil {
		t.Fatalf("expected nil SteamCloudStatus for mirror launch-options-only restore, got %+v", mirrorRes.SteamCloudStatus)
	}

	// 2. Snapshot launch-options-only restore -> SteamCloudStatus MUST be nil
	if err := mgr.SetLaunchOptions(acc, "-high"); err != nil {
		t.Fatal(err)
	}
	snapRes, err := svc.RestoreVersionSelective(acc, snap.ID, []string{RestoreCategoryLaunchOptions})
	if err != nil {
		t.Fatalf("RestoreVersionSelective(launch_options only) failed: %v", err)
	}
	if snapRes.SteamCloudStatus != nil {
		t.Fatalf("expected nil SteamCloudStatus for snapshot launch-options-only restore, got %+v", snapRes.SteamCloudStatus)
	}

	// 3. Restoring any 730/ file category -> SteamCloudStatus MUST be non-nil and active
	fileRes, err := svc.RestoreVersionSelective(acc, snap.ID, []string{RestoreCategoryKeys})
	if err != nil {
		t.Fatalf("RestoreVersionSelective(keys) failed: %v", err)
	}
	if fileRes.SteamCloudStatus == nil || !fileRes.SteamCloudStatus.CloudTracked {
		t.Fatalf("expected active SteamCloudStatus when 730/ files are restored, got %+v", fileRes.SteamCloudStatus)
	}
}

func TestFullRestoreAndRollback_PreserveCloudFilesAndHandleReadOnlyVideo(t *testing.T) {
	steamDir, backupDir, configDir := setupTestEnvironment(t)
	svc, err := NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetSteamPath(steamDir)
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	const srcAcc = "707001"
	const dstAcc = "707002"

	srcRoot := filepath.Join(steamDir, "userdata", srcAcc, "730")
	dstRoot := filepath.Join(steamDir, "userdata", dstAcc, "730")

	// Source contains DIFFERENT remotecache.vdf & *_lastclouded (which must NEVER overwrite dst's cloud state)
	writeTestFiles(t, srcRoot, map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg":             "SRC_KEYS",
		"local/cfg/cs2_video.txt":                          "SRC_VIDEO",
		"local/cfg/cs2_user_keys_0_slot0.vcfg_lastclouded": "STALE_SRC_LASTCLOUDED",
		"remotecache.vdf":                                  "STALE_SRC_REMOTECACHE",
	})
	if err := svc.BackupUser(srcAcc); err != nil {
		t.Fatalf("BackupUser(src) failed: %v", err)
	}

	liveLastClouded := []byte("LIVE_DST_LASTCLOUDED_EXACT")
	writeTestFiles(t, dstRoot, map[string]string{
		"local/cfg/cs2_user_keys_0_slot0.vcfg":             "DST_KEYS_ORIG",
		"local/cfg/cs2_video.txt":                          "DST_VIDEO_LOCKED",
		"local/cfg/cs2_user_keys_0_slot0.vcfg_lastclouded": string(liveLastClouded),
		"remotecache.vdf":                                  sampleActiveRemoteCacheVDF,
		"remote/extra_to_clean.dat":                        "EXTRA",
	})

	remoteCachePath := filepath.Join(dstRoot, "remotecache.vdf")
	lastCloudedPath := filepath.Join(dstRoot, "local", "cfg", "cs2_user_keys_0_slot0.vcfg_lastclouded")
	dstVideoPath := filepath.Join(dstRoot, "local", "cfg", "cs2_video.txt")

	t1 := time.Date(2025, 3, 10, 12, 0, 0, 0, time.UTC)
	t2 := time.Date(2025, 3, 11, 13, 30, 0, 0, time.UTC)
	if err := os.Chtimes(remoteCachePath, t1, t1); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(lastCloudedPath, t2, t2); err != nil {
		t.Fatal(err)
	}
	beforeRemoteInfo, err := os.Stat(remoteCachePath)
	if err != nil {
		t.Fatal(err)
	}
	beforeLastCloudedInfo, err := os.Stat(lastCloudedPath)
	if err != nil {
		t.Fatal(err)
	}

	// Lock dst cs2_video.txt as read-only before full restore
	if err := atomicfile.SetReadOnly(dstVideoPath, true); err != nil {
		t.Fatalf("SetReadOnly(dstVideoPath, true) failed: %v", err)
	}
	defer func() { _ = atomicfile.SetReadOnly(dstVideoPath, false) }()

	assertCloudIntact := func(stage string) {
		t.Helper()
		rcBytes, err := os.ReadFile(remoteCachePath)
		if err != nil {
			t.Fatalf("%s: remotecache.vdf missing: %v", stage, err)
		}
		if !bytes.Equal(rcBytes, []byte(sampleActiveRemoteCacheVDF)) {
			t.Fatalf("%s: remotecache.vdf content mutated: got %q", stage, string(rcBytes))
		}
		rcInfo, err := os.Stat(remoteCachePath)
		if err != nil || !rcInfo.ModTime().Equal(beforeRemoteInfo.ModTime()) {
			t.Fatalf("%s: remotecache.vdf mtime changed (before=%v after=%v err=%v)", stage, beforeRemoteInfo.ModTime(), rcInfo.ModTime(), err)
		}

		lcBytes, err := os.ReadFile(lastCloudedPath)
		if err != nil {
			t.Fatalf("%s: *_lastclouded missing: %v", stage, err)
		}
		if !bytes.Equal(lcBytes, liveLastClouded) {
			t.Fatalf("%s: *_lastclouded content mutated: got %q", stage, string(lcBytes))
		}
		lcInfo, err := os.Stat(lastCloudedPath)
		if err != nil || !lcInfo.ModTime().Equal(beforeLastCloudedInfo.ModTime()) {
			t.Fatalf("%s: *_lastclouded mtime changed (before=%v after=%v err=%v)", stage, beforeLastCloudedInfo.ModTime(), lcInfo.ModTime(), err)
		}
	}

	// 1. Full mirror restore succeeds on read-only cs2_video.txt and preserves cloud files byte-for-byte
	if _, err := svc.RestoreUserSelectiveWithReport(dstAcc, srcAcc, nil); err != nil {
		t.Fatalf("full RestoreUserSelectiveWithReport failed: %v", err)
	}
	assertCloudIntact("after full mirror restore")
	if got := string(readTestFile(t, dstVideoPath)); got != "SRC_VIDEO" {
		t.Fatalf("dst cs2_video.txt = %q, want SRC_VIDEO", got)
	}
	if _, statErr := os.Stat(filepath.Join(dstRoot, "remote", "extra_to_clean.dat")); !os.IsNotExist(statErr) {
		t.Fatalf("expected non-cloud extra file to be cleaned during full restore")
	}

	// 2. Selective restore with RestoreCategoryOther also must NOT overwrite cloud files
	if _, err := svc.RestoreUserSelectiveWithReport(dstAcc, srcAcc, []string{RestoreCategoryOther}); err != nil {
		t.Fatalf("selective RestoreUserSelectiveWithReport(other) failed: %v", err)
	}
	assertCloudIntact("after selective other restore")

	// 3. Rollback with read-only cs2_video.txt succeeds and preserves cloud files byte-for-byte
	if err := atomicfile.SetReadOnly(dstVideoPath, true); err != nil {
		t.Fatalf("re-locking dstVideoPath failed: %v", err)
	}
	if err := svc.RollbackUserRestore(dstAcc); err != nil {
		t.Fatalf("RollbackUserRestore with read-only cs2_video.txt failed: %v", err)
	}
	assertCloudIntact("after rollback")

	// 4. Full snapshot restore with read-only cs2_video.txt preserves cloud files byte-for-byte
	snaps, err := svc.GetSnapshots(dstAcc)
	if err != nil || len(snaps) == 0 {
		t.Fatalf("expected snapshots for %s, got (%+v, %v)", dstAcc, snaps, err)
	}
	if err := atomicfile.SetReadOnly(dstVideoPath, true); err != nil {
		t.Fatalf("locking dstVideoPath before snapshot restore failed: %v", err)
	}
	if _, err := svc.RestoreVersionSelective(dstAcc, snaps[len(snaps)-1].ID, nil); err != nil {
		t.Fatalf("full RestoreVersionSelective with read-only cs2_video.txt failed: %v", err)
	}
	assertCloudIntact("after full snapshot restore")
}
