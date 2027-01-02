package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cs2backup/internal/steam"
	"cs2backup/internal/testutil"
	"cs2backup/internal/vcfg"
)

const testActiveRemoteCache = `"730"
{
	"ChangeNumber"		"77"
	"cfg/cs2_user_convars_0_slot0.vcfg"
	{
		"root"		"12"
		"remotetime"		"1735000000"
		"persiststate"		"0"
	}
	"cfg/cs2_user_keys_0_slot0.vcfg"
	{
		"root"		"12"
		"remotetime"		"1735000000"
		"persiststate"		"0"
	}
}
`

func TestAppService_DiagnoseAccountConfig_IncludesReadOnlySteamCloudCheck(t *testing.T) {
	const accountID = "123456789"
	svc, steamDir, cs2CfgDir, _ := setupInspectorAppService(t, accountID)

	restoreCS2 := steam.SetCS2RunningCheckerForTesting(func() (bool, error) {
		return false, nil
	})
	defer restoreCS2()

	restoreMouse := SetMouseSettingsProviderForTesting(func() (*MouseSettings, error) {
		return evaluateMouseSettings("0", "0", "0", "10"), nil
	})
	defer restoreMouse()

	if err := os.WriteFile(filepath.Join(cs2CfgDir, "autoexec.cfg"), []byte("sensitivity 1.5\n"), 0o644); err != nil {
		t.Fatalf("write autoexec: %v", err)
	}
	writeAccountLaunchOptionsVDF(t, steamDir, accountID, "-freq 240 +exec autoexec.cfg")

	remoteCachePath := filepath.Join(steamDir, "userdata", accountID, "730", "remotecache.vdf")
	localConfigPath := filepath.Join(steamDir, "userdata", accountID, "config", "localconfig.vdf")
	if err := os.WriteFile(remoteCachePath, []byte(testActiveRemoteCache), 0o644); err != nil {
		t.Fatalf("write remotecache.vdf: %v", err)
	}

	past := time.Date(2025, 3, 10, 12, 0, 0, 0, time.UTC)
	_ = os.Chtimes(remoteCachePath, past, past)
	_ = os.Chtimes(localConfigPath, past, past)
	beforeRemoteInfo, _ := os.Stat(remoteCachePath)
	beforeLocalInfo, _ := os.Stat(localConfigPath)
	beforeLocalBytes, _ := os.ReadFile(localConfigPath)

	report, err := svc.DiagnoseAccountConfig(accountID)
	if err != nil {
		t.Fatalf("DiagnoseAccountConfig failed: %v", err)
	}
	if !report.Healthy || report.WarningCount != 0 || report.SuggestionCount != 0 {
		t.Fatalf("expected healthy report with active Steam Cloud, got %+v", report)
	}
	if report.SteamCloudStatus == nil || !report.SteamCloudStatus.CloudTracked || report.SteamCloudStatus.TrackedFileCount != 2 {
		t.Fatalf("expected active SteamCloudStatus (2 files), got %+v", report.SteamCloudStatus)
	}

	var cloudCheck *vcfg.DoctorCheckItem
	for i := range report.Checks {
		if report.Checks[i].ID == "steam_cloud_status" {
			cloudCheck = &report.Checks[i]
			break
		}
	}
	if cloudCheck == nil || cloudCheck.Status != vcfg.DoctorStatusInfo || !strings.Contains(cloudCheck.Summary, "上传本地文件") {
		t.Fatalf("unexpected steam_cloud_status check item: %+v", cloudCheck)
	}

	// Strictly read-only invariance on remotecache.vdf and localconfig.vdf
	afterRemoteInfo, _ := os.Stat(remoteCachePath)
	afterLocalInfo, _ := os.Stat(localConfigPath)
	if !afterRemoteInfo.ModTime().Equal(beforeRemoteInfo.ModTime()) {
		t.Fatalf("remotecache.vdf mtime mutated by DiagnoseAccountConfig")
	}
	if !afterLocalInfo.ModTime().Equal(beforeLocalInfo.ModTime()) {
		t.Fatalf("localconfig.vdf mtime mutated by DiagnoseAccountConfig")
	}
	afterRemoteBytes, _ := os.ReadFile(remoteCachePath)
	afterLocalBytes, _ := os.ReadFile(localConfigPath)
	if !bytes.Equal(afterRemoteBytes, []byte(testActiveRemoteCache)) || !bytes.Equal(afterLocalBytes, beforeLocalBytes) {
		t.Fatalf("VDF content mutated by DiagnoseAccountConfig")
	}

	// Disabled cloud via localconfig.vdf AppID 730 CloudEnabled="0"
	disabledLocalConfig := `"UserLocalConfigStore"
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
						"LaunchOptions"		"-freq 240 +exec autoexec.cfg"
						"CloudEnabled"		"0"
					}
				}
			}
		}
	}
}
`
	if err := os.WriteFile(localConfigPath, []byte(disabledLocalConfig), 0o644); err != nil {
		t.Fatalf("write disabled localconfig: %v", err)
	}
	disabledReport, err := svc.DiagnoseAccountConfig(accountID)
	if err != nil {
		t.Fatalf("DiagnoseAccountConfig (disabled) failed: %v", err)
	}
	if !disabledReport.Healthy || disabledReport.SteamCloudStatus == nil || disabledReport.SteamCloudStatus.State != steam.SteamCloudStateDisabled || disabledReport.SteamCloudStatus.CloudTracked {
		t.Fatalf("expected healthy disabled SteamCloudStatus, got %+v", disabledReport)
	}

	// Absent remotecache.vdf + no cloud toggle
	_ = os.Remove(remoteCachePath)
	writeAccountLaunchOptionsVDF(t, steamDir, accountID, "-freq 240 +exec autoexec.cfg")
	absentReport, err := svc.DiagnoseAccountConfig(accountID)
	if err != nil {
		t.Fatalf("DiagnoseAccountConfig (absent) failed: %v", err)
	}
	if !absentReport.Healthy || absentReport.SteamCloudStatus == nil || absentReport.SteamCloudStatus.State != steam.SteamCloudStateNotTracked || absentReport.SteamCloudStatus.RemoteCacheExists {
		t.Fatalf("expected healthy not_tracked SteamCloudStatus, got %+v", absentReport)
	}
	if _, err := os.Stat(remoteCachePath); !os.IsNotExist(err) {
		t.Fatalf("DiagnoseAccountConfig must not recreate absent remotecache.vdf")
	}
}

func TestAppService_UserdataRestores_ReturnSteamCloudStatus(t *testing.T) {
	const accountID = "123456789"
	svc, steamDir, _, userCfgDir := setupInspectorAppService(t, accountID)
	backupDir := filepath.Join(testutil.TempDir(t), "backup")
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatalf("SetBackupPath: %v", err)
	}

	if err := os.WriteFile(filepath.Join(userCfgDir, "cs2_user_keys_0_slot0.vcfg"), []byte(`"config" { "bindings" { "space" "+jump" } }`), 0o644); err != nil {
		t.Fatalf("write keys: %v", err)
	}
	remoteCachePath := filepath.Join(steamDir, "userdata", accountID, "730", "remotecache.vdf")
	if err := os.WriteFile(remoteCachePath, []byte(testActiveRemoteCache), 0o644); err != nil {
		t.Fatalf("write remotecache: %v", err)
	}

	if err := svc.BackupUser(accountID); err != nil {
		t.Fatalf("BackupUser: %v", err)
	}
	snap, err := svc.CreateSnapshot(accountID, "baseline")
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}

	// 1. RestoreUser
	res1, err := svc.RestoreUser(accountID, accountID)
	if err != nil {
		t.Fatalf("RestoreUser: %v", err)
	}
	if res1 == nil || res1.SteamCloudStatus == nil || !res1.SteamCloudStatus.CloudTracked {
		t.Fatalf("RestoreUser expected active SteamCloudStatus, got %+v", res1)
	}

	// 2. RestoreUserSelective
	res2, err := svc.RestoreUserSelective(accountID, accountID, []string{"keys"})
	if err != nil {
		t.Fatalf("RestoreUserSelective: %v", err)
	}
	if res2 == nil || res2.SteamCloudStatus == nil || !res2.SteamCloudStatus.CloudTracked {
		t.Fatalf("RestoreUserSelective expected active SteamCloudStatus, got %+v", res2)
	}

	// 3. RestoreSnapshot
	res3, err := svc.RestoreSnapshot(accountID, snap.ID)
	if err != nil {
		t.Fatalf("RestoreSnapshot: %v", err)
	}
	if res3 == nil || res3.SteamCloudStatus == nil || !res3.SteamCloudStatus.CloudTracked {
		t.Fatalf("RestoreSnapshot expected active SteamCloudStatus, got %+v", res3)
	}

	// 4. RestoreVersion
	res4, err := svc.RestoreVersion(accountID, snap.ID)
	if err != nil {
		t.Fatalf("RestoreVersion: %v", err)
	}
	if res4 == nil || res4.SteamCloudStatus == nil || !res4.SteamCloudStatus.CloudTracked {
		t.Fatalf("RestoreVersion expected active SteamCloudStatus, got %+v", res4)
	}

	// 5. RestoreVersionSelective
	res5, err := svc.RestoreVersionSelective(accountID, snap.ID, []string{"keys"})
	if err != nil {
		t.Fatalf("RestoreVersionSelective: %v", err)
	}
	if res5 == nil || res5.SteamCloudStatus == nil || !res5.SteamCloudStatus.CloudTracked {
		t.Fatalf("RestoreVersionSelective expected active SteamCloudStatus, got %+v", res5)
	}

	// Verify log drawer received a non-blocking cloud conflict guidance entry
	foundReminderLog := false
	for _, entry := range svc.GetLogs() {
		if strings.Contains(entry.Message, "上传本地文件") {
			foundReminderLog = true
			break
		}
	}
	if !foundReminderLog {
		t.Fatalf("expected restore logs to contain Steam Cloud conflict guidance ('上传本地文件')")
	}
}
