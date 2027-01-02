package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/crosshair"
	"cs2backup/internal/logger"
	"cs2backup/internal/steam"
	"cs2backup/internal/testutil"
	"cs2backup/internal/viewmodel"
)

func findChange(changes []logger.LogChange, action, key string) (logger.LogChange, bool) {
	for _, c := range changes {
		if (action == "" || c.Action == action) && c.Key == key {
			return c, true
		}
	}
	return logger.LogChange{}, false
}

func latestLogByCategory(logs []logger.LogEntry, category string) (logger.LogEntry, bool) {
	for i := len(logs) - 1; i >= 0; i-- {
		if logs[i].Category == category && logs[i].Level == logger.LevelSuccess {
			return logs[i], true
		}
	}
	return logger.LogEntry{}, false
}

func TestAppService_DetailedLogs_CrosshairAndViewmodel(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "steam")
	cfgDir := filepath.Join(steamDir, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")
	_ = os.MkdirAll(cfgDir, 0755)
	_ = os.MkdirAll(filepath.Join(steamDir, "userdata", "123456"), 0755)
	_ = os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("dummy"), 0644)

	autoexecPath := filepath.Join(cfgDir, "autoexec.cfg")
	_ = os.WriteFile(autoexecPath, []byte("cl_crosshair_gap -3\ncl_crosshairsize 5\nviewmodel_offset_x 2.5\n"), 0644)

	svc := NewAppServiceWithConfigDir(configDir)
	_ = svc.SetSteamPath(steamDir)
	_ = svc.SetCS2Path(cfgDir)

	ch := crosshair.Default()
	ch.Gap = -1
	if _, err := svc.SaveCrosshair(ch); err != nil {
		t.Fatalf("SaveCrosshair failed: %v", err)
	}

	chEntry, ok := latestLogByCategory(svc.GetLogs(), "crosshair")
	if !ok {
		t.Fatalf("expected structured crosshair log entry")
	}
	if gap, found := findChange(chEntry.Changes, "replace", "cl_crosshair_gap"); !found || gap.OldValue != "-3" || gap.NewValue != "-1" {
		t.Fatalf("expected cl_crosshair_gap -3 -> -1, got %+v (all=%+v)", gap, chEntry.Changes)
	}
	if legacy, found := findChange(chEntry.Changes, "comment", "cl_crosshairsize"); !found || legacy.OldValue != "5" {
		t.Fatalf("expected commented cl_crosshairsize=5, got %+v", legacy)
	}

	vm := viewmodel.Viewmodel{
		FOV:        68,
		OffsetX:    1.5,
		OffsetY:    0.5,
		OffsetZ:    -1.5,
		PresetPos:  0,
		LeftHanded: true,
	}
	if _, err := svc.SaveViewmodelToAutoexec(vm); err != nil {
		t.Fatalf("SaveViewmodelToAutoexec failed: %v", err)
	}

	vmEntry, ok := latestLogByCategory(svc.GetLogs(), "viewmodel")
	if !ok {
		t.Fatalf("expected structured viewmodel log entry")
	}
	if ox, found := findChange(vmEntry.Changes, "replace", "viewmodel_offset_x"); !found || ox.OldValue != "2.5" || ox.NewValue != "1.5" {
		t.Fatalf("expected viewmodel_offset_x 2.5 -> 1.5, got %+v (all=%+v)", ox, vmEntry.Changes)
	}
	if lh, found := findChange(vmEntry.Changes, "add", "cl_prefer_lefthanded"); !found || lh.NewValue != "1" {
		t.Fatalf("expected cl_prefer_lefthanded add=1, got %+v", lh)
	}
}

func TestAppService_DetailedLogs_VideoLaunchEditorAndSelectiveRestore(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "steam")
	backupDir := filepath.Join(tempDir, "backup")
	accountID := "123456"

	userCfgDir := filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")
	localCfgDir := filepath.Join(steamDir, "userdata", accountID, "config")
	_ = os.MkdirAll(userCfgDir, 0755)
	_ = os.MkdirAll(localCfgDir, 0755)
	_ = os.MkdirAll(filepath.Join(steamDir, "config"), 0755)
	_ = os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("dummy"), 0644)

	videoPath := filepath.Join(userCfgDir, "cs2_video.txt")
	_ = os.WriteFile(videoPath, []byte("\"video.cfg\"\r\n{\r\n\t\"setting.defaultres\"\t\t\"1920\"\r\n\t\"setting.defaultresheight\"\t\t\"1080\"\r\n}\r\n"), 0644)

	convarsPath := filepath.Join(userCfgDir, "cs2_user_convars_0_slot0.vcfg")
	_ = os.WriteFile(convarsPath, []byte("\"config\"\n{\n\t\"convars\"\n\t{\n\t\t\"sensitivity\"\t\t\"1.20\"\n\t}\n}\n"), 0644)

	keysPath := filepath.Join(userCfgDir, "cs2_user_keys_0_slot0.vcfg")
	_ = os.WriteFile(keysPath, []byte("\"config\"\n{\n\t\"bindings\"\n\t{\n\t\t\"SPACE\"\t\t\"+jump\"\n\t}\n}\n"), 0644)

	localConfigPath := filepath.Join(localCfgDir, "localconfig.vdf")
	_ = os.WriteFile(localConfigPath, []byte(`"UserLocalConfigStore"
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
						"LaunchOptions"		"-novid -freq 144"
					}
				}
			}
		}
	}
}`), 0644)

	svc := NewAppServiceWithConfigDir(configDir)
	_ = svc.SetSteamPath(steamDir)
	_ = svc.SetBackupPath(backupDir)

	// 1. Create snapshot v1 before modifying configs
	snap1, err := svc.CreateSnapshot(accountID, "baseline")
	if err != nil {
		t.Fatalf("CreateSnapshot failed: %v", err)
	}

	// 2. SaveVideoSettings -> logs exact setting.defaultres + ReadOnly change
	err = svc.SaveVideoSettings(accountID, map[string]string{
		"setting.defaultres":       "1440",
		"setting.defaultresheight": "1080",
	}, true)
	if err != nil {
		t.Fatalf("SaveVideoSettings failed: %v", err)
	}
	vidEntry, ok := latestLogByCategory(svc.GetLogs(), "video")
	if !ok {
		t.Fatalf("expected structured video log")
	}
	if res, found := findChange(vidEntry.Changes, "replace", "setting.defaultres"); !found || res.OldValue != "1920" || res.NewValue != "1440" {
		t.Fatalf("expected setting.defaultres 1920 -> 1440, got %+v", res)
	}
	if ro, found := findChange(vidEntry.Changes, "replace", "ReadOnly"); !found || ro.OldValue != "可写" || ro.NewValue != "只读" {
		t.Fatalf("expected ReadOnly 可写 -> 只读, got %+v", ro)
	}

	// 3. SetLaunchOptions -> logs exact flag diff
	if err := svc.SetLaunchOptions(accountID, "-freq 240 -noreflex"); err != nil {
		t.Fatalf("SetLaunchOptions failed: %v", err)
	}
	loEntry, ok := latestLogByCategory(svc.GetLogs(), "launch_options")
	if !ok {
		t.Fatalf("expected structured launch_options log")
	}
	if fq, found := findChange(loEntry.Changes, "replace", "-freq"); !found || fq.OldValue != "144" || fq.NewValue != "240" {
		t.Fatalf("expected -freq 144 -> 240, got %+v", fq)
	}
	if _, found := findChange(loEntry.Changes, "add", "-noreflex"); !found {
		t.Fatalf("expected -noreflex added, got %+v", loEntry.Changes)
	}
	if _, found := findChange(loEntry.Changes, "remove", "-novid"); !found {
		t.Fatalf("expected -novid removed, got %+v", loEntry.Changes)
	}

	// 4. Built-in editor saves cs2_user_convars_0_slot0.vcfg -> logs sensitivity change
	err = svc.SaveConfigFileText(accountID, "cs2_user_convars_0_slot0.vcfg", "\"config\"\n{\n\t\"convars\"\n\t{\n\t\t\"sensitivity\"\t\t\"1.85\"\n\t}\n}\n", false)
	if err != nil {
		t.Fatalf("SaveConfigFileText failed: %v", err)
	}
	edEntry, ok := latestLogByCategory(svc.GetLogs(), "config_editor")
	if !ok {
		t.Fatalf("expected structured config_editor log")
	}
	if sens, found := findChange(edEntry.Changes, "replace", "sensitivity"); !found || sens.OldValue != "1.20" || sens.NewValue != "1.85" {
		t.Fatalf("expected sensitivity 1.20 -> 1.85, got %+v", sens)
	}

	// 5. Selective restore (convars + keys only, skip video) -> logs sensitivity revert and cs2_video.txt skip
	res, err := svc.RestoreVersionSelective(accountID, snap1.ID, []string{"convars", "keys"})
	if err != nil {
		t.Fatalf("RestoreVersionSelective failed: %v", err)
	}
	if res == nil || len(res.Changes) == 0 {
		t.Fatalf("expected non-empty RestoreResult.Changes")
	}
	rstEntry, ok := latestLogByCategory(svc.GetLogs(), "restore")
	if !ok {
		t.Fatalf("expected structured restore log")
	}
	if sens, found := findChange(rstEntry.Changes, "replace", "sensitivity"); !found || sens.OldValue != "1.85" || sens.NewValue != "1.20" {
		t.Fatalf("expected sensitivity restored 1.85 -> 1.20, got %+v", sens)
	}
	if _, found := findChange(rstEntry.Changes, "skip", "local/cfg/cs2_video.txt"); !found {
		t.Fatalf("expected cs2_video.txt skip change, got %+v", rstEntry.Changes)
	}
}

func TestAppService_DetailedLogs_SwitchAccount(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "steam")
	_ = os.MkdirAll(filepath.Join(steamDir, "config"), 0755)
	_ = os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("dummy"), 0644)

	loginVDF := `"users"
{
	"76561198083722517"
	{
		"AccountName"		"acc_one"
		"PersonaName"		"One"
		"RememberPassword"		"1"
		"mostrecent"		"1"
	}
	"76561198083722518"
	{
		"AccountName"		"acc_two"
		"PersonaName"		"Two"
		"RememberPassword"		"1"
		"mostrecent"		"0"
	}
}`
	_ = os.WriteFile(filepath.Join(steamDir, "config", "loginusers.vdf"), []byte(loginVDF), 0644)

	restoreCS2 := steam.SetCS2RunningCheckerForTesting(func() (bool, error) { return false, nil })
	defer restoreCS2()
	restoreReg := steam.SetRegistrySetterForTesting(func(accountName string) error { return nil })
	defer restoreReg()
	restoreShutdown := steam.SetSteamShutdownerForTesting(func(p string) error { return nil })
	defer restoreShutdown()
	restoreStart := steam.SetProcessStarterForTesting(func(p string, args ...string) error { return nil })
	defer restoreStart()

	svc := NewAppServiceWithConfigDir(configDir)
	svc.SetContext(context.Background())
	_ = svc.SetSteamPath(steamDir)

	if err := svc.SwitchSteamAccount("acc_two"); err != nil {
		t.Fatalf("SwitchSteamAccount failed: %v", err)
	}

	swEntry, ok := latestLogByCategory(svc.GetLogs(), "steam")
	if !ok {
		t.Fatalf("expected structured steam switch log")
	}
	if reg, found := findChange(swEntry.Changes, "set", `HKCU\Software\Valve\Steam\AutoLoginUser`); !found || reg.NewValue != "acc_two" {
		t.Fatalf("expected AutoLoginUser=acc_two change, got %+v", reg)
	}
	if mr, found := findChange(swEntry.Changes, "replace", "loginusers.vdf[acc_two].MostRecent"); !found || mr.OldValue != "0" || mr.NewValue != "1" {
		t.Fatalf("expected acc_two MostRecent 0 -> 1, got %+v", mr)
	}
}
