package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/settings"
	"cs2backup/internal/steam"
	"cs2backup/internal/testutil"
	"cs2backup/internal/tray"
)

func setupTrayTestEnv(t *testing.T) (*AppService, *mockEmitter, string, string) {
	t.Helper()
	root := testutil.TempDir(t)
	configDir := filepath.Join(root, "config")
	steamDir := filepath.Join(root, "steam")
	backupDir := filepath.Join(root, "backup")

	for _, id := range []string{"1001", "1002", "1003", "1004", "1005"} {
		localDir := filepath.Join(steamDir, "userdata", id, "730", "local", "cfg")
		if err := os.MkdirAll(localDir, 0o755); err != nil {
			t.Fatalf("mkdir userdata %s: %v", id, err)
		}
		if err := os.WriteFile(filepath.Join(localDir, "cs2_user_keys_0_slot0.vcfg"), []byte(`"config" {}`), 0o644); err != nil {
			t.Fatalf("write vcfg %s: %v", id, err)
		}
	}
	if err := os.MkdirAll(filepath.Join(steamDir, "config"), 0o755); err != nil {
		t.Fatalf("mkdir steam config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("fake-steam"), 0o644); err != nil {
		t.Fatalf("write steam.exe: %v", err)
	}

	// 5 accounts: 4 remembered (1001 active, 1004 newest, 1003 second newest, 1002 oldest), 1 not remembered (1005).
	vdf := `"users"
{
	"76561197960266729"
	{
		"AccountName"		"main_acc"
		"PersonaName"		"MainPlayer"
		"RememberPassword"	"1"
		"MostRecent"		"1"
		"Timestamp"			"1700000100"
	}
	"76561197960266730"
	{
		"AccountName"		"old_smurf"
		"PersonaName"		"OldSmurf"
		"RememberPassword"	"1"
		"MostRecent"		"0"
		"Timestamp"			"1700000050"
	}
	"76561197960266731"
	{
		"AccountName"		"smurf_two"
		"PersonaName"		"SmurfTwo"
		"RememberPassword"	"1"
		"MostRecent"		"0"
		"Timestamp"			"1700000300"
	}
	"76561197960266732"
	{
		"AccountName"		"smurf_one"
		"PersonaName"		"SmurfOne"
		"RememberPassword"	"1"
		"MostRecent"		"0"
		"Timestamp"			"1700000500"
	}
	"76561197960266733"
	{
		"AccountName"		"no_pwd_acc"
		"PersonaName"		"NoRemember"
		"RememberPassword"	"0"
		"MostRecent"		"0"
		"Timestamp"			"1700000999"
	}
}
`
	if err := os.WriteFile(filepath.Join(steamDir, "config", "loginusers.vdf"), []byte(vdf), 0o644); err != nil {
		t.Fatalf("write loginusers.vdf: %v", err)
	}

	appSvc := NewAppServiceWithConfigDir(configDir)
	mock := &mockEmitter{}
	appSvc.SetEventEmitter(mock.Emit)
	appSvc.SetContext(context.Background())
	appSvc.SetSettingsAutoStartHooksForTesting(
		func() (bool, error) { return false, nil },
		func(bool) error { return nil },
	)

	if err := appSvc.SetSteamPath(steamDir); err != nil {
		t.Fatalf("SetSteamPath failed: %v", err)
	}
	if err := appSvc.SetBackupPath(backupDir); err != nil {
		t.Fatalf("SetBackupPath failed: %v", err)
	}

	return appSvc, mock, configDir, steamDir
}

func findTrayItemByPrefix(items []tray.MenuItem, prefix string) *tray.MenuItem {
	for i := range items {
		if strings.HasPrefix(items[i].Label, prefix) {
			return &items[i]
		}
	}
	return nil
}

func TestAppService_BuildTrayMenuItems_StructureCapAndBackup(t *testing.T) {
	restoreActive := steam.SetActiveSteamUserReaderForTesting(func() (uint32, error) {
		return 1001, nil
	})
	defer restoreActive()

	appSvc, mock, _, _ := setupTrayTestEnv(t)

	showClicked := false
	quitClicked := false
	items := appSvc.BuildTrayMenuItems(
		func() { showClicked = true },
		func() { quitClicked = true },
	)

	showItem := findTrayItemByPrefix(items, "显示主窗口")
	if showItem == nil || showItem.OnClick == nil {
		t.Fatalf("missing clickable 显示主窗口 item: %+v", items)
	}
	showItem.OnClick()
	if !showClicked {
		t.Error("expected onShow callback to run")
	}

	quitItem := findTrayItemByPrefix(items, "退出程序")
	if quitItem == nil || quitItem.OnClick == nil {
		t.Fatalf("missing clickable 退出程序 item: %+v", items)
	}
	quitItem.OnClick()
	if !quitClicked {
		t.Error("expected onQuit callback to run")
	}

	// Active account quick backup item
	backupItem := findTrayItemByPrefix(items, "一键备份当前账号")
	if backupItem == nil || backupItem.Disabled || backupItem.OnClick == nil {
		t.Fatalf("expected enabled backup item for active account, got %+v", backupItem)
	}
	if !strings.Contains(backupItem.Label, "MainPlayer") {
		t.Errorf("expected active account name in backup label, got %q", backupItem.Label)
	}

	backupItem.OnClick()

	// Verify backup succeeded and emitted backup:updated + tray:action-result
	mock.mu.Lock()
	var sawBackupUpdated bool
	var sawTraySuccess bool
	for _, ev := range mock.events {
		if ev.name == "backup:updated" && len(ev.data) > 0 && ev.data[0] == "1001" {
			sawBackupUpdated = true
		}
		if ev.name == "tray:action-result" && len(ev.data) > 0 {
			if res, ok := ev.data[0].(TrayActionResult); ok && res.Action == "backup" && res.Success && res.AccountID == "1001" {
				sawTraySuccess = true
			}
		}
	}
	mock.mu.Unlock()

	if !sawBackupUpdated {
		t.Error("expected backup:updated event after tray quick backup")
	}
	if !sawTraySuccess {
		t.Error("expected successful tray:action-result event after tray quick backup")
	}

	// Verify quick-switch submenu: capped at 3 remembered accounts, sorted active first then timestamp desc
	switchMenu := findTrayItemByPrefix(items, "快捷切换账号")
	if switchMenu == nil || len(switchMenu.SubMenu) != 3 {
		t.Fatalf("expected 快捷切换账号 submenu capped at 3 accounts, got %+v", switchMenu)
	}
	// SubMenu[0]: MainPlayer (active -> Checked & Disabled)
	if !strings.Contains(switchMenu.SubMenu[0].Label, "MainPlayer") || !switchMenu.SubMenu[0].Checked || !switchMenu.SubMenu[0].Disabled {
		t.Errorf("expected active account checked+disabled at SubMenu[0], got %+v", switchMenu.SubMenu[0])
	}
	// SubMenu[1]: SmurfOne (ts 500)
	if !strings.Contains(switchMenu.SubMenu[1].Label, "SmurfOne") || switchMenu.SubMenu[1].Disabled || switchMenu.SubMenu[1].Checked {
		t.Errorf("expected SmurfOne enabled at SubMenu[1], got %+v", switchMenu.SubMenu[1])
	}
	// SubMenu[2]: SmurfTwo (ts 300). OldSmurf (ts 50) dropped by 3-item cap; NoRemember excluded.
	if !strings.Contains(switchMenu.SubMenu[2].Label, "SmurfTwo") || switchMenu.SubMenu[2].Disabled {
		t.Errorf("expected SmurfTwo enabled at SubMenu[2], got %+v", switchMenu.SubMenu[2])
	}
}

func TestAppService_BuildTrayMenuItems_DisabledWhenNoActiveAccount(t *testing.T) {
	restoreActive := steam.SetActiveSteamUserReaderForTesting(func() (uint32, error) {
		return 0, nil
	})
	defer restoreActive()

	root := testutil.TempDir(t)
	appSvc := NewAppServiceWithConfigDir(filepath.Join(root, "config"))
	items := appSvc.BuildTrayMenuItems(nil, nil)

	backupItem := findTrayItemByPrefix(items, "一键备份当前账号")
	if backupItem == nil || !backupItem.Disabled || backupItem.OnClick != nil {
		t.Fatalf("expected disabled backup item when no active account, got %+v", backupItem)
	}
}

func TestAppService_TrayQuickSwitch_CS2RunningHardBlock(t *testing.T) {
	restoreActive := steam.SetActiveSteamUserReaderForTesting(func() (uint32, error) {
		return 1001, nil
	})
	defer restoreActive()

	restoreCS2 := steam.SetCS2RunningCheckerForTesting(func() (bool, error) {
		return true, nil
	})
	defer restoreCS2()

	registryTouched := false
	restoreReg := steam.SetRegistrySetterForTesting(func(accountName string) error {
		registryTouched = true
		return nil
	})
	defer restoreReg()

	starterTouched := false
	restoreStart := steam.SetProcessStarterForTesting(func(steamPath string, args ...string) error {
		starterTouched = true
		return nil
	})
	defer restoreStart()

	appSvc, mock, _, _ := setupTrayTestEnv(t)
	items := appSvc.BuildTrayMenuItems(nil, nil)

	switchMenu := findTrayItemByPrefix(items, "快捷切换账号")
	if switchMenu == nil || len(switchMenu.SubMenu) < 2 || switchMenu.SubMenu[1].OnClick == nil {
		t.Fatalf("expected clickable non-active account in switch submenu: %+v", switchMenu)
	}

	// Trigger switch while CS2 is running -> MUST be hard-blocked!
	switchMenu.SubMenu[1].OnClick()

	if registryTouched || starterTouched {
		t.Fatalf("CS2-running hard-block violated: registryTouched=%v starterTouched=%v", registryTouched, starterTouched)
	}

	mock.mu.Lock()
	var blockedEvent *TrayActionResult
	for _, ev := range mock.events {
		if ev.name == "tray:action-result" && len(ev.data) > 0 {
			if res, ok := ev.data[0].(TrayActionResult); ok {
				cp := res
				blockedEvent = &cp
			}
		}
	}
	mock.mu.Unlock()

	if blockedEvent == nil {
		t.Fatal("expected tray:action-result event on CS2-running hard-block")
	}
	if blockedEvent.Success || !blockedEvent.Blocked || blockedEvent.Code != "cs2_running" {
		t.Errorf("unexpected blocked event: %+v", blockedEvent)
	}
	if !strings.Contains(blockedEvent.Message, "CS2") {
		t.Errorf("expected clear Chinese CS2 warning in message, got %q", blockedEvent.Message)
	}

	// Also verify fail-closed behavior when CS2 check itself errors
	restoreCS2Err := steam.SetCS2RunningCheckerForTesting(func() (bool, error) {
		return false, errors.New("process inspection denied")
	})
	defer restoreCS2Err()

	switchMenu.SubMenu[1].OnClick()

	mock.mu.Lock()
	var checkFailedEvent *TrayActionResult
	for _, ev := range mock.events {
		if ev.name == "tray:action-result" && len(ev.data) > 0 {
			if res, ok := ev.data[0].(TrayActionResult); ok && res.Code == "cs2_check_failed" {
				cp := res
				checkFailedEvent = &cp
			}
		}
	}
	mock.mu.Unlock()
	if checkFailedEvent == nil || !checkFailedEvent.Blocked || checkFailedEvent.Success {
		t.Errorf("expected fail-closed cs2_check_failed event, got %+v", checkFailedEvent)
	}
}

func TestAppService_TrayQuickSwitch_UsesLaunchSettingsWhenCS2NotRunning(t *testing.T) {
	restoreActive := steam.SetActiveSteamUserReaderForTesting(func() (uint32, error) {
		return 1001, nil
	})
	defer restoreActive()

	restoreCS2 := steam.SetCS2RunningCheckerForTesting(func() (bool, error) {
		return false, nil
	})
	defer restoreCS2()

	restoreShutdown := steam.SetSteamShutdownerForTesting(func(steamPath string) error {
		return nil
	})
	defer restoreShutdown()

	var switchedAcc string
	restoreReg := steam.SetRegistrySetterForTesting(func(accountName string) error {
		switchedAcc = accountName
		return nil
	})
	defer restoreReg()

	var startedArgs []string
	restoreStart := steam.SetProcessStarterForTesting(func(steamPath string, args ...string) error {
		startedArgs = append([]string(nil), args...)
		return nil
	})
	defer restoreStart()

	appSvc, mock, _, _ := setupTrayTestEnv(t)

	cfg := settings.DefaultSettings()
	cfg.LaunchCS2AfterSwitch = true
	cfg.CS2LaunchServer = settings.CS2LaunchServerPerfectWorld
	if err := appSvc.SaveAppSettings(cfg); err != nil {
		t.Fatalf("SaveAppSettings failed: %v", err)
	}

	items := appSvc.BuildTrayMenuItems(nil, nil)
	switchMenu := findTrayItemByPrefix(items, "快捷切换账号")
	if switchMenu == nil || len(switchMenu.SubMenu) < 2 || switchMenu.SubMenu[1].OnClick == nil {
		t.Fatalf("unexpected switch submenu: %+v", switchMenu)
	}

	switchMenu.SubMenu[1].OnClick()

	if switchedAcc != "smurf_one" {
		t.Errorf("switchedAcc = %q, want %q", switchedAcc, "smurf_one")
	}
	if len(startedArgs) != 3 || startedArgs[0] != "-applaunch" || startedArgs[1] != "730" || startedArgs[2] != "-perfectworld" {
		t.Errorf("expected CS2 perfectworld launch args, got %v", startedArgs)
	}

	mock.mu.Lock()
	var okEvent *TrayActionResult
	for _, ev := range mock.events {
		if ev.name == "tray:action-result" && len(ev.data) > 0 {
			if res, ok := ev.data[0].(TrayActionResult); ok && res.Action == "switch_account" && res.Success {
				cp := res
				okEvent = &cp
			}
		}
	}
	mock.mu.Unlock()
	if okEvent == nil || okEvent.AccountName != "smurf_one" {
		t.Errorf("expected successful switch tray:action-result event, got %+v", okEvent)
	}
}

func TestAppService_GetUsers_EnrichedBackupSummaryAndTags(t *testing.T) {
	restoreActive := steam.SetActiveSteamUserReaderForTesting(func() (uint32, error) {
		return 1001, nil
	})
	defer restoreActive()

	appSvc, _, configDir, _ := setupTrayTestEnv(t)

	// Save note and tags for 1001
	if err := appSvc.SaveUserNote("1001", "主力号"); err != nil {
		t.Fatalf("SaveUserNote failed: %v", err)
	}
	savedTags, err := appSvc.SaveUserTags("1001", []string{" 大号 ", "5E", "5e", "国服"})
	if err != nil {
		t.Fatalf("SaveUserTags failed: %v", err)
	}
	if len(savedTags) != 3 || savedTags[0] != "大号" || savedTags[1] != "5E" || savedTags[2] != "国服" {
		t.Fatalf("unexpected savedTags: %#v", savedTags)
	}

	// Perform a backup for 1001 so LastBackupAt and SnapshotCount get populated
	if err := appSvc.BackupUser("1001"); err != nil {
		t.Fatalf("BackupUser failed: %v", err)
	}

	users, err := appSvc.GetUsers()
	if err != nil {
		t.Fatalf("GetUsers failed: %v", err)
	}

	var mainCard, unbackedCard *steam.UserCardInfo
	for i := range users {
		if users[i].AccountID == "1001" {
			mainCard = &users[i]
		}
		if users[i].AccountID == "1002" {
			unbackedCard = &users[i]
		}
	}
	if mainCard == nil || unbackedCard == nil {
		t.Fatalf("expected accounts 1001 and 1002 in GetUsers, got %+v", users)
	}

	if mainCard.LastBackupAt == "" || mainCard.SnapshotCount != 1 {
		t.Errorf("expected 1001 to have LastBackupAt and SnapshotCount=1, got (%q, %d)", mainCard.LastBackupAt, mainCard.SnapshotCount)
	}
	if len(mainCard.Tags) != 3 || mainCard.Tags[0] != "大号" {
		t.Errorf("expected 1001 tags preserved, got %#v", mainCard.Tags)
	}
	if unbackedCard.LastBackupAt != "" || unbackedCard.SnapshotCount != 0 {
		t.Errorf("expected unbacked 1002 to have empty LastBackupAt and 0 snapshots, got (%q, %d)", unbackedCard.LastBackupAt, unbackedCard.SnapshotCount)
	}
	if unbackedCard.Tags == nil || len(unbackedCard.Tags) != 0 {
		t.Errorf("expected non-nil empty Tags on unbacked card, got %#v", unbackedCard.Tags)
	}

	// Confirm user_notes.json remains strictly map[string]string and user_tags.json exists separately
	notesRaw, err := os.ReadFile(filepath.Join(configDir, "user_notes.json"))
	if err != nil {
		t.Fatalf("read user_notes.json: %v", err)
	}
	var notesMap map[string]string
	if err := json.Unmarshal(notesRaw, &notesMap); err != nil {
		t.Fatalf("user_notes.json schema broken: %v", err)
	}
	if notesMap["1001"] != "主力号" {
		t.Errorf("unexpected note in user_notes.json: %+v", notesMap)
	}
	tagsRaw, err := os.ReadFile(filepath.Join(configDir, "user_tags.json"))
	if err != nil {
		t.Fatalf("read user_tags.json: %v", err)
	}
	var tagsMap map[string][]string
	if err := json.Unmarshal(tagsRaw, &tagsMap); err != nil {
		t.Fatalf("user_tags.json schema broken: %v", err)
	}
	if len(tagsMap["1001"]) != 3 {
		t.Errorf("unexpected tags in user_tags.json: %+v", tagsMap)
	}
}
