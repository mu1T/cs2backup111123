package main

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"

	"cs2backup/internal/app"
	"cs2backup/internal/backup"
	"cs2backup/internal/cfgimport"
	"cs2backup/internal/lan"
	"cs2backup/internal/logger"
	"cs2backup/internal/profiles"
	"cs2backup/internal/settings"
	"cs2backup/internal/steam"
	"cs2backup/internal/tray"
	"cs2backup/internal/webdav"

	"cs2backup/internal/testutil"
)

func TestApp_LifecycleAndBindings(t *testing.T) {
	// 启动会尝试自动探测 Steam 目录。这里钉死成「没装」，用例就不依赖宿主机了
	// ——之前就是因为隐式依赖宿主环境，CI 上红过一次。
	restoreDetect := steam.SetSteamPathDetectorForTesting(func() (string, error) {
		return "", steam.ErrSteamNotFound
	})
	defer restoreDetect()

	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	app := NewAppWithConfigDir(configDir)
	if app == nil || app.appService == nil {
		t.Fatalf("expected initialized App and AppService")
	}

	// Startup lifecycle
	ctx := context.Background()
	app.startup(ctx)

	// Check AppInfo
	info := app.GetAppInfo()
	if info.Name != "CS2 Config Backup & Sync" {
		t.Errorf("unexpected name: %s", info.Name)
	}

	// Check that startup logged a success message
	logs := app.GetLogs()
	if len(logs) == 0 {
		t.Fatalf("expected startup log entry")
	}
	if logs[0].Level != logger.LevelSuccess {
		t.Errorf("expected LevelSuccess on startup, got %s", logs[0].Level)
	}

	// Test EmitLog
	e := app.EmitLog(logger.LevelInfo, "UI Loaded")
	if e.Message != "UI Loaded" {
		t.Errorf("expected 'UI Loaded', got %s", e.Message)
	}

	// 不锁死条数：启动过程里可能补上别的日志（比如自动探测 Steam 目录）。
	// 要验的是「启动成功那条在前、EmitLog 那条在后」。
	logsAfter := app.GetLogs()
	if len(logsAfter) < 2 {
		t.Fatalf("expected at least 2 logs, got %d", len(logsAfter))
	}
	if last := logsAfter[len(logsAfter)-1]; last.Message != "UI Loaded" {
		t.Errorf("expected last log to be 'UI Loaded', got %q", last.Message)
	}

	// Test ClearLogs
	app.ClearLogs()
	if len(app.GetLogs()) != 0 {
		t.Errorf("expected 0 logs after ClearLogs")
	}
}

func TestApp_SteamBindings(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "steam")

	_ = os.MkdirAll(filepath.Join(steamDir, "userdata", "123456789"), 0755)
	_ = os.MkdirAll(filepath.Join(steamDir, "config", "avatarcache"), 0755)
	_ = os.WriteFile(filepath.Join(steamDir, "config", "avatarcache", "76561198083722517.png"), []byte("avatar"), 0644)
	_ = os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("dummy"), 0644)

	app := NewAppWithConfigDir(configDir)
	steamSvc, err := steam.NewService(configDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	app.appService.SetSteamService(steamSvc)

	// Set Steam path
	err = app.SetSteamPath(steamDir)
	if err != nil {
		t.Fatalf("SetSteamPath failed: %v", err)
	}
	if p := app.GetSteamPath(); p != steamDir {
		t.Errorf("GetSteamPath = %s, want %s", p, steamDir)
	}

	// Save user note
	err = app.SaveUserNote("123456789", "Primary")
	if err != nil {
		t.Fatalf("SaveUserNote failed: %v", err)
	}

	// Get users
	users, err := app.GetUsers()
	if err != nil {
		t.Fatalf("GetUsers failed: %v", err)
	}
	if len(users) != 1 || users[0].Notes != "Primary" {
		t.Fatalf("unexpected users result: %+v", users)
	}

	// Resolve user name
	name, _ := app.ResolveUserName("123456789")
	if name == "" {
		t.Errorf("expected non-empty resolved name")
	}
}

func TestApp_BackupBindings(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "steam")
	backupDir := filepath.Join(tempDir, "backup")

	_ = os.MkdirAll(filepath.Join(steamDir, "userdata", "123456789", "730", "local", "cfg"), 0755)
	_ = os.MkdirAll(filepath.Join(steamDir, "config", "avatarcache"), 0755)
	_ = os.WriteFile(filepath.Join(steamDir, "config", "avatarcache", "76561198083722517.png"), []byte("avatar"), 0644)
	_ = os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("dummy"), 0644)
	_ = os.WriteFile(filepath.Join(steamDir, "userdata", "123456789", "730", "local", "cfg", "cs2_video.txt"), []byte("video data"), 0644)

	cs2CfgDir := filepath.Join(steamDir, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")
	_ = os.MkdirAll(cs2CfgDir, 0755)
	_ = os.WriteFile(filepath.Join(cs2CfgDir, "autoexec.cfg"), []byte("echo loaded"), 0644)

	app := NewAppWithConfigDir(configDir)
	_ = app.SetSteamPath(steamDir)

	if err := app.SetBackupPath(backupDir); err != nil {
		t.Fatalf("SetBackupPath failed: %v", err)
	}
	if bp := app.GetBackupPath(); bp != backupDir {
		t.Errorf("GetBackupPath = %q, want %q", bp, backupDir)
	}

	// Backup user
	if err := app.BackupUser("123456789"); err != nil {
		t.Fatalf("BackupUser failed: %v", err)
	}

	// Get backed up accounts
	accounts, err := app.GetBackedUpAccounts()
	if err != nil {
		t.Fatalf("GetBackedUpAccounts failed: %v", err)
	}
	if len(accounts) != 1 || accounts[0] != "123456789" {
		t.Errorf("expected ['123456789'], got %v", accounts)
	}

	// Backup game cfg
	count, err := app.BackupGameCFG("all", nil)
	if err != nil {
		t.Fatalf("BackupGameCFG failed: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 file backed up, got %d", count)
	}

	// Restore game cfg
	restored, err := app.RestoreGameCFG()
	if err != nil {
		t.Fatalf("RestoreGameCFG failed: %v", err)
	}
	if restored != 1 {
		t.Errorf("expected 1 restored file, got %d", restored)
	}

	// Restore user (creating rollback snapshot)
	if _, err := app.RestoreUser("123456789", "123456789"); err != nil {
		t.Fatalf("RestoreUser failed: %v", err)
	}

	// Test Rollback bindings
	if !app.HasUserRollback("123456789") {
		t.Errorf("expected app.HasUserRollback('123456789') to be true")
	}
	if err := app.RollbackUserRestore("123456789"); err != nil {
		t.Fatalf("app.RollbackUserRestore failed: %v", err)
	}
	if !app.HasGameCFGRollback() {
		t.Errorf("expected app.HasGameCFGRollback() to be true")
	}
	if rbCount, err := app.RollbackGameCFG(); err != nil || rbCount != 1 {
		t.Fatalf("app.RollbackGameCFG failed: count=%d, err=%v", rbCount, err)
	}
}

func TestApp_ProcessAndLaunchOptionsBindings(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "steam")
	accountID := "123456789"

	_ = os.MkdirAll(filepath.Join(steamDir, "userdata", accountID, "config"), 0755)
	_ = os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("dummy"), 0644)

	app := NewAppWithConfigDir(configDir)
	_ = app.SetSteamPath(steamDir)

	// IsSteamRunning
	_, err := app.IsSteamRunning()
	if err != nil {
		t.Fatalf("IsSteamRunning failed: %v", err)
	}

	// Set & Get LaunchOptions
	opts := "-novid -freq 240 +fps_max 0"
	if err := app.SetLaunchOptions(accountID, opts); err != nil {
		t.Fatalf("SetLaunchOptions failed: %v", err)
	}

	retrieved, err := app.GetLaunchOptions(accountID)
	if err != nil {
		t.Fatalf("GetLaunchOptions failed: %v", err)
	}
	if retrieved != opts {
		t.Errorf("expected %q, got %q", opts, retrieved)
	}

	// Test StartSteam(true) & StartCS2Game
	var capturedArgs []string
	restore := steam.SetProcessStarterForTesting(func(p string, args ...string) error {
		capturedArgs = args
		return nil
	})
	defer restore()

	if err := app.StartCS2Game(); err != nil {
		t.Fatalf("StartCS2Game failed: %v", err)
	}
	if len(capturedArgs) < 2 || capturedArgs[0] != "-applaunch" || capturedArgs[1] != "730" {
		t.Fatalf("expected CS2 applaunch args, got %v", capturedArgs)
	}
}

func TestApp_VideoBindings(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "steam")
	accountID := "12345678"

	videoDir := filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")
	_ = os.MkdirAll(videoDir, 0755)
	sampleContent := "\"video.cfg\"\n{\n\t\"setting.defaultres\"\t\t\"1920\"\n\t\"setting.defaultresheight\"\t\t\"1080\"\n\t\"setting.fullscreen\"\t\t\"1\"\n\t\"setting.msaa_samples\"\t\t\"4\"\n}\n"
	_ = os.WriteFile(filepath.Join(videoDir, "cs2_video.txt"), []byte(sampleContent), 0666)

	app := NewAppWithConfigDir(configDir)
	_ = app.SetSteamPath(steamDir)

	// GetVideoSettings
	cfg, err := app.GetVideoSettings(accountID)
	if err != nil {
		t.Fatalf("GetVideoSettings failed: %v", err)
	}
	if cfg.Settings["setting.defaultres"] != "1920" {
		t.Errorf("expected defaultres 1920, got %s", cfg.Settings["setting.defaultres"])
	}

	// SaveVideoSettings with readOnly
	err = app.SaveVideoSettings(accountID, map[string]string{"setting.defaultres": "1440"}, true)
	if err != nil {
		t.Fatalf("SaveVideoSettings failed: %v", err)
	}

	// SaveAsVideoPreset
	p, err := app.SaveAsVideoPreset(accountID, "测试预设", true)
	if err != nil {
		t.Fatalf("SaveAsVideoPreset failed: %v", err)
	}

	// GetVideoPresets
	list, err := app.GetVideoPresets()
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 preset, got %d", len(list))
	}

	// SetDefaultVideoPreset
	if err := app.SetDefaultVideoPreset(p.ID); err != nil {
		t.Fatalf("SetDefaultVideoPreset failed: %v", err)
	}

	// ApplyDefaultVideoPreset
	targetAccount := "87654321"
	if err := app.ApplyDefaultVideoPreset(targetAccount, false); err != nil {
		t.Fatalf("ApplyDefaultVideoPreset failed: %v", err)
	}

	// DeleteVideoPreset
	if err := app.DeleteVideoPreset(p.ID); err != nil {
		t.Fatalf("DeleteVideoPreset failed: %v", err)
	}
}

func TestApp_LANBindings(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	backupDir := filepath.Join(tempDir, "backup")
	app := NewAppWithConfigDir(configDir)
	app.SetBackupPath(backupDir)

	fakeCfg := filepath.Join(backupDir, "userdata_backup", "123456789", "730", "local", "cfg", "cs2_video.txt")
	if err := os.MkdirAll(filepath.Dir(fakeCfg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fakeCfg, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. StartLANServer
	if err := app.StartLANServer(0, "TestAppServer"); err != nil {
		t.Fatalf("StartLANServer failed: %v", err)
	}
	defer app.StopLANServer()

	// 2. GetLANServerStatus
	status, err := app.GetLANServerStatus()
	if err != nil {
		t.Fatalf("GetLANServerStatus failed: %v", err)
	}
	if !status.Running {
		t.Errorf("expected Running true")
	}

	// 3. ToggleLANPin
	if err := app.ToggleLANPin(true); err != nil {
		t.Fatalf("ToggleLANPin failed: %v", err)
	}

	// 4. RegenerateLANPin
	pin, err := app.RegenerateLANPin()
	if err != nil || len(pin) != 6 {
		t.Fatalf("RegenerateLANPin failed: pin=%s, err=%v", pin, err)
	}

	// 5. CreateLANPackage (empty selection must be rejected; valid selection succeeds)
	if _, err := app.CreateLANPackage("123456789", "EmptyPkg", false, false); err == nil {
		t.Fatalf("expected CreateLANPackage(false, false) to return error")
	}
	pkgPath, err := app.CreateLANPackage("123456789", "TestAppPackage", false, true)
	if err != nil {
		t.Fatalf("CreateLANPackage failed: %v", err)
	}

	// 6. GetLANPackages
	pkgs, err := app.GetLANPackages()
	if err != nil || len(pkgs) != 1 {
		t.Fatalf("GetLANPackages failed: pkgs=%+v, err=%v", pkgs, err)
	}

	// 7. SetLANSharedBackups
	if err := app.SetLANSharedBackups([]string{"123456789"}, []string{pkgPath}); err != nil {
		t.Fatalf("SetLANSharedBackups failed: %v", err)
	}

	// 8. StopLANServer
	if err := app.StopLANServer(); err != nil {
		t.Fatalf("StopLANServer failed: %v", err)
	}
}

func TestApp_DiscoveryAndRemoteBindings(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	backupDir := filepath.Join(tempDir, "backup")

	app := NewAppWithConfigDir(configDir)
	_ = app.SetBackupPath(backupDir)

	// Configure discovery with custom test port to avoid conflict
	disc := lan.NewDiscoveryService(8765, "AppTestPC", "2.0.0")
	disc.SetUDPPort(19877)
	app.appService.SetDiscoveryService(disc)

	// Test Discovery bindings
	if err := app.StartDiscovery(); err != nil {
		t.Fatalf("StartDiscovery failed: %v", err)
	}
	defer app.StopDiscovery()

	if err := app.AddManualDevice("10.0.0.99", 8765); err != nil {
		t.Fatalf("AddManualDevice failed: %v", err)
	}

	devices, err := app.GetDiscoveredDevices()
	if err != nil || len(devices) == 0 {
		t.Fatalf("GetDiscoveredDevices failed: %+v, %v", devices, err)
	}

	// Test StopDiscovery
	if err := app.StopDiscovery(); err != nil {
		t.Fatalf("StopDiscovery failed: %v", err)
	}
}

func TestApp_SwitchSteamAccountAndConfigTextEditing(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "Steam")
	backupDir := filepath.Join(tempDir, "Backup")

	_ = os.MkdirAll(filepath.Join(steamDir, "config"), 0755)
	_ = os.MkdirAll(filepath.Join(steamDir, "userdata", "123456789", "730", "local", "cfg"), 0755)
	gameCfgDir := filepath.Join(steamDir, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")
	_ = os.MkdirAll(gameCfgDir, 0755)
	_ = os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("dummy"), 0755)

	vdfContent := `"users"
{
	"76561198083722517"
	{
		"AccountName"	"test_account_one"
		"PersonaName"	"TestPersonaOne"
		"RememberPassword"	"1"
		"MostRecent"	"1"
	}
	"76561198947920049"
	{
		"AccountName"	"test_account_two"
		"PersonaName"	"TestPersonaTwo"
		"RememberPassword"	"1"
		"MostRecent"	"0"
	}
}
`
	_ = os.WriteFile(filepath.Join(steamPathOr(steamDir, "config", "loginusers.vdf")), []byte(vdfContent), 0644)

	app := NewAppWithConfigDir(configDir)
	_ = app.SetSteamPath(steamDir)
	_ = app.SetBackupPath(backupDir)

	restoreCS2 := steam.SetCS2RunningCheckerForTesting(func() (bool, error) {
		return false, nil
	})
	defer restoreCS2()

	restoreStarter := steam.SetProcessStarterForTesting(func(p string, args ...string) error {
		return nil
	})
	defer restoreStarter()

	restoreRegistry := steam.SetRegistrySetterForTesting(func(accountName string) error {
		return nil
	})
	defer restoreRegistry()

	restoreShutdown := steam.SetSteamShutdownerForTesting(func(p string) error {
		return nil
	})
	defer restoreShutdown()

	// 1. Test SwitchSteamAccount
	if err := app.SwitchSteamAccount("test_account_two"); err != nil {
		t.Fatalf("SwitchSteamAccount failed: %v", err)
	}

	// 2. Test SaveConfigFileText & ReadConfigFile for user config
	userTxt := "bind \"x\" \"slot10\"\n"
	if err := app.SaveConfigFileText("123456789", "molotov.cfg", userTxt, false); err != nil {
		t.Fatalf("SaveConfigFileText failed: %v", err)
	}

	readUser, err := app.ReadConfigFile("123456789", "molotov.cfg")
	if err != nil {
		t.Fatalf("ReadConfigFile failed: %v", err)
	}
	if readUser != userTxt {
		t.Errorf("expected %q, got %q", userTxt, readUser)
	}

	// 3. Test SaveConfigFileText & ReadConfigFile for game_cfg
	gameTxt := "echo \"Loaded via App Binding\"\n"
	if err := app.SaveConfigFileText("game_cfg", "game_app.cfg", gameTxt, false); err != nil {
		t.Fatalf("SaveConfigFileText game_cfg failed: %v", err)
	}

	readGame, err := app.ReadConfigFile("game_cfg", "game_app.cfg")
	if err != nil {
		t.Fatalf("ReadConfigFile game_cfg failed: %v", err)
	}
	if readGame != gameTxt {
		t.Errorf("expected %q, got %q", gameTxt, readGame)
	}

	// 4. Test security check
	if _, err := app.ReadConfigFile("123456789", "../hacked.cfg"); err == nil {
		t.Errorf("expected error for path traversal, got nil")
	}
}

func steamPathOr(parts ...string) string {
	return filepath.Join(parts...)
}

func TestApp_OpenPathInExplorer(t *testing.T) {
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	app := NewAppWithConfigDir(configDir)

	var openedPath string
	app.appService.SetPathOpener(func(p string) error {
		openedPath = p
		return nil
	})

	existingDir := filepath.Join(tempDir, "opened_dir")
	if err := os.MkdirAll(existingDir, 0755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}

	if err := app.OpenPathInExplorer(existingDir); err != nil {
		t.Fatalf("expected OpenPathInExplorer to succeed, got %v", err)
	}
	if openedPath != filepath.Clean(existingDir) {
		t.Errorf("expected openedPath=%s, got %s", filepath.Clean(existingDir), openedPath)
	}
}

func TestApp_SingleInstanceOptions(t *testing.T) {
	tempDir := testutil.TempDir(t)
	app := NewAppWithConfigDir(filepath.Join(tempDir, "config"))
	opts := newAppOptions(app)

	if opts.SingleInstanceLock == nil {
		t.Fatalf("expected SingleInstanceLock to be configured")
	}
	if opts.SingleInstanceLock.UniqueId != singleInstanceUniqueID {
		t.Errorf("UniqueId = %q, want %q", opts.SingleInstanceLock.UniqueId, singleInstanceUniqueID)
	}
	if opts.SingleInstanceLock.OnSecondInstanceLaunch == nil {
		t.Fatalf("expected OnSecondInstanceLaunch callback to be configured")
	}
}

func TestApp_OnSecondInstanceLaunch(t *testing.T) {
	restoreDetect := steam.SetSteamPathDetectorForTesting(func() (string, error) {
		return "", steam.ErrSteamNotFound
	})
	defer restoreDetect()

	tempDir := testutil.TempDir(t)
	app := NewAppWithConfigDir(filepath.Join(tempDir, "config"))

	type ctxKey string
	testCtx := context.WithValue(context.Background(), ctxKey("marker"), "ok")
	app.startup(testCtx)

	var activatedCtx context.Context
	app.windowActivator = func(ctx context.Context) {
		activatedCtx = ctx
	}

	var emittedEvent string
	var emittedArgs []interface{}
	app.eventEmitter = func(ctx context.Context, name string, data ...interface{}) {
		emittedEvent = name
		emittedArgs = data
	}

	launchData := options.SecondInstanceData{
		Args:             []string{"--reopen"},
		WorkingDirectory: tempDir,
	}
	app.onSecondInstanceLaunch(launchData)

	if activatedCtx != testCtx {
		t.Fatalf("expected windowActivator to receive startup context")
	}
	if emittedEvent != secondInstanceEventName {
		t.Errorf("emittedEvent = %q, want %q", emittedEvent, secondInstanceEventName)
	}
	if len(emittedArgs) != 1 {
		t.Fatalf("expected 1 emitted arg, got %d", len(emittedArgs))
	}
	gotData, ok := emittedArgs[0].(options.SecondInstanceData)
	if !ok || gotData.WorkingDirectory != tempDir || len(gotData.Args) != 1 || gotData.Args[0] != "--reopen" {
		t.Errorf("unexpected emitted SecondInstanceData: %#v", emittedArgs[0])
	}

	logs := app.GetLogs()
	if len(logs) == 0 {
		t.Fatalf("expected log entry for second instance")
	}
	last := logs[len(logs)-1]
	if last.Level != logger.LevelInfo || last.Message != "检测到重复启动请求，已激活当前窗口" {
		t.Errorf("unexpected log entry: %+v", last)
	}

	// Default activator must be a safe no-op when ctx has no Wails frontend attached.
	activateMainWindow(nil)
	activateMainWindow(context.Background())
}

type fakeTrayController struct {
	stopped bool
}

func (f *fakeTrayController) Stop() {
	f.stopped = true
}

func TestApp_BackgroundResidencyLifecycle(t *testing.T) {
	restoreDetect := steam.SetSteamPathDetectorForTesting(func() (string, error) {
		return "", steam.ErrSteamNotFound
	})
	defer restoreDetect()

	tempDir := testutil.TempDir(t)
	app := NewAppWithConfigDir(filepath.Join(tempDir, "config"))
	app.bgTrimDelay = 0 // avoid spawning delayed timer in unit test

	opts := newAppOptions(app)
	if opts.OnBeforeClose == nil || opts.OnShutdown == nil {
		t.Fatalf("expected OnBeforeClose and OnShutdown to be configured")
	}

	fakeTray := &fakeTrayController{}
	var capturedTrayOpts tray.Options
	app.trayStarter = func(o tray.Options) (tray.Controller, error) {
		capturedTrayOpts = o
		return fakeTray, nil
	}

	hiddenCount := 0
	shownCount := 0
	quitCount := 0
	var events []string
	app.windowHider = func(context.Context) { hiddenCount++ }
	app.windowActivator = func(context.Context) { shownCount++ }
	app.appQuitter = func(context.Context) { quitCount++ }
	app.eventEmitter = func(_ context.Context, name string, _ ...interface{}) {
		events = append(events, name)
	}

	app.startup(context.Background())
	if capturedTrayOpts.OnShow == nil || capturedTrayOpts.OnQuit == nil {
		t.Fatalf("expected tray callbacks to be registered")
	}
	if capturedTrayOpts.MenuProvider == nil {
		t.Fatalf("expected tray MenuProvider to be populated")
	}
	menuItems := capturedTrayOpts.MenuProvider()
	if len(menuItems) < 4 {
		t.Fatalf("expected dynamic tray menu items from MenuProvider, got %d", len(menuItems))
	}
	if menuItems[0].Label != "显示主窗口" || menuItems[len(menuItems)-1].Label != "退出程序" {
		t.Fatalf("unexpected tray menu bookends: first=%q last=%q", menuItems[0].Label, menuItems[len(menuItems)-1].Label)
	}

	// Closing the window hides to tray and prevents exit.
	if prevent := app.beforeClose(context.Background()); !prevent {
		t.Fatalf("expected beforeClose to prevent exit when tray is active")
	}
	if hiddenCount != 1 || !app.isInBackground() {
		t.Fatalf("expected window hidden and inBackground=true, hiddenCount=%d bg=%v", hiddenCount, app.isInBackground())
	}

	// Clicking tray icon restores window and exits background mode.
	capturedTrayOpts.OnShow()
	if shownCount != 1 || app.isInBackground() {
		t.Fatalf("expected window shown and inBackground=false, shownCount=%d bg=%v", shownCount, app.isInBackground())
	}

	// Clicking Quit in tray menu marks quitting=true and allows beforeClose to proceed.
	capturedTrayOpts.OnQuit()
	if quitCount != 1 {
		t.Fatalf("expected appQuitter called once, got %d", quitCount)
	}
	if prevent := app.beforeClose(context.Background()); prevent {
		t.Fatalf("expected beforeClose to allow exit after tray quit")
	}

	// Shutdown stops the tray icon cleanly.
	app.shutdown(context.Background())
	if !fakeTray.stopped {
		t.Fatalf("expected tray controller Stop() to be called on shutdown")
	}

	if len(events) < 2 || events[0] != windowHiddenEventName || events[1] != windowShownEventName {
		t.Errorf("unexpected lifecycle events: %v", events)
	}
}

func TestApp_CheckActiveAccountChanges(t *testing.T) {
	restoreActive := steam.SetActiveSteamUserReaderForTesting(func() (uint32, error) {
		return 123456789, nil
	})
	defer restoreActive()

	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "steam")
	backupDir := filepath.Join(tempDir, "backups")

	cfgDir := filepath.Join(steamDir, "userdata", "123456789", "730", "local", "cfg")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatal(err)
	}
	cfgFile := filepath.Join(cfgDir, "cs2_video.txt")
	if err := os.WriteFile(cfgFile, []byte(`"video.cfg" { "setting.defaultres" "1920" }`), 0644); err != nil {
		t.Fatal(err)
	}

	app := NewAppWithConfigDir(configDir)
	if err := app.SetSteamPath(steamDir); err != nil {
		t.Fatal(err)
	}
	if err := app.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	// Before first backup: reports unbacked-up files.
	res1, err := app.CheckActiveAccountChanges()
	if err != nil {
		t.Fatalf("CheckActiveAccountChanges failed: %v", err)
	}
	if res1.AccountID != "123456789" || !res1.HasChanges || res1.HasBackup || res1.ChangedCount != 1 {
		t.Fatalf("unexpected result before backup: %+v", res1)
	}

	// After BackupUser: clean state.
	if err := app.BackupUser("123456789"); err != nil {
		t.Fatalf("BackupUser failed: %v", err)
	}
	res2, err := app.CheckActiveAccountChanges()
	if err != nil {
		t.Fatalf("CheckActiveAccountChanges after backup failed: %v", err)
	}
	if res2.HasChanges || !res2.HasBackup || res2.ChangedCount != 0 {
		t.Fatalf("expected clean state after backup, got %+v", res2)
	}

	// Modify live file: detects 1 modified file.
	if err := os.WriteFile(cfgFile, []byte(`"video.cfg" { "setting.defaultres" "1280" }`), 0644); err != nil {
		t.Fatal(err)
	}
	res3, err := app.CheckActiveAccountChanges()
	if err != nil {
		t.Fatalf("CheckActiveAccountChanges after edit failed: %v", err)
	}
	if !res3.HasChanges || !res3.HasBackup || res3.ModifiedCount != 1 || res3.Fingerprint == "" {
		t.Fatalf("expected 1 modified file after edit, got %+v", res3)
	}
}

func TestApp_SettingsLifecycle(t *testing.T) {
	restoreDetect := steam.SetSteamPathDetectorForTesting(func() (string, error) {
		return "", steam.ErrSteamNotFound
	})
	defer restoreDetect()

	tempDir := testutil.TempDir(t)
	app := NewAppWithConfigDir(filepath.Join(tempDir, "config"))
	app.bgTrimDelay = 0

	regAutoStart := false
	app.appService.SetSettingsAutoStartHooksForTesting(
		func() (bool, error) { return regAutoStart, nil },
		func(enabled bool) error {
			regAutoStart = enabled
			return nil
		},
	)

	var activeTrays []*fakeTrayController
	app.trayStarter = func(_ tray.Options) (tray.Controller, error) {
		ft := &fakeTrayController{}
		activeTrays = append(activeTrays, ft)
		return ft, nil
	}
	app.windowHider = func(context.Context) {}

	app.startup(context.Background())

	// Default settings enable tray residency, auto-backup on CS2 exit, and change sniffing.
	cfg := app.GetAppSettings()
	if cfg.AutoStart || !cfg.MinimizeToTray || !cfg.SniffChanges || !cfg.AutoBackupOnCS2Exit {
		t.Fatalf("unexpected default settings: %+v", cfg)
	}
	if len(activeTrays) != 1 {
		t.Fatalf("expected 1 tray started on startup, got %d", len(activeTrays))
	}

	// Disabling MinimizeToTray stops the tray immediately and lets beforeClose exit directly.
	next := settings.AppSettings{
		AutoStart:           true,
		MinimizeToTray:      false,
		SniffChanges:        false,
		AutoBackupOnCS2Exit: false,
	}
	if err := app.SaveAppSettings(next); err != nil {
		t.Fatalf("SaveAppSettings failed: %v", err)
	}
	if got := app.GetAppSettings(); got.AutoBackupOnCS2Exit {
		t.Fatalf("expected AutoBackupOnCS2Exit=false after save, got %+v", got)
	}
	if !regAutoStart {
		t.Fatalf("expected OS autostart hook to be enabled")
	}
	if !activeTrays[0].stopped {
		t.Fatalf("expected tray to stop when MinimizeToTray is turned off")
	}
	if prevent := app.beforeClose(context.Background()); prevent {
		t.Fatalf("expected beforeClose to allow direct exit when MinimizeToTray is false")
	}

	// Re-enabling MinimizeToTray restarts the tray and restores close-to-tray behavior.
	next.MinimizeToTray = true
	if err := app.SaveAppSettings(next); err != nil {
		t.Fatalf("SaveAppSettings (re-enable tray) failed: %v", err)
	}
	if len(activeTrays) != 2 {
		t.Fatalf("expected tray to be restarted, got %d instances", len(activeTrays))
	}
	if prevent := app.beforeClose(context.Background()); !prevent {
		t.Fatalf("expected beforeClose to hide to tray after re-enabling MinimizeToTray")
	}

	if !hasAutostartArg([]string{"--autostart"}) || hasAutostartArg([]string{"--other"}) {
		t.Errorf("hasAutostartArg returned unexpected result")
	}
}

func TestApp_AutoExitWatcherRunsSilentlyInTrayWithoutWakingWindow(t *testing.T) {
	restoreDetect := steam.SetSteamPathDetectorForTesting(func() (string, error) {
		return "", steam.ErrSteamNotFound
	})
	defer restoreDetect()

	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "steam")
	backupDir := filepath.Join(tempDir, "backup")
	const accountID = "123456789"

	cfgDir := filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "cs2_video.txt"), []byte(`"video.cfg" { "setting.defaultres" "1920" }`), 0o644); err != nil {
		t.Fatal(err)
	}

	desktopApp := NewAppWithConfigDir(configDir)
	desktopApp.bgTrimDelay = 0
	desktopApp.appService.SetSettingsAutoStartHooksForTesting(
		func() (bool, error) { return false, nil },
		func(bool) error { return nil },
	)
	if err := desktopApp.SetSteamPath(steamDir); err != nil {
		t.Fatal(err)
	}
	if err := desktopApp.SetBackupPath(backupDir); err != nil {
		t.Fatal(err)
	}

	fakeTray := &fakeTrayController{}
	desktopApp.trayStarter = func(_ tray.Options) (tray.Controller, error) {
		return fakeTray, nil
	}

	var windowActivated atomic.Int32
	desktopApp.windowActivator = func(context.Context) {
		windowActivated.Add(1)
	}
	desktopApp.windowHider = func(context.Context) {}

	var running atomic.Bool
	var pollCount atomic.Int32
	var eventsMu sync.Mutex
	var autoBackupEvents []app.AutoBackupCompletedPayload

	desktopApp.appService.SetEventEmitter(func(_ context.Context, name string, data ...interface{}) {
		if name == app.AutoBackupCompletedEvent && len(data) == 1 {
			if payload, ok := data[0].(app.AutoBackupCompletedPayload); ok {
				eventsMu.Lock()
				autoBackupEvents = append(autoBackupEvents, payload)
				eventsMu.Unlock()
			}
		}
	})
	desktopApp.appService.ConfigureAutoExitWatcher(app.AutoExitWatcherOptions{
		IsCS2Running: func() (bool, error) {
			pollCount.Add(1)
			return running.Load(), nil
		},
		ActiveAccountID: func() string { return accountID },
		PollInterval:    10 * time.Millisecond,
		SettleDelay:     20 * time.Millisecond,
	})

	desktopApp.startup(context.Background())
	defer desktopApp.shutdown(context.Background())

	// Minimize to tray so the window is hidden in background mode.
	if prevent := desktopApp.beforeClose(context.Background()); !prevent {
		t.Fatalf("expected beforeClose to minimize to tray")
	}
	if !desktopApp.isInBackground() {
		t.Fatalf("expected app to be in background mode")
	}

	// Simulate CS2 running -> exiting while minimized to tray.
	running.Store(true)
	deadline := time.Now().Add(time.Second)
	before := pollCount.Load()
	for pollCount.Load() < before+2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	running.Store(false)

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		eventsMu.Lock()
		n := len(autoBackupEvents)
		eventsMu.Unlock()
		if n >= 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	eventsMu.Lock()
	gotEvents := append([]app.AutoBackupCompletedPayload(nil), autoBackupEvents...)
	eventsMu.Unlock()
	if len(gotEvents) != 1 || gotEvents[0].AccountID != accountID {
		t.Fatalf("expected 1 auto-backup event while in tray, got %+v", gotEvents)
	}

	snaps, err := desktopApp.GetSnapshots(accountID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 1 || snaps[0].Note != backup.AutoExitSnapshotNote {
		t.Fatalf("expected 1 auto-exit snapshot while in tray, got %+v", snaps)
	}

	// Window MUST NEVER be woken/activated and must remain in background mode.
	if windowActivated.Load() != 0 {
		t.Fatalf("expected zero window activations on auto-exit backup, got %d", windowActivated.Load())
	}
	if !desktopApp.isInBackground() {
		t.Fatalf("expected app to remain in background mode after auto-exit backup")
	}
}

func TestApp_Wave2BindingsSmoke(t *testing.T) {
	restoreDetect := steam.SetSteamPathDetectorForTesting(func() (string, error) {
		return "", steam.ErrSteamNotFound
	})
	defer restoreDetect()

	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "steam")
	backupDir := filepath.Join(tempDir, "backup")

	csgoDir := filepath.Join(steamDir, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo")
	replaysDir := filepath.Join(csgoDir, "replays")
	cfgDir := filepath.Join(csgoDir, "cfg")
	userCfgDir := filepath.Join(steamDir, "userdata", "123456789", "730", "local", "cfg")
	for _, dir := range []string{replaysDir, cfgDir, userCfgDir, filepath.Join(steamDir, "config", "avatarcache")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(replaysDir, "match_01.dem"), []byte("demo-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	desktopApp := NewAppWithConfigDir(configDir)
	if err := desktopApp.SetSteamPath(steamDir); err != nil {
		t.Fatalf("SetSteamPath failed: %v", err)
	}
	if err := desktopApp.SetBackupPath(backupDir); err != nil {
		t.Fatalf("SetBackupPath failed: %v", err)
	}

	// B1: External CFG import preview & apply
	preview, err := desktopApp.PreviewExternalCFGImport("sensitivity 1.25\ncl_radar_scale 0.4\n", nil, false)
	if err != nil {
		t.Fatalf("PreviewExternalCFGImport failed: %v", err)
	}
	if preview.TotalSafeCount != 2 {
		t.Fatalf("expected 2 safe items, got %d", preview.TotalSafeCount)
	}
	applyRes, err := desktopApp.ApplyExternalCFGImport(cfgimport.ApplyRequest{
		RawText:    "sensitivity 1.25\n",
		SourceName: "smoke.cfg",
	})
	if err != nil {
		t.Fatalf("ApplyExternalCFGImport failed: %v", err)
	}
	if applyRes.AppliedCount != 1 {
		t.Fatalf("expected 1 applied item, got %d", applyRes.AppliedCount)
	}

	// B2: Scene profiles & netcafe status
	presets := desktopApp.GetScenePresetSuggestions()
	if len(presets) == 0 {
		t.Fatalf("expected built-in scene preset suggestions")
	}
	savedScene, err := desktopApp.SaveSceneProfile(profiles.SaveSceneRequest{
		Name:            "天梯实战",
		AccountID:       "123456789",
		IncludeAutoexec: true,
	})
	if err != nil {
		t.Fatalf("SaveSceneProfile failed: %v", err)
	}
	scenes, err := desktopApp.ListSceneProfiles()
	if err != nil || len(scenes) != 1 || scenes[0].ID != savedScene.ID {
		t.Fatalf("ListSceneProfiles unexpected: scenes=%+v err=%v", scenes, err)
	}
	if err := desktopApp.DeleteSceneProfile(savedScene.ID); err != nil {
		t.Fatalf("DeleteSceneProfile failed: %v", err)
	}
	ncStatus, err := desktopApp.GetNetcafeSessionStatus()
	if err != nil || ncStatus.Active {
		t.Fatalf("GetNetcafeSessionStatus unexpected: status=%+v err=%v", ncStatus, err)
	}

	// B3: User tags & demo scan/delete
	tags, err := desktopApp.SaveUserTags("123456789", []string{"大号", "完美", "大号"})
	if err != nil {
		t.Fatalf("SaveUserTags failed: %v", err)
	}
	if len(tags) != 2 || tags[0] != "大号" || tags[1] != "完美" {
		t.Fatalf("unexpected normalized tags: %+v", tags)
	}
	demoReport, err := desktopApp.ScanDemoFiles()
	if err != nil || demoReport.TotalCount != 1 {
		t.Fatalf("ScanDemoFiles unexpected: report=%+v err=%v", demoReport, err)
	}
	delRes, err := desktopApp.DeleteDemoFiles([]string{demoReport.Items[0].RelPath})
	if err != nil || delRes.DeletedCount != 1 {
		t.Fatalf("DeleteDemoFiles unexpected: res=%+v err=%v", delRes, err)
	}

	// B4: WebDAV config view
	wdCfg, err := desktopApp.GetWebDAVConfig()
	if err != nil {
		t.Fatalf("GetWebDAVConfig failed: %v", err)
	}
	if wdCfg.RemotePath != webdav.DefaultRemotePath {
		t.Fatalf("expected default remote path %q, got %q", webdav.DefaultRemotePath, wdCfg.RemotePath)
	}
}
