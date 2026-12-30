package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/lan"
	"cs2backup/internal/testutil"
)

func setupSteamAccountWithLaunchOptions(t *testing.T, steamDir, accountID, videoContent, launchOpts string) {
	t.Helper()
	cfg730 := filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")
	if err := os.MkdirAll(cfg730, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg730, "cs2_video.txt"), []byte(videoContent), 0o644); err != nil {
		t.Fatal(err)
	}
	cfgDir := filepath.Join(steamDir, "userdata", accountID, "config")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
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
	if err := os.WriteFile(filepath.Join(cfgDir, "localconfig.vdf"), []byte(vdf), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAppService_SyncLaunchOptions_LogsStructuredChanges(t *testing.T) {
	tmp := testutil.TempDir(t)
	configDir := filepath.Join(tmp, "config")
	steamDir := filepath.Join(tmp, "steam")
	_ = os.MkdirAll(filepath.Join(steamDir, "config"), 0o755)
	_ = os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("dummy"), 0o644)

	setupSteamAccountWithLaunchOptions(t, steamDir, "1001", "v1", "-novid")
	setupSteamAccountWithLaunchOptions(t, steamDir, "1002", "v2", "-freq 144")

	svc := NewAppServiceWithConfigDir(configDir)
	if err := svc.SetSteamPath(steamDir); err != nil {
		t.Fatal(err)
	}

	res, err := svc.SyncLaunchOptions([]string{"1001", "1002"}, "-freq 240 +exec autoexec.cfg")
	if err != nil {
		t.Fatalf("SyncLaunchOptions failed: %v", err)
	}
	if res.SuccessCount != 2 || res.FailedCount != 0 {
		t.Fatalf("unexpected sync result: %+v", res)
	}

	if got, _ := svc.GetLaunchOptions("1001"); got != "-freq 240 +exec autoexec.cfg" {
		t.Errorf("1001 options = %q", got)
	}
	if got, _ := svc.GetLaunchOptions("1002"); got != "-freq 240 +exec autoexec.cfg" {
		t.Errorf("1002 options = %q", got)
	}

	entry, ok := latestLogByCategory(svc.GetLogs(), "launch_options")
	if !ok {
		t.Fatalf("expected structured launch_options log entry")
	}
	if len(entry.Changes) == 0 {
		t.Fatalf("expected structured change diffs in launch_options log entry")
	}
}

func TestAppService_ExportImportAndRestoreRemoteLaunchOptionsEndToEnd(t *testing.T) {
	tmp := testutil.TempDir(t)
	configDir := filepath.Join(tmp, "config")
	steamDir := filepath.Join(tmp, "steam")
	backupDir := filepath.Join(tmp, "backup")
	_ = os.MkdirAll(filepath.Join(steamDir, "config"), 0o755)
	_ = os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("dummy"), 0o644)

	setupSteamAccountWithLaunchOptions(t, steamDir, "1001", "MAIN_VID", "-freq 240 +exec autoexec.cfg")
	setupSteamAccountWithLaunchOptions(t, steamDir, "2002", "ALT_VID", "-old-alt-flag")

	svc := NewAppServiceWithConfigDir(configDir)
	if err := svc.SetSteamPath(steamDir); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	// 1. Backup 1001 -> captures mirror metadata
	if err := svc.BackupUser("1001"); err != nil {
		t.Fatalf("BackupUser: %v", err)
	}

	// 2. Export portable package for 1001
	outZip := filepath.Join(tmp, "exports", "pack.zip")
	svc.SetSaveFilePicker(func(title, defaultFilename, filterDisplay, filterPattern string) (string, error) {
		return outZip, nil
	})
	exported, err := svc.ExportPortablePackage("1001", "MainPack", false, true)
	if err != nil {
		t.Fatalf("ExportPortablePackage: %v", err)
	}
	val, err := lan.ValidatePackage(exported)
	if err != nil || !val.AllValid {
		t.Fatalf("ValidatePackage failed: %+v, err=%v", val, err)
	}
	if !val.Metadata.LaunchOptionsCaptured || val.Metadata.LaunchOptions != "-freq 240 +exec autoexec.cfg" {
		t.Fatalf("exported metadata missing launch options: %+v", val.Metadata)
	}

	// 3. Import portable package into remote_<ts>
	svc.SetSingleFilePicker(func(title, filterDisplay, filterPattern string) (string, error) {
		return exported, nil
	})
	imported, err := svc.ImportPortablePackage()
	if err != nil || imported == nil || !strings.HasPrefix(imported.AccountID, "remote_") {
		t.Fatalf("ImportPortablePackage = (%+v, %v)", imported, err)
	}

	// 4. GetBackedUpLaunchOptions exposes both 1001 and imported remote_<ts>
	metas, err := svc.GetBackedUpLaunchOptions()
	if err != nil {
		t.Fatalf("GetBackedUpLaunchOptions: %v", err)
	}
	metaMap := map[string]string{}
	for _, m := range metas {
		if m.LaunchOptionsCaptured {
			metaMap[m.AccountID] = m.LaunchOptions
		}
	}
	if metaMap["1001"] != "-freq 240 +exec autoexec.cfg" {
		t.Fatalf("missing 1001 mirror launch options in %+v", metas)
	}
	if metaMap[imported.AccountID] != "-freq 240 +exec autoexec.cfg" {
		t.Fatalf("missing imported remote launch options in %+v", metas)
	}

	// 5. Restore imported remote backup onto account 2002 -> automatically writes localconfig.vdf
	if _, err := svc.RestoreUserSelective("2002", imported.AccountID, nil); err != nil {
		t.Fatalf("RestoreUserSelective(remote -> 2002): %v", err)
	}
	if got, _ := svc.GetLaunchOptions("2002"); got != "-freq 240 +exec autoexec.cfg" {
		t.Fatalf("2002 launch options = %q, want %q", got, "-freq 240 +exec autoexec.cfg")
	}

	// 6. Rollback info reports pre-restore launch options and rollback restores them
	rbInfo, err := svc.GetUserRollbackInfo("2002")
	if err != nil {
		t.Fatalf("GetUserRollbackInfo: %v", err)
	}
	if !rbInfo.HasRollback || !rbInfo.HasFilesRollback || !rbInfo.HasLaunchOptions || rbInfo.PreviousLaunchOptions != "-old-alt-flag" {
		t.Fatalf("unexpected rollback info: %+v", rbInfo)
	}

	// Rollback skipping launch options leaves -freq 240 intact
	if err := svc.RollbackUserRestoreSkipLaunchOptions("2002"); err != nil {
		t.Fatalf("RollbackUserRestoreSkipLaunchOptions: %v", err)
	}
	if got, _ := svc.GetLaunchOptions("2002"); got != "-freq 240 +exec autoexec.cfg" {
		t.Fatalf("skip rollback touched launch options: %q", got)
	}

	// Full rollback restores -old-alt-flag
	if err := svc.RollbackUserRestore("2002"); err != nil {
		t.Fatalf("RollbackUserRestore: %v", err)
	}
	if got, _ := svc.GetLaunchOptions("2002"); got != "-old-alt-flag" {
		t.Fatalf("full rollback LaunchOptions = %q, want %q", got, "-old-alt-flag")
	}
}
