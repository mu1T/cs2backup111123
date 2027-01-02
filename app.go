package main

import (
	"context"
	"fmt"
	"io/fs"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"cs2backup/internal/app"
	"cs2backup/internal/backup"
	"cs2backup/internal/cfgimport"
	"cs2backup/internal/crosshair"
	"cs2backup/internal/lan"
	"cs2backup/internal/logger"
	"cs2backup/internal/memopt"
	"cs2backup/internal/profiles"
	"cs2backup/internal/settings"
	"cs2backup/internal/steam"
	"cs2backup/internal/tray"
	"cs2backup/internal/vcfg"
	"cs2backup/internal/version"
	"cs2backup/internal/video"
	"cs2backup/internal/viewmodel"
	"cs2backup/internal/webdav"
)

// App struct manages Wails lifecycle and frontend bindings
type App struct {
	ctxMu           sync.RWMutex
	ctx             context.Context
	appService      *app.AppService
	windowActivator func(ctx context.Context)
	windowHider     func(ctx context.Context)
	appQuitter      func(ctx context.Context)
	eventEmitter    func(ctx context.Context, name string, data ...interface{})
	trayStarter     func(opts tray.Options) (tray.Controller, error)

	trayMu         sync.Mutex
	trayIcon       []byte
	trayController tray.Controller
	quitting       bool
	shuttingDown   bool
	inBackground   bool
	startHidden    bool
	memOptimizer   *memopt.Optimizer
	bgTrimDelay    time.Duration
	bgTrimTimer    *time.Timer
}

const (
	secondInstanceEventName = "app:second-instance"
	windowHiddenEventName   = "app:window-hidden"
	windowShownEventName    = "app:window-shown"
	defaultBgTrimDelay      = 4 * time.Second
)

// activateMainWindow restores and focuses the existing desktop window when a duplicate launch or tray click occurs.
func activateMainWindow(ctx context.Context) {
	if ctx == nil || ctx.Value("frontend") == nil {
		return
	}
	if runtime.WindowIsMinimised(ctx) {
		runtime.WindowUnminimise(ctx)
	}
	runtime.WindowShow(ctx)
	if !runtime.WindowIsFullscreen(ctx) {
		runtime.WindowSetAlwaysOnTop(ctx, true)
		runtime.WindowSetAlwaysOnTop(ctx, false)
	}
}

func hideMainWindow(ctx context.Context) {
	if ctx == nil || ctx.Value("frontend") == nil {
		return
	}
	runtime.WindowHide(ctx)
}

func quitDesktopApp(ctx context.Context) {
	if ctx == nil || ctx.Value("frontend") == nil {
		return
	}
	runtime.Quit(ctx)
}

// safeEventEmitter emits events only when a valid Wails context is active
func safeEventEmitter(ctx context.Context, name string, data ...interface{}) {
	if ctx == nil || ctx.Value("events") == nil {
		return
	}
	runtime.EventsEmit(ctx, name, data...)
}

// NewApp creates a new App application struct
func NewApp() *App {
	return NewAppWithConfigDir(app.DefaultConfigDir())
}

// NewAppWithConfigDir creates an App struct using the specified configuration directory
func NewAppWithConfigDir(configDir string) *App {
	svc := app.NewAppServiceWithConfigDir(configDir)
	svc.SetEventEmitter(safeEventEmitter)
	return &App{
		appService:      svc,
		windowActivator: activateMainWindow,
		windowHider:     hideMainWindow,
		appQuitter:      quitDesktopApp,
		eventEmitter:    safeEventEmitter,
		memOptimizer:    memopt.NewOptimizer(),
		bgTrimDelay:     defaultBgTrimDelay,
	}
}

func (a *App) setTrayIcon(icon []byte) {
	a.ctxMu.Lock()
	a.trayIcon = icon
	a.ctxMu.Unlock()
}

func (a *App) startTrayIfAvailable(ctx context.Context) {
	a.trayMu.Lock()
	defer a.trayMu.Unlock()

	a.ctxMu.RLock()
	if a.trayController != nil || a.shuttingDown {
		a.ctxMu.RUnlock()
		return
	}
	starter := a.trayStarter
	icon := a.trayIcon
	a.ctxMu.RUnlock()

	if starter == nil {
		// Skip spawning a real OS tray icon when running headless unit tests without Wails frontend.
		if ctx == nil || ctx.Value("frontend") == nil {
			return
		}
		starter = tray.Start
	}

	ctrl, err := starter(tray.Options{
		Tooltip:   "CS2 个人配置备份工具",
		IconBytes: icon,
		OnShow:    a.showFromTray,
		OnQuit:    a.quitFromTray,
		MenuProvider: func() []tray.MenuItem {
			if a.appService == nil {
				return nil
			}
			return a.appService.BuildTrayMenuItems(a.showFromTray, a.quitFromTray)
		},
	})
	if err != nil {
		if a.appService != nil {
			a.appService.LogWarning(fmt.Sprintf("系统托盘初始化失败，关闭窗口将直接退出: %v", err))
		}
		return
	}

	a.ctxMu.Lock()
	if a.shuttingDown {
		a.ctxMu.Unlock()
		ctrl.Stop()
		return
	}
	a.trayController = ctrl
	a.ctxMu.Unlock()
}

func (a *App) stopTray() {
	a.trayMu.Lock()
	defer a.trayMu.Unlock()

	a.ctxMu.Lock()
	ctrl := a.trayController
	a.trayController = nil
	a.ctxMu.Unlock()

	if ctrl != nil {
		ctrl.Stop()
	}
}

// startup is called when the app starts. The context is saved
// so we can call runtime methods.
func (a *App) startup(ctx context.Context) {
	a.ctxMu.Lock()
	a.ctx = ctx
	a.ctxMu.Unlock()
	a.appService.SetContext(ctx)

	a.appService.SetDirectoryPicker(func(title string) (string, error) {
		return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
			Title: title,
		})
	})

	a.appService.SetFilePicker(func(title, filterDisplay, filterPattern string) ([]string, error) {
		return runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
			Title: title,
			Filters: []runtime.FileFilter{
				{
					DisplayName: filterDisplay,
					Pattern:     filterPattern,
				},
			},
		})
	})

	a.appService.SetSingleFilePicker(func(title, filterDisplay, filterPattern string) (string, error) {
		return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
			Title: title,
			Filters: []runtime.FileFilter{
				{
					DisplayName: filterDisplay,
					Pattern:     filterPattern,
				},
			},
		})
	})

	a.appService.SetSaveFilePicker(func(title, defaultFilename, filterDisplay, filterPattern string) (string, error) {
		return runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
			Title:           title,
			DefaultFilename: defaultFilename,
			Filters: []runtime.FileFilter{
				{
					DisplayName: filterDisplay,
					Pattern:     filterPattern,
				},
			},
		})
	})

	a.appService.SetURLOpener(func(targetURL string) error {
		runtime.BrowserOpenURL(a.ctx, targetURL)
		return nil
	})

	info := a.appService.GetAppInfo()
	a.appService.LogSuccess(fmt.Sprintf("%s v%s 启动成功 (平台: %s/%s)", info.Name, info.Version, info.OS, info.Arch))

	// 首次启动没有保存过 Steam 路径时自动探一次，让首屏路径栏就有值，
	// 也让备份服务拿到 Steam 目录（游戏 cfg、快照、准星都靠它）。
	a.appService.EnsureSteamPath()

	// 按设置决定是否启动系统托盘；若为开机自启静默模式则直接进入后台低内存状态。
	// 若托盘初始化失败且设置了 StartHidden，立即显式展示主窗口以防产生无入口幽灵进程。
	cfg := a.GetAppSettings()
	if cfg.MinimizeToTray {
		a.startTrayIfAvailable(ctx)
		a.ctxMu.RLock()
		shouldHide := a.startHidden
		hasTray := a.trayController != nil
		activator := a.windowActivator
		a.ctxMu.RUnlock()
		if shouldHide {
			if hasTray {
				a.enterBackgroundMode(ctx)
			} else if activator != nil {
				activator(ctx)
			}
		}
	}

	// 启动 CS2 退出自动备份监听（无论前台还是托盘最小化均静默运行，永不唤醒窗口）。
	a.startAutoExitWatcherIfAvailable(ctx)
}

func (a *App) startAutoExitWatcherIfAvailable(ctx context.Context) {
	if a.appService == nil {
		return
	}
	// Skip spawning a real OS process polling goroutine in headless unit tests
	// unless the test explicitly configured custom watcher seams.
	if !a.appService.HasCustomAutoExitWatcher() && (ctx == nil || ctx.Value("frontend") == nil) {
		return
	}
	a.appService.StartAutoExitWatcher(ctx)
}

// domReady is invoked once the WebView2 frontend DOM finishes loading.
// When launched hidden via --autostart, startup ran before frontend listeners mounted,
// so re-emit app:window-hidden here to ensure UI polling pauses and hibernation activates.
func (a *App) domReady(ctx context.Context) {
	if !a.isInBackground() {
		return
	}
	a.ctxMu.RLock()
	emitter := a.eventEmitter
	a.ctxMu.RUnlock()
	if emitter != nil {
		emitter(ctx, windowHiddenEventName)
	}
}

func (a *App) isInBackground() bool {
	a.ctxMu.RLock()
	defer a.ctxMu.RUnlock()
	return a.inBackground
}

func (a *App) enterBackgroundMode(ctx context.Context) {
	a.ctxMu.Lock()
	a.inBackground = true
	emitter := a.eventEmitter
	optimizer := a.memOptimizer
	delay := a.bgTrimDelay
	if a.bgTrimTimer != nil {
		a.bgTrimTimer.Stop()
		a.bgTrimTimer = nil
	}
	if optimizer != nil && delay > 0 {
		a.bgTrimTimer = time.AfterFunc(delay, func() {
			if a.isInBackground() {
				optimizer.TrimIfBackground()
			}
		})
	}
	if optimizer != nil {
		// Synchronously tighten Go GC target so a rapid exitBackgroundMode can never lose the race.
		optimizer.SetBackgroundState(true)
	}
	a.ctxMu.Unlock()

	if emitter != nil {
		emitter(ctx, windowHiddenEventName)
	}
	if a.appService != nil {
		a.appService.LogInfo("主窗口已最小化至系统托盘并在后台运行（已启用低内存模式）")
	}
	if optimizer != nil {
		go func() {
			if a.isInBackground() {
				optimizer.TrimIfBackground()
			}
		}()
	}
}

func (a *App) exitBackgroundMode(ctx context.Context) {
	a.ctxMu.Lock()
	wasBackground := a.inBackground
	a.inBackground = false
	if a.bgTrimTimer != nil {
		a.bgTrimTimer.Stop()
		a.bgTrimTimer = nil
	}
	optimizer := a.memOptimizer
	emitter := a.eventEmitter
	if optimizer != nil {
		optimizer.SetBackgroundState(false)
	}
	a.ctxMu.Unlock()

	if wasBackground && emitter != nil {
		emitter(ctx, windowShownEventName)
	}
}

// beforeClose intercepts the window close button to hide into the system tray unless an explicit quit was requested.
func (a *App) beforeClose(ctx context.Context) bool {
	a.ctxMu.RLock()
	quitting := a.quitting
	hasTray := a.trayController != nil
	hider := a.windowHider
	savedCtx := a.ctx
	a.ctxMu.RUnlock()

	if quitting || !hasTray || !a.GetAppSettings().MinimizeToTray {
		return false
	}
	if ctx == nil {
		ctx = savedCtx
	}
	if hider != nil {
		hider(ctx)
	}
	a.enterBackgroundMode(ctx)
	return true
}

func (a *App) showFromTray() {
	a.ctxMu.RLock()
	ctx := a.ctx
	activator := a.windowActivator
	a.ctxMu.RUnlock()

	a.exitBackgroundMode(ctx)
	if activator != nil {
		activator(ctx)
	}
}

func (a *App) quitFromTray() {
	a.ctxMu.Lock()
	a.quitting = true
	ctx := a.ctx
	quitter := a.appQuitter
	a.ctxMu.Unlock()

	if quitter != nil {
		quitter(ctx)
	}
}

func (a *App) shutdown(_ context.Context) {
	a.ctxMu.Lock()
	a.shuttingDown = true
	if a.bgTrimTimer != nil {
		a.bgTrimTimer.Stop()
		a.bgTrimTimer = nil
	}
	a.ctxMu.Unlock()

	a.stopTray()
	if a.appService != nil {
		a.appService.Shutdown()
	}
}

// onSecondInstanceLaunch handles duplicate launch notifications forwarded by Wails SingleInstanceLock.
func (a *App) onSecondInstanceLaunch(data options.SecondInstanceData) {
	a.ctxMu.RLock()
	ctx := a.ctx
	activator := a.windowActivator
	emitter := a.eventEmitter
	a.ctxMu.RUnlock()

	a.exitBackgroundMode(ctx)

	if activator != nil {
		activator(ctx)
	}

	if a.appService != nil {
		a.appService.LogInfo("检测到重复启动请求，已激活当前窗口")
	}

	if emitter != nil {
		emitter(ctx, secondInstanceEventName, data)
	}
}

// GetAppInfo returns application metadata
func (a *App) GetAppInfo() app.AppInfo {
	return a.appService.GetAppInfo()
}

// GetAppSettings returns persisted application behavior settings.
func (a *App) GetAppSettings() settings.AppSettings {
	return a.appService.GetAppSettings()
}

// SaveAppSettings persists application behavior settings and reconciles tray residency immediately.
func (a *App) SaveAppSettings(cfg settings.AppSettings) error {
	if err := a.appService.SaveAppSettings(cfg); err != nil {
		return err
	}
	a.ctxMu.RLock()
	ctx := a.ctx
	a.ctxMu.RUnlock()

	if cfg.MinimizeToTray {
		a.startTrayIfAvailable(ctx)
	} else {
		a.stopTray()
	}
	return nil
}

// GetLogs returns all retained log entries
func (a *App) GetLogs() []logger.LogEntry {
	return a.appService.GetLogs()
}

// ClearLogs clears system logs
func (a *App) ClearLogs() {
	a.appService.ClearLogs()
}

// EmitLog allows logging a message directly from frontend or backend
func (a *App) EmitLog(level, message string) logger.LogEntry {
	return a.appService.EmitLog(level, message)
}

// Steam API bindings

// GetSteamPath returns the currently configured Steam path
func (a *App) GetSteamPath() string {
	return a.appService.GetSteamPath()
}

// SetSteamPath validates and persists a new Steam installation path
func (a *App) SetSteamPath(path string) error {
	return a.appService.SetSteamPath(path)
}

// DetectSteamPath automatically discovers the Steam path on the host system
func (a *App) DetectSteamPath() (string, error) {
	return a.appService.DetectSteamPath()
}

// SelectSteamDirectory opens a native directory picker dialog and configures the selected Steam path
func (a *App) SelectSteamDirectory() (string, error) {
	a.ctxMu.RLock()
	ctx := a.ctx
	a.ctxMu.RUnlock()
	if ctx == nil {
		return "", fmt.Errorf("runtime context not ready")
	}
	dir, err := runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{
		Title: "选择 Steam 安装根目录",
	})
	if err != nil {
		return "", err
	}
	if dir == "" {
		return "", nil // user cancelled
	}
	// 只把路径交回界面，不在这里落盘：用户可能随后点「取消」，
	// 提前保存就回不去了。真正的写入由路径设置弹窗的「保存」统一完成。
	return dir, nil
}

// GetUsers returns all user cards discovered from the Steam installation
func (a *App) GetUsers() ([]steam.UserCardInfo, error) {
	return a.appService.GetUsers()
}

// SaveUserNote persists custom user notes for an account ID
func (a *App) SaveUserNote(accountID string, note string) error {
	return a.appService.SaveUserNote(accountID, note)
}

// SaveUserTags normalizes and persists custom tags for an account ID
func (a *App) SaveUserTags(accountID string, tags []string) ([]string, error) {
	return a.appService.SaveUserTags(accountID, tags)
}

// GetRemoteBackups returns labels for downloaded remote backup archives (not Steam accounts)
func (a *App) GetRemoteBackups() []steam.UserCardInfo {
	return a.appService.GetRemoteBackups()
}

// DeleteRemoteBackup deletes a downloaded or imported remote_* backup directory
func (a *App) DeleteRemoteBackup(remoteID string) error {
	return a.appService.DeleteRemoteBackup(remoteID)
}

// ResolveUserName returns the username for an account ID
func (a *App) ResolveUserName(accountID string) (string, error) {
	return a.appService.ResolveUserName(accountID)
}

// Backup API bindings

// GetBackupPath returns the active backup repository path
func (a *App) GetBackupPath() string {
	return a.appService.GetBackupPath()
}

// SetBackupPath validates and saves the new backup repository path
func (a *App) SetBackupPath(path string) error {
	return a.appService.SetBackupPath(path)
}

// SelectBackupDirectory prompts the user for a backup directory using a native directory picker
func (a *App) SelectBackupDirectory() (string, error) {
	return a.appService.SelectBackupDirectory()
}

// OpenPathInExplorer opens a filesystem path in the host file manager
func (a *App) OpenPathInExplorer(targetPath string) error {
	return a.appService.OpenPathInExplorer(targetPath)
}

// GetCS2CFGPath locates the CS2 game cfg directory
func (a *App) GetCS2CFGPath() (string, error) {
	return a.appService.GetCS2CFGPath()
}

// GetCS2Path returns the manually configured CS2 cfg directory, or "" when auto-detecting
func (a *App) GetCS2Path() string {
	return a.appService.GetCS2Path()
}

// SetCS2Path overrides the CS2 cfg directory; pass an empty string to restore auto-detection
func (a *App) SetCS2Path(path string) error {
	return a.appService.SetCS2Path(path)
}

// SelectCS2Directory opens a native directory picker and saves the normalized CS2 cfg path
func (a *App) SelectCS2Directory() (string, error) {
	return a.appService.SelectCS2Directory()
}

// BackupUser backups userdata/<accountID>/730
func (a *App) BackupUser(accountID string) error {
	return a.appService.BackupUser(accountID)
}

// CheckActiveAccountChanges checks if the currently logged-in Steam account has unbacked-up config changes.
func (a *App) CheckActiveAccountChanges() (*app.ActiveAccountChanges, error) {
	return a.appService.CheckActiveAccountChanges()
}

// RestoreUser restores userdata/<sourceAccountID>/730 into target userdata/<targetAccountID>/730
func (a *App) RestoreUser(targetAccountID, sourceAccountID string) (*backup.RestoreResult, error) {
	return a.appService.RestoreUser(targetAccountID, sourceAccountID)
}

// RestoreUserSelective restores selected categories of userdata/<sourceAccountID>/730 into target userdata/<targetAccountID>/730
func (a *App) RestoreUserSelective(accountID, sourceAccountID string, categories []string) (*backup.RestoreResult, error) {
	return a.appService.RestoreUserSelective(accountID, sourceAccountID, categories)
}

// ListUserCFGFiles scans userdata/<accountID>/730/local/cfg for the config editor
func (a *App) ListUserCFGFiles(accountID string) ([]backup.GameCFGFile, error) {
	return a.appService.ListUserCFGFiles(accountID)
}

// ListGameCFGFiles scans game/csgo/cfg and returns files with origin classification
func (a *App) ListGameCFGFiles() ([]backup.GameCFGFile, error) {
	return a.appService.ListGameCFGFiles()
}

// BackupGameCFG backs up CS2 game configs with mode "all", "custom", or "selected"
func (a *App) BackupGameCFG(mode string, selectedFiles []string) (int, error) {
	return a.appService.BackupGameCFG(mode, selectedFiles)
}

// RestoreGameCFG restores CS2 game configs into game/csgo/cfg
func (a *App) RestoreGameCFG() (int, error) {
	return a.appService.RestoreGameCFG()
}

// GetBackedUpLaunchOptions returns Launch Options capture metadata for all backed-up accounts and remote backups
func (a *App) GetBackedUpLaunchOptions() ([]backup.BackupLaunchOptionsMeta, error) {
	return a.appService.GetBackedUpLaunchOptions()
}

// GetUserRollbackInfo returns details about an account's pre-restore rollback point
func (a *App) GetUserRollbackInfo(accountID string) (*backup.UserRollbackInfo, error) {
	return a.appService.GetUserRollbackInfo(accountID)
}

// HasUserRollback checks if an automatic pre-restore rollback snapshot exists for the target account
func (a *App) HasUserRollback(accountID string) bool {
	return a.appService.HasUserRollback(accountID)
}

// RollbackUserRestore restores the pre-restore rollback snapshot back to the account's userdata/730 directory
func (a *App) RollbackUserRestore(accountID string) error {
	return a.appService.RollbackUserRestore(accountID)
}

// RollbackUserRestoreSkipLaunchOptions restores only the pre-restore userdata/730 files without touching Launch Options
func (a *App) RollbackUserRestoreSkipLaunchOptions(accountID string) error {
	return a.appService.RollbackUserRestoreSkipLaunchOptions(accountID)
}

// HasGameCFGRollback checks if an automatic pre-restore rollback snapshot exists for the global game CFG
func (a *App) HasGameCFGRollback() bool {
	return a.appService.HasGameCFGRollback()
}

// RollbackGameCFG restores the pre-restore rollback snapshot back to the CS2 game cfg directory
func (a *App) RollbackGameCFG() (int, error) {
	return a.appService.RollbackGameCFG()
}

// SelectCFGFiles opens native file dialog allowing user to choose .cfg/.vcfg/.txt files
func (a *App) SelectCFGFiles() ([]string, error) {
	return a.appService.SelectCFGFiles()
}

// GetBackedUpAccounts returns a list of account IDs that have existing backups
func (a *App) GetBackedUpAccounts() ([]string, error) {
	return a.appService.GetBackedUpAccounts()
}

// ReadConfigFile securely reads configuration file text for an account or game_cfg
func (a *App) ReadConfigFile(accountID, relPath string) (string, error) {
	return a.appService.ReadConfigFile(accountID, relPath)
}

// CreateConfigFile 新建一个空的 cfg 文件（只能新建，同名已存在会报错）。
// accountID 传 "game_cfg" 落在 game/csgo/cfg，否则落在该账号的 userdata cfg 目录。
func (a *App) CreateConfigFile(accountID, name string) (string, error) {
	return a.appService.CreateConfigFile(accountID, name)
}

// CreatePracticeCFG 一键新建 CS2 离线跑图练习模板 practice.cfg（绝不覆盖已有同名文件）。
func (a *App) CreatePracticeCFG(accountID string) (string, error) {
	return a.appService.CreatePracticeCFG(accountID)
}

// DeleteConfigFile 删除自定义 CFG 文件（官方和核心 .vcfg 受保护；删除前自动留底备份）。
func (a *App) DeleteConfigFile(accountID, relPath string) error {
	return a.appService.DeleteConfigFile(accountID, relPath)
}

// RenameConfigFile 重命名自定义 CFG 文件（官方和核心 .vcfg 受保护）。
func (a *App) RenameConfigFile(accountID, oldRelPath, newName string) (string, error) {
	return a.appService.RenameConfigFile(accountID, oldRelPath, newName)
}

// GetConfigFileReadOnly reports whether a configuration file is read-only
func (a *App) GetConfigFileReadOnly(accountID, relPath string) (bool, error) {
	return a.appService.GetConfigFileReadOnly(accountID, relPath)
}

// SaveConfigFileText securely saves configuration file text for an account or game_cfg
func (a *App) SaveConfigFileText(accountID, relPath, content string, restoreReadOnly bool) error {
	return a.appService.SaveConfigFileText(accountID, relPath, content, restoreReadOnly)
}

// Snapshot API bindings

// GetSnapshots lists all snapshots for an account
func (a *App) GetSnapshots(accountID string) ([]backup.SnapshotInfo, error) {
	return a.appService.GetSnapshots(accountID)
}

// CreateSnapshot creates an immutable snapshot of userdata/<accountID>/730 with deduplication
func (a *App) CreateSnapshot(accountID, note string) (*backup.SnapshotInfo, error) {
	return a.appService.CreateSnapshot(accountID, note)
}

// RestoreSnapshot restores the specified snapshot into userdata/<accountID>/730
func (a *App) RestoreSnapshot(accountID, snapshotID string) (*backup.RestoreResult, error) {
	return a.appService.RestoreSnapshot(accountID, snapshotID)
}

// DeleteSnapshot deletes the specified snapshot
func (a *App) DeleteSnapshot(accountID, snapshotID string) error {
	return a.appService.DeleteSnapshot(accountID, snapshotID)
}

// CompareSnapshot compares a snapshot against live Steam userdata
func (a *App) CompareSnapshot(accountID, snapshotID string) ([]backup.FileDiffItem, error) {
	return a.appService.CompareSnapshot(accountID, snapshotID)
}

// UpdateSnapshotNote updates the note of an existing snapshot
func (a *App) UpdateSnapshotNote(accountID, snapshotID, note string) (*backup.SnapshotInfo, error) {
	return a.appService.UpdateSnapshotNote(accountID, snapshotID, note)
}

// ToggleSnapshotPin toggles whether a snapshot is pinned
func (a *App) ToggleSnapshotPin(accountID, snapshotID string) (*backup.SnapshotInfo, error) {
	return a.appService.ToggleSnapshotPin(accountID, snapshotID)
}

// CompareSnapshots compares two snapshots belonging to the same account
func (a *App) CompareSnapshots(accountID, baseSnapshotID, targetSnapshotID string) ([]backup.FileDiffItem, error) {
	return a.appService.CompareSnapshots(accountID, baseSnapshotID, targetSnapshotID)
}

// GetTextDiff compares two strings line-by-line
func (a *App) GetTextDiff(textA, textB string) (*backup.DiffResult, error) {
	return a.appService.GetTextDiff(textA, textB)
}

// VerifySnapshotIntegrity re-hashes every file inside a snapshot against its manifest file_hashes
func (a *App) VerifySnapshotIntegrity(accountID, snapshotID string) (*backup.SnapshotIntegrityReport, error) {
	return a.appService.VerifySnapshotIntegrity(accountID, snapshotID)
}

// Process Supervisor and Launch Options bindings

// IsSteamRunning checks whether steam.exe or steamwebhelper.exe is running
func (a *App) IsSteamRunning() (bool, error) {
	return a.appService.IsSteamRunning()
}

// IsCS2Running checks whether cs2.exe is running
func (a *App) IsCS2Running() (bool, error) {
	return a.appService.IsCS2Running()
}

// ShutdownSteam gracefully exits Steam with a 5-second wait timeout before fallback termination
func (a *App) ShutdownSteam() error {
	return a.appService.ShutdownSteam()
}

// StartSteam launches Steam in detached background mode without blocking.
// If launchGame is provided and true, it launches CS2 directly via -applaunch 730.
func (a *App) StartSteam(launchGame bool) error {
	return a.appService.StartSteam(launchGame)
}

// StartCS2Game launches CS2 directly via steam.exe -applaunch 730.
func (a *App) StartCS2Game() error {
	return a.appService.StartCS2Game()
}

// SwitchSteamAccount switches the active Steam account to accountName
func (a *App) SwitchSteamAccount(accountName string) error {
	return a.appService.SwitchSteamAccount(accountName)
}

// SwitchSteamAccountWithOptions switches the active Steam account and optionally launches CS2
// with an explicit server mode ("", "perfectworld" for 国服, or "worldwide" for 国际服).
func (a *App) SwitchSteamAccountWithOptions(accountName string, launchCS2 bool, serverMode string) error {
	return a.appService.SwitchSteamAccountWithOptions(accountName, launchCS2, serverMode)
}

// GetLaunchOptions retrieves CS2 launch options for an account
func (a *App) GetLaunchOptions(accountID string) (string, error) {
	return a.appService.GetLaunchOptions(accountID)
}

// CheckSwitchLaunchConflict checks (read-only) whether the account's LaunchOptions conflicts with serverMode
func (a *App) CheckSwitchLaunchConflict(accountID, serverMode string) (*steam.SwitchLaunchConflict, error) {
	return a.appService.CheckSwitchLaunchConflict(accountID, serverMode)
}

// SetLaunchOptions updates CS2 launch options for an account
func (a *App) SetLaunchOptions(accountID, options string) error {
	return a.appService.SetLaunchOptions(accountID, options)
}

// SyncLaunchOptions applies sanitized CS2 launch options across multiple target accounts atomically
func (a *App) SyncLaunchOptions(accountIDs []string, options string) (*steam.LaunchOptionsSyncResult, error) {
	return a.appService.SyncLaunchOptions(accountIDs, options)
}

// Video Settings and Presets bindings

// GetDisplayModes enumerates display modes supported by the primary monitor
func (a *App) GetDisplayModes() ([]video.DisplayMode, error) {
	return a.appService.GetDisplayModes()
}

// GetVideoSettings reads and parses cs2_video.txt for an account
func (a *App) GetVideoSettings(accountID string) (*video.VideoConfigData, error) {
	return a.appService.GetVideoSettings(accountID)
}

// SaveVideoSettings saves video settings to cs2_video.txt with read-only lock
func (a *App) SaveVideoSettings(accountID string, settings map[string]string, readOnly bool) error {
	return a.appService.SaveVideoSettings(accountID, settings, readOnly)
}

// SelectVideoConfigFile opens native file dialog for selecting a .txt video config
func (a *App) SelectVideoConfigFile() (string, error) {
	return a.appService.SelectVideoConfigFile()
}

// ImportVideoPreset imports an external .txt file as a new preset
func (a *App) ImportVideoPreset(filePath, name string, setAsDefault bool) (*video.VideoPreset, error) {
	return a.appService.ImportVideoPreset(filePath, name, setAsDefault)
}

// SaveAsVideoPreset saves the account's live video config as a new preset
func (a *App) SaveAsVideoPreset(accountID, name string, setAsDefault bool) (*video.VideoPreset, error) {
	return a.appService.SaveAsVideoPreset(accountID, name, setAsDefault)
}

// GetVideoPresets returns all saved video presets
func (a *App) GetVideoPresets() ([]video.VideoPreset, error) {
	return a.appService.GetVideoPresets()
}

// SetDefaultVideoPreset designates a preset as global default
func (a *App) SetDefaultVideoPreset(presetID string) error {
	return a.appService.SetDefaultVideoPreset(presetID)
}

// DeleteVideoPreset deletes a preset
func (a *App) DeleteVideoPreset(presetID string) error {
	return a.appService.DeleteVideoPreset(presetID)
}

// ApplyVideoPreset applies a preset to the target account with optional read-only lock
func (a *App) ApplyVideoPreset(accountID, presetID string, setReadOnly bool) error {
	return a.appService.ApplyVideoPreset(accountID, presetID, setReadOnly)
}

// ApplyDefaultVideoPreset applies the global default preset to the target account
func (a *App) ApplyDefaultVideoPreset(accountID string, setReadOnly bool) error {
	return a.appService.ApplyDefaultVideoPreset(accountID, setReadOnly)
}

// Crosshair Settings bindings

// GetCrosshairState reads the effective crosshair settings across the four-layer
// read-only stack (defaults < machine_convars < user_convars < autoexec.cfg) for accountID.
// Passing an empty accountID preserves legacy autoexec.cfg-only behavior.
func (a *App) GetCrosshairState(accountID string) (*crosshair.State, error) {
	return a.appService.GetCrosshairState(accountID)
}

// SaveCrosshair writes the crosshair into autoexec.cfg, replacing existing keys in place
func (a *App) SaveCrosshair(ch crosshair.Crosshair) (*crosshair.SaveResult, error) {
	return a.appService.SaveCrosshair(ch)
}

// DecodeCrosshairCode parses a share code, including legacy CSGO- format.
// accountID lets legacy codes be converted using that account's CS2 resolution.
func (a *App) DecodeCrosshairCode(accountID, code string) (*crosshair.Crosshair, error) {
	return a.appService.DecodeCrosshairCode(accountID, code)
}

// EncodeCrosshairCode encodes the crosshair into the current CS2 share code format
func (a *App) EncodeCrosshairCode(ch crosshair.Crosshair) (string, error) {
	return a.appService.EncodeCrosshairCode(ch)
}

// ExportCrosshairCFG writes a standalone crosshair.cfg next to autoexec.cfg
func (a *App) ExportCrosshairCFG(ch crosshair.Crosshair) (string, error) {
	return a.appService.ExportCrosshairCFG(ch)
}

// GetCrosshairConsole returns a single-line console command string
func (a *App) GetCrosshairConsole(ch crosshair.Crosshair) string {
	return a.appService.GetCrosshairConsole(ch)
}

// GetCrosshairPresets returns built-in pro presets plus user-saved presets
func (a *App) GetCrosshairPresets() []crosshair.Preset {
	return a.appService.GetCrosshairPresets()
}

// GetHiddenCrosshairPresets returns built-in presets the user has hidden
func (a *App) GetHiddenCrosshairPresets() []crosshair.Preset {
	return a.appService.GetHiddenCrosshairPresets()
}

// SaveCrosshairPreset saves the given crosshair as a user preset
func (a *App) SaveCrosshairPreset(name string, ch crosshair.Crosshair) (*crosshair.Preset, error) {
	return a.appService.SaveCrosshairPreset(name, ch)
}

// DeleteCrosshairPreset deletes a user preset
func (a *App) DeleteCrosshairPreset(id string) error {
	return a.appService.DeleteCrosshairPreset(id)
}

// SetCrosshairPresetHidden hides or restores a built-in preset
func (a *App) SetCrosshairPresetHidden(id string, hidden bool) error {
	return a.appService.SetCrosshairPresetHidden(id, hidden)
}

// GetCrosshairCommands returns the convar lines and one-line console command for a crosshair
func (a *App) GetCrosshairCommands(ch crosshair.Crosshair) crosshair.CommandPreview {
	return a.appService.GetCrosshairCommands(ch)
}

// Viewmodel Settings bindings

// LoadViewmodel aggregates viewmodel settings across machine convars, user convars, and autoexec.cfg
func (a *App) LoadViewmodel(accountID string) (*viewmodel.LoadResult, error) {
	return a.appService.LoadViewmodel(accountID)
}

// SaveViewmodelToAutoexec writes the viewmodel managed block into autoexec.cfg
func (a *App) SaveViewmodelToAutoexec(vm viewmodel.Viewmodel) (*viewmodel.WriteReport, error) {
	return a.appService.SaveViewmodelToAutoexec(vm)
}

// ExportViewmodelCFG exports a standalone viewmodel.cfg to targetPath (or default game/csgo/cfg/viewmodel.cfg)
func (a *App) ExportViewmodelCFG(vm viewmodel.Viewmodel, targetPath string) (string, error) {
	return a.appService.ExportViewmodelCFG(vm, targetPath)
}

// ListViewmodelPresets returns visible built-in presets plus user-saved viewmodel presets
func (a *App) ListViewmodelPresets() ([]viewmodel.Preset, error) {
	return a.appService.ListViewmodelPresets()
}

// SaveViewmodelPreset saves a user-defined viewmodel preset
func (a *App) SaveViewmodelPreset(name string, vm viewmodel.Viewmodel, note string) (*viewmodel.Preset, error) {
	return a.appService.SaveViewmodelPreset(name, vm, note)
}

// DeleteViewmodelPreset deletes a user-defined viewmodel preset
func (a *App) DeleteViewmodelPreset(id string) error {
	return a.appService.DeleteViewmodelPreset(id)
}

// HideBuiltinViewmodelPreset hides a built-in viewmodel preset
func (a *App) HideBuiltinViewmodelPreset(id string) error {
	return a.appService.HideBuiltinViewmodelPreset(id)
}

// RestoreBuiltinViewmodelPresets restores all hidden built-in viewmodel presets
func (a *App) RestoreBuiltinViewmodelPresets() error {
	return a.appService.RestoreBuiltinViewmodelPresets()
}

// ListHiddenBuiltinViewmodelPresets returns currently hidden built-in viewmodel presets
func (a *App) ListHiddenBuiltinViewmodelPresets() ([]viewmodel.Preset, error) {
	return a.appService.ListHiddenBuiltinViewmodelPresets()
}

// Config Profile / Inspector bindings

// GetAccountConfigProfile resolves the read-only four-layer effective Config Profile for an account
func (a *App) GetAccountConfigProfile(accountID string) (*vcfg.ConfigProfile, error) {
	return a.appService.GetAccountConfigProfile(accountID)
}

// DiagnoseAccountConfig executes purely read-only Config Doctor static diagnostics for an account
func (a *App) DiagnoseAccountConfig(accountID string) (*vcfg.DoctorReport, error) {
	return a.appService.DiagnoseAccountConfig(accountID)
}

// CompareAccountProfiles computes a read-only cross-account Semantic Diff between two live Steam accounts
func (a *App) CompareAccountProfiles(leftAccountID, rightAccountID string) (*vcfg.SemanticDiffReport, error) {
	return a.appService.CompareAccountProfiles(leftAccountID, rightAccountID)
}

// CompareSnapshotSemanticDiff computes a strictly .vcfg-only Semantic Diff for Snapshot vs Live (targetSnapshotID == "")
// or Snapshot A vs Snapshot B (targetSnapshotID != "")
func (a *App) CompareSnapshotSemanticDiff(accountID, snapshotID, targetSnapshotID string) (*vcfg.SemanticDiffReport, error) {
	return a.appService.CompareSnapshotSemanticDiff(accountID, snapshotID, targetSnapshotID)
}

// GetManagedKeybinds inspects the global autoexec.cfg managed bind block, handwritten conflicts, and +exec autoexec.cfg status
func (a *App) GetManagedKeybinds(accountID string) (*vcfg.ManagedKeybindsState, error) {
	return a.appService.GetManagedKeybinds(accountID)
}

// SaveManagedKeybind safely updates the managed bind block at the end of game/csgo/cfg/autoexec.cfg (never writes .vcfg)
func (a *App) SaveManagedKeybind(req vcfg.ManagedKeybindMutation) (*vcfg.ManagedKeybindWriteReport, error) {
	return a.appService.SaveManagedKeybind(req)
}

// ClearManagedKeybinds atomically clears the managed bind block from game/csgo/cfg/autoexec.cfg
func (a *App) ClearManagedKeybinds() (*vcfg.ManagedKeybindWriteReport, error) {
	return a.appService.ClearManagedKeybinds()
}

// GetManagedScripts inspects the global autoexec.cfg managed script & alias block, handwritten alias conflicts, and +exec status
func (a *App) GetManagedScripts(accountID string) (*vcfg.ManagedScriptsState, error) {
	return a.appService.GetManagedScripts(accountID)
}

// SaveManagedScript atomically persists a custom alias/script into game/csgo/cfg/autoexec.cfg (strictly before managed binds; never writes .vcfg)
func (a *App) SaveManagedScript(req vcfg.ManagedScriptMutation) (*vcfg.ManagedScriptWriteReport, error) {
	return a.appService.SaveManagedScript(req)
}

// DeleteManagedScript atomically deletes one managed script from game/csgo/cfg/autoexec.cfg
func (a *App) DeleteManagedScript(req vcfg.ManagedScriptDeleteRequest) (*vcfg.ManagedScriptWriteReport, error) {
	return a.appService.DeleteManagedScript(req)
}

// ClearManagedScripts atomically clears the managed scripts block from game/csgo/cfg/autoexec.cfg
func (a *App) ClearManagedScripts(removeBoundKeybinds bool) (*vcfg.ManagedScriptWriteReport, error) {
	return a.appService.ClearManagedScripts(removeBoundKeybinds)
}

// GetManagedConvars inspects the managed overview parameters block in game/csgo/cfg/autoexec.cfg
func (a *App) GetManagedConvars(accountID string) (*vcfg.ManagedConvarsState, error) {
	return a.appService.GetManagedConvars(accountID)
}

// SaveManagedConvars atomically persists batch overview ConVar edits into game/csgo/cfg/autoexec.cfg
func (a *App) SaveManagedConvars(req vcfg.ManagedConvarsMutation) (*vcfg.ManagedConvarsWriteReport, error) {
	return a.appService.SaveManagedConvars(req)
}

// ClearManagedConvars atomically clears the managed overview parameters block from game/csgo/cfg/autoexec.cfg
func (a *App) ClearManagedConvars() (*vcfg.ManagedConvarsWriteReport, error) {
	return a.appService.ClearManagedConvars()
}

// SaveConfigCardFile prompts for a native save path and writes a shareable CS2 config card (.png or .md)
func (a *App) SaveConfigCardFile(defaultFilename, format, content string) (string, error) {
	return a.appService.SaveConfigCardFile(defaultFilename, format, content)
}

// ApplyConfigDoctorFix runs one of the 4 confirmed mechanical Config Doctor fixes with automatic backup
func (a *App) ApplyConfigDoctorFix(accountID, fixKind, target string) (*vcfg.DoctorFixReport, error) {
	return a.appService.ApplyConfigDoctorFix(accountID, fixKind, target)
}

// ExportDiagnosticBundle exports a sanitized diagnostic ZIP archive containing logs, metadata, and file inventory
func (a *App) ExportDiagnosticBundle() (string, error) {
	return a.appService.ExportDiagnosticBundle()
}

// CheckForUpdates checks GitHub Releases for a newer version (notify & link only, never auto-replaces binary)
func (a *App) CheckForUpdates() (*version.UpdateCheckResult, error) {
	return a.appService.CheckForUpdates()
}

// OpenReleasePage opens a verified official GitHub release page URL in the default browser
func (a *App) OpenReleasePage(targetURL string) error {
	return a.appService.OpenReleasePage(targetURL)
}

// SetAssets sets embedded frontend SPA assets on the LAN server
func (a *App) SetAssets(assets fs.FS) {
	a.appService.SetAssets(assets)
}

// SetLANBindAddress 指定局域网共享只在哪张网卡的地址上提供服务，空表示全部网卡。
func (a *App) SetLANBindAddress(addr string) error {
	return a.appService.SetLANBindAddress(addr)
}

// SetLANRateLimit 设置局域网共享的出站限速（bytes/sec），0 表示不限。
func (a *App) SetLANRateLimit(bytesPerSec int) error {
	return a.appService.SetLANRateLimit(bytesPerSec)
}

// RestoreVersion 把账号还原到指定历史版本，还原前会自动留底。
func (a *App) RestoreVersion(accountID, versionID string) (*backup.RestoreResult, error) {
	return a.appService.RestoreVersion(accountID, versionID)
}

// RestoreVersionSelective 把账号按所选分类选择性还原到指定历史版本，还原前会自动留底。
func (a *App) RestoreVersionSelective(accountID, snapshotID string, categories []string) (*backup.RestoreResult, error) {
	return a.appService.RestoreVersionSelective(accountID, snapshotID, categories)
}

// ListGameCFGVersions 返回通用 CFG 的历史版本，最新的在前。
func (a *App) ListGameCFGVersions() ([]string, error) {
	return a.appService.ListGameCFGVersions()
}

// RestoreGameCFGVersion 把通用 CFG 还原到指定历史版本。
func (a *App) RestoreGameCFGVersion(versionID string) (int, error) {
	return a.appService.RestoreGameCFGVersion(versionID)
}

// PreviewBackupPrune 返回收敛时会删掉哪些历史版本，不删任何东西。
func (a *App) PreviewBackupPrune(accountID string) ([]string, error) {
	return a.appService.PreviewBackupPrune(accountID)
}

// ApplyBackupPrune 按当前上限收敛历史版本。
func (a *App) ApplyBackupPrune(accountID string) ([]string, error) {
	return a.appService.ApplyBackupPrune(accountID)
}

// PreviewBackupCleanup 预览可清理的 .bak.* 与 deleted_cfg/ 残留备份文件，不删除任何文件。
func (a *App) PreviewBackupCleanup(minAgeDays int) (*backup.BackupResiduePreview, error) {
	return a.appService.PreviewBackupCleanup(minAgeDays)
}

// CleanBackupResidue 安全清理已验证的 .bak.* 与 deleted_cfg/ 残留备份文件。
func (a *App) CleanBackupResidue(minAgeDays int) (*backup.BackupCleanupResult, error) {
	return a.appService.CleanBackupResidue(minAgeDays)
}

// GetBackupRetention 返回每个账号保留的历史版本数。
func (a *App) GetBackupRetention() int {
	return a.appService.GetBackupRetention()
}

// SetBackupRetention 设置每个账号保留的历史版本数，0 表示不清理。
func (a *App) SetBackupRetention(n int) error {
	return a.appService.SetBackupRetention(n)
}

// LAN Sharing bindings

// StartLANServer starts the LAN sharing server on specified port and name
func (a *App) StartLANServer(port int, name string) error {
	return a.appService.StartLANServer(port, name)
}

// StopLANServer terminates the LAN sharing server
func (a *App) StopLANServer() error {
	return a.appService.StopLANServer()
}

// GetLANServerStatus returns the active status of the LAN sharing server
func (a *App) GetLANServerStatus() (*lan.LANServerStatus, error) {
	return a.appService.GetLANServerStatus()
}

// ToggleLANPin enables or disables PIN authentication for LAN clients
func (a *App) ToggleLANPin(enabled bool) error {
	return a.appService.ToggleLANPin(enabled)
}

// RegenerateLANPin creates a new 6-digit PIN code
func (a *App) RegenerateLANPin() (string, error) {
	return a.appService.RegenerateLANPin()
}

// SetLANSharedBackups configures which local accounts and ZIP packages are shared
func (a *App) SetLANSharedBackups(accountIDs []string, zipPaths []string) error {
	return a.appService.SetLANSharedBackups(accountIDs, zipPaths)
}

// CreateLANPackage builds a standard ZIP package and registers it into LAN sharing
func (a *App) CreateLANPackage(accountID, name string, includeCfg, includeUserdata bool) (string, error) {
	return a.appService.CreateLANPackage(accountID, name, includeCfg, includeUserdata)
}

// ExportPortablePackage prompts for a target path and exports a validated offline portable ZIP package
func (a *App) ExportPortablePackage(accountID, name string, includeCfg, includeUserdata bool) (string, error) {
	return a.appService.ExportPortablePackage(accountID, name, includeCfg, includeUserdata)
}

// ImportPortablePackage prompts for a portable ZIP package, validates and unpacks it into remote_<ts>
func (a *App) ImportPortablePackage() (*lan.DownloadedBackupResult, error) {
	return a.appService.ImportPortablePackage()
}

// DeleteLANPackage deletes a ZIP package inside <backupPath>/lan_packages/*.zip
func (a *App) DeleteLANPackage(zipPath string) error {
	return a.appService.DeleteLANPackage(zipPath)
}

// GetLANPackages lists all ZIP backup packages in the backup repository
func (a *App) GetLANPackages() ([]lan.PackageInfo, error) {
	return a.appService.GetLANPackages()
}

// StartDiscovery launches UDP broadcast and peer discovery on local network
func (a *App) StartDiscovery() error {
	return a.appService.StartDiscovery()
}

// StopDiscovery stops UDP peer discovery
func (a *App) StopDiscovery() error {
	return a.appService.StopDiscovery()
}

// GetDiscoveredDevices returns all discovered local and manual devices
func (a *App) GetDiscoveredDevices() ([]lan.DiscoveredDevice, error) {
	return a.appService.GetDiscoveredDevices()
}

// AddManualDevice adds a target device by IP and port manually
func (a *App) AddManualDevice(ip string, port int) error {
	return a.appService.AddManualDevice(ip, port)
}

// RemoveManualDevice removes a manually added device by IP and port
func (a *App) RemoveManualDevice(ip string, port int) error {
	return a.appService.RemoveManualDevice(ip, port)
}

// ConnectRemoteDevice connects to a remote device and retrieves its shared backups
func (a *App) ConnectRemoteDevice(ip string, port int, pin string) ([]lan.RemoteBackupItem, error) {
	return a.appService.ConnectRemoteDevice(ip, port, pin)
}

// DownloadRemoteBackup downloads a remote backup and unpacks it into the local repository
func (a *App) DownloadRemoteBackup(ip string, port int, pin, backupID string) (*lan.DownloadedBackupResult, error) {
	return a.appService.DownloadRemoteBackup(ip, port, pin, backupID)
}

// External CFG & Snippet Safe Cherry-Pick Importer bindings

// PickExternalCFGFile opens a native file picker for an external .cfg/.txt file and returns its validated text
func (a *App) PickExternalCFGFile() (*cfgimport.FileLoadResult, error) {
	return a.appService.PickExternalCFGFile()
}

// PreviewExternalCFGImport parses and sanitizes external CFG text and returns an autoexec.cfg diff preview
func (a *App) PreviewExternalCFGImport(rawText string, selectedIDs []string, useSelection bool) (*cfgimport.ImportPreview, error) {
	return a.appService.PreviewExternalCFGImport(rawText, selectedIDs, useSelection)
}

// ApplyExternalCFGImport applies selected safe external CFG entries into managed blocks of autoexec.cfg
func (a *App) ApplyExternalCFGImport(req cfgimport.ApplyRequest) (*cfgimport.ApplyResult, error) {
	return a.appService.ApplyExternalCFGImport(req)
}

// Multi-Scene Profiles, Smurf Clone, and Netcafe Temp Session bindings

// GetScenePresetSuggestions returns recommended built-in scene profile naming templates
func (a *App) GetScenePresetSuggestions() []profiles.ScenePresetSuggestion {
	return a.appService.GetScenePresetSuggestions()
}

// ListSceneProfiles returns all saved multi-scene configuration profiles
func (a *App) ListSceneProfiles() ([]profiles.SceneProfile, error) {
	return a.appService.ListSceneProfiles()
}

// SaveSceneProfile captures current configuration artifacts into a named scene profile
func (a *App) SaveSceneProfile(req profiles.SaveSceneRequest) (*profiles.SceneProfile, error) {
	return a.appService.SaveSceneProfile(req)
}

// ApplySceneProfile creates a pre-switch rollback snapshot and applies a saved scene profile
func (a *App) ApplySceneProfile(req profiles.ApplySceneRequest) (*profiles.ApplySceneResult, error) {
	return a.appService.ApplySceneProfile(req)
}

// DeleteSceneProfile safely deletes a saved scene profile by ID
func (a *App) DeleteSceneProfile(profileID string) error {
	return a.appService.DeleteSceneProfile(profileID)
}

// CloneAccountConfig clones selected configuration categories from a source account to one or more target accounts
func (a *App) CloneAccountConfig(req profiles.SmurfCloneRequest) (*profiles.SmurfCloneResult, error) {
	return a.appService.CloneAccountConfig(req)
}

// GetNetcafeSessionStatus returns the current persisted netcafe temporary session state
func (a *App) GetNetcafeSessionStatus() (*profiles.NetcafeSessionStatus, error) {
	return a.appService.GetNetcafeSessionStatus()
}

// PickNetcafePortablePackage opens a file picker for selecting a portable ZIP package for netcafe mode
func (a *App) PickNetcafePortablePackage() (string, error) {
	return a.appService.PickNetcafePortablePackage()
}

// EnterNetcafeSession captures the host baseline and applies a temporary user configuration
func (a *App) EnterNetcafeSession(req profiles.EnterNetcafeRequest) (*profiles.NetcafeSessionStatus, error) {
	return a.appService.EnterNetcafeSession(req)
}

// ExitNetcafeSession restores the original host baseline and cleans up temporary netcafe traces
func (a *App) ExitNetcafeSession(req profiles.ExitNetcafeRequest) (*profiles.ExitNetcafeResult, error) {
	return a.appService.ExitNetcafeSession(req)
}

// Demo Recording Manager bindings

// ScanDemoFiles scans game/csgo/replays and game/csgo for .dem recordings and .dem.info sidecars
func (a *App) ScanDemoFiles() (*backup.DemoScanReport, error) {
	return a.appService.ScanDemoFiles()
}

// DeleteDemoFiles safely deletes selected .dem recordings and matching .dem.info sidecars
func (a *App) DeleteDemoFiles(relPaths []string) (*backup.DemoDeleteResult, error) {
	return a.appService.DeleteDemoFiles(relPaths)
}

// OpenDemoFolder opens the CS2 replays folder (or game/csgo fallback) in the OS file manager
func (a *App) OpenDemoFolder() error {
	return a.appService.OpenDemoFolder()
}

// WebDAV Incremental Snapshot Sync bindings

// GetWebDAVConfig returns the frontend-safe WebDAV configuration view
func (a *App) GetWebDAVConfig() (*webdav.ConfigView, error) {
	return a.appService.GetWebDAVConfig()
}

// SaveWebDAVConfig validates and persists WebDAV settings with DPAPI password protection
func (a *App) SaveWebDAVConfig(req webdav.SaveConfigRequest) (*webdav.ConfigView, error) {
	return a.appService.SaveWebDAVConfig(req)
}

// TestWebDAVConnection tests connectivity and authentication against the configured WebDAV endpoint
func (a *App) TestWebDAVConnection(req webdav.SaveConfigRequest) (*webdav.ConnectionTestResult, error) {
	return a.appService.TestWebDAVConnection(req)
}

// PreviewWebDAVSync performs a read-only dry-run comparison between local snapshots and remote index.json
func (a *App) PreviewWebDAVSync() (*webdav.SyncPreview, error) {
	return a.appService.PreviewWebDAVSync()
}

// SyncWebDAV executes an incremental snapshot ZIP sync ("push", "pull", or "both")
func (a *App) SyncWebDAV(direction string) (*webdav.SyncResult, error) {
	return a.appService.SyncWebDAV(direction)
}
