package backup

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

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
