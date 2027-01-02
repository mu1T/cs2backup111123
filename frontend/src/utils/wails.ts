import type {
  AppInfo,
  AppSettings,
  ActiveAccountChanges,
  LogEntry,
  LogLevel,
  UserCardInfo,
  SnapshotInfo,
  BackupLaunchOptionsMeta,
  UserRollbackInfo,
  LaunchOptionsSyncResult,
  RestoreResult,
  FileDiffItem,
  DiffResult,
  VideoConfigData,
  VideoPreset,
  LANServerStatus,
  LANPackageInfo,
  DiscoveredDevice,
  RemoteBackupItem,
  DownloadedBackupResult,
  GameCFGFile,
  DisplayMode,
  Crosshair,
  CrosshairState,
  CrosshairSaveResult,
  CrosshairPreset,
  CrosshairCommandPreview,
  ViewmodelConfig,
  ViewmodelLoadResult,
  ViewmodelWriteReport,
  ViewmodelPreset,
  ConfigProfile,
  DoctorReport,
  SemanticDiffReport,
  ManagedKeybindsState,
  ManagedKeybindMutation,
  ManagedKeybindWriteReport,
  ManagedScriptsState,
  ManagedScriptMutation,
  ManagedScriptDeleteRequest,
  ManagedScriptWriteReport,
  ManagedConvarsState,
  ManagedConvarsMutation,
  ManagedConvarsWriteReport,
  DoctorFixReport,
  UpdateCheckResult,
  BackupResiduePreview,
  BackupCleanupResult,
  SnapshotIntegrityReport,
  SwitchLaunchConflict,
  ExternalCFGFileLoadResult,
  ExternalCFGImportPreview,
  ExternalCFGApplyRequest,
  ExternalCFGApplyResult,
  ScenePresetSuggestion,
  SceneProfile,
  SaveSceneRequest,
  ApplySceneRequest,
  ApplySceneResult,
  SmurfCloneRequest,
  SmurfCloneResult,
  NetcafeSessionStatus,
  EnterNetcafeRequest,
  ExitNetcafeRequest,
  ExitNetcafeResult,
  DemoScanReport,
  DemoDeleteResult,
  WebDAVSyncDirection,
  WebDAVConfigView,
  WebDAVSaveConfigRequest,
  WebDAVConnectionTestResult,
  WebDAVSyncPreview,
  WebDAVSyncResult,
} from '../types'
// 生成的绑定层：每个函数就是 App.X 的薄封装。
// 用它而不是直接写 App.X，是为了让调用签名由 Go 侧决定——
// 后端改了参数或方法名，这里会编译失败，而不是运行时静默返回 undefined。
import * as App from '../../wailsjs/go/main/App'
import { WindowFullscreen, WindowUnfullscreen } from '../../wailsjs/runtime/runtime'
import type {
  cfgimport as WireCfgImport,
  crosshair as WireCrosshair,
  profiles as WireProfiles,
  settings as WireSettings,
  vcfg as WireVCFG,
  viewmodel as WireViewmodel,
  webdav as WireWebDAV,
} from '../../wailsjs/go/models'

/**
 * 生成绑定与前端类型之间有两处固有摩擦，都在这一层一次性断言掉：
 *
 * 1. 生成的模型是 **class**（带 `convertValues()` 辅助方法），前端传的是普通
 *    对象字面量——参数位置传不进去；
 * 2. 生成的结构体字段是 `string`，前端有意收窄成字面量联合（如 `LogLevel`）
 *    ——返回位置对不上。
 *
 * 这两处都是编译期断言，运行时是恒等函数，不改变任何行为。
 * 之所以保留前端的窄类型：`LogLevel` / `FileDiffItem.status` 这些联合类型让
 * 分支收窄和穷尽检查成为可能，放宽成 `string` 会把保障换掉。
 */
const wire = <T>(v: unknown): T => v as T

/** 把前端的 Crosshair（普通对象）喂给 Go 侧参数（生成的 class）。 */
const crosshairArg = (ch: Crosshair) => wire<WireCrosshair.Crosshair>(ch)

/** 把前端的 ViewmodelConfig（普通对象）喂给 Go 侧参数（生成的 class）。 */
const viewmodelArg = (vm: ViewmodelConfig) => wire<WireViewmodel.Viewmodel>(vm)

/** 把前端的 ManagedKeybindMutation（普通对象）喂给 Go 侧参数（生成的 class）。 */
const keybindMutationArg = (req: ManagedKeybindMutation) => wire<WireVCFG.ManagedKeybindMutation>(req)

/** 把前端的 ManagedScriptMutation / DeleteRequest（普通对象）喂给 Go 侧参数。 */
const scriptMutationArg = (req: ManagedScriptMutation) => wire<WireVCFG.ManagedScriptMutation>(req)
const scriptDeleteArg = (req: ManagedScriptDeleteRequest) => wire<WireVCFG.ManagedScriptDeleteRequest>(req)
const convarsMutationArg = (req: ManagedConvarsMutation) => wire<WireVCFG.ManagedConvarsMutation>(req)
const cfgImportApplyArg = (req: ExternalCFGApplyRequest) => wire<WireCfgImport.ApplyRequest>(req)
const saveSceneArg = (req: SaveSceneRequest) => wire<WireProfiles.SaveSceneRequest>(req)
const applySceneArg = (req: ApplySceneRequest) => wire<WireProfiles.ApplySceneRequest>(req)
const smurfCloneArg = (req: SmurfCloneRequest) => wire<WireProfiles.SmurfCloneRequest>(req)
const enterNetcafeArg = (req: EnterNetcafeRequest) => wire<WireProfiles.EnterNetcafeRequest>(req)
const exitNetcafeArg = (req: ExitNetcafeRequest) => wire<WireProfiles.ExitNetcafeRequest>(req)
const webdavSaveConfigArg = (req: WebDAVSaveConfigRequest) => wire<WireWebDAV.SaveConfigRequest>(req)

/**
 * Lazily loads browser-preview mock state & fallback handlers on demand so
 * desktop Wails builds keep `wailsMock` + `../mocks/data` out of the main chunk.
 */
let wailsMockPromise: Promise<typeof import('./wailsMock')> | null = null
const loadWailsMock = (): Promise<typeof import('./wailsMock')> => {
  if (!wailsMockPromise) {
    wailsMockPromise = import('./wailsMock')
  }
  return wailsMockPromise
}

function normalizeConfigRelPath(relPath: string): string {
  return relPath.replace(/\\/g, '/').replace(/^(730\/)?local\/cfg\//, '').replace(/^(game\/)?csgo\/cfg\//, '')
}

/**
 * Checks whether the application is running inside the Wails desktop environment.
 */
export const isWailsAvailable = (): boolean => {
  return typeof window !== 'undefined' && typeof window.runtime !== 'undefined' && typeof window.go?.main?.App !== 'undefined'
}

export const isWailsRuntime = isWailsAvailable

/**
 * Retrieves application metadata from the Go backend, or falls back to defaults.
 */
export const getAppInfo = async (): Promise<AppInfo> => {
  if (window.go?.main?.App?.GetAppInfo) {
    try {
      return await App.GetAppInfo()
    } catch (e) {
      console.warn('Failed to fetch AppInfo from Wails backend:', e)
    }
  }
  return (await loadWailsMock()).mockGetAppInfo()
}

/**
 * Fetches recent logs buffered in memory from the Go backend.
 */
export const getLogs = async (): Promise<LogEntry[]> => fetchLogs()
export const clearLogs = async (): Promise<void> => clearSystemLogs()
export const fetchLogs = async (): Promise<LogEntry[]> => {
  if (window.go?.main?.App?.GetLogs) {
    try {
      return wire<LogEntry[]>(await App.GetLogs())
    } catch (e) {
      console.warn('Failed to fetch logs from Wails backend:', e)
    }
  }
  return (await loadWailsMock()).mockGetLogs()
}

/**
 * Clears the system log buffer in the Go backend.
 */
export const clearSystemLogs = async (): Promise<void> => {
  if (window.go?.main?.App?.ClearLogs) {
    try {
      await App.ClearLogs()
    } catch (e) {
      console.warn('Failed to clear logs via Wails backend:', e)
    }
  }
}

/**
 * Emits a log entry to the backend log buffer and triggers real-time broadcast.
 */
export const emitSystemLog = async (level: LogLevel, message: string): Promise<LogEntry | null> => {
  if (window.go?.main?.App?.EmitLog) {
    try {
      return wire<LogEntry>(await App.EmitLog(level, message))
    } catch (e) {
      console.warn('Failed to emit log to Wails backend:', e)
    }
  }
  return null
}

/**
 * Subscribes to real-time "log" events pushed by the Go backend.
 */
export const subscribeToLogs = (callback: (entry: LogEntry) => void): (() => void) => {
  if (window.runtime?.EventsOn) {
    return window.runtime.EventsOn('log', (entry: LogEntry) => {
      callback(entry)
    })
  }
  return () => {}
}

/**
 * Subscribes to real-time events emitted from Go.
 */
export const onWailsEvent = (eventName: string, callback: (...args: any[]) => void): (() => void) => {
  if (window.runtime?.EventsOn) {
    return window.runtime.EventsOn(eventName, callback)
  }
  return () => {}
}

/**
 * 订阅「某个账号的昵称 / 头像已在后台更新」事件。
 *
 * 后台抓取是异步的，不订阅的话用户得重开面板才看得到新名字。
 */
export const subscribeToUserUpdates = (callback: () => void): (() => void) => {
  if (window.runtime?.EventsOn) {
    return window.runtime.EventsOn('steam:users-updated', () => callback())
  }
  return () => {}
}

/**
 * Retrieves the currently saved Steam directory path.
 */
export const getSteamPath = async (): Promise<string> => {
  if (window.go?.main?.App?.GetSteamPath) {
    try {
      return await App.GetSteamPath()
    } catch (e) {
      console.warn('Failed to get Steam path:', e)
    }
  }
  return (await loadWailsMock()).mockGetSteamPath()
}

/**
 * Updates and saves the Steam directory path.
 */
export const setSteamPath = async (path: string): Promise<void> => {
  if (window.go?.main?.App?.SetSteamPath) {
    return await App.SetSteamPath(path)
  }
  ;(await loadWailsMock()).mockSetSteamPath(path)
}

/**
 * Triggers backend auto-detection for the Steam path.
 */
export const detectSteamPath = async (): Promise<string> => {
  if (window.go?.main?.App?.DetectSteamPath) {
    return await App.DetectSteamPath()
  }
  return (await loadWailsMock()).mockDetectSteamPath()
}

/**
 * Prompts user for Steam directory via native dialog.
 */
export const selectSteamDirectory = async (): Promise<string> => {
  if (window.go?.main?.App?.SelectSteamDirectory) {
    return await App.SelectSteamDirectory()
  }
  return (await loadWailsMock()).mockSelectSteamDirectory()
}

/**
 * Fetches all local Steam users discovered in loginusers.vdf / userdata.
 */
export const getUsers = async (): Promise<UserCardInfo[]> => {
  if (window.go?.main?.App?.GetUsers) {
    try {
      return await App.GetUsers()
    } catch (e) {
      console.warn('Failed to fetch Steam users from Wails backend:', e)
    }
  }
  return (await loadWailsMock()).mockGetUsers()
}

/**
 * Labels for downloaded remote backup archives (not Steam accounts).
 */
export const getRemoteBackups = async (): Promise<UserCardInfo[]> => {
  const api = window.go?.main?.App
  if (api?.GetRemoteBackups) {
    try {
      return await App.GetRemoteBackups()
    } catch {
      return []
    }
  }
  return (await loadWailsMock()).mockGetRemoteBackups()
}

/**
 * Deletes a downloaded or imported remote_* backup directory.
 */
export const deleteRemoteBackup = async (remoteID: string): Promise<void> => {
  if (window.go?.main?.App?.DeleteRemoteBackup) {
    await App.DeleteRemoteBackup(remoteID)
    return
  }
  ;(await loadWailsMock()).mockDeleteRemoteBackup(remoteID)
}

/**
 * Persists a user's custom note.
 */
export const saveUserNote = async (accountID: string, note: string): Promise<void> => {
  if (window.go?.main?.App?.SaveUserNote) {
    return await App.SaveUserNote(accountID, note)
  }
  ;(await loadWailsMock()).mockSaveUserNote(accountID, note)
}

/**
 * Normalizes and persists custom tags for an account ID.
 */
export const saveUserTags = async (accountID: string, tags: string[]): Promise<string[]> => {
  if (window.go?.main?.App?.SaveUserTags) {
    return await App.SaveUserTags(accountID, tags)
  }
  return (await loadWailsMock()).mockSaveUserTags(accountID, tags)
}

/**
 * Resolves a username for an account ID.
 */
export const resolveUserName = async (accountID: string): Promise<string> => {
  if (window.go?.main?.App?.ResolveUserName) {
    return await App.ResolveUserName(accountID)
  }
  return accountID
}

/**
 * Retrieves the currently saved backup repository path.
 */
export const getBackupPath = async (): Promise<string> => {
  if (window.go?.main?.App?.GetBackupPath) {
    try {
      return await App.GetBackupPath()
    } catch (e) {
      console.warn('Failed to get backup path:', e)
    }
  }
  return (await loadWailsMock()).mockGetBackupPath()
}

/**
 * Updates and saves the backup repository path.
 */
export const setBackupPath = async (path: string): Promise<void> => {
  if (window.go?.main?.App?.SetBackupPath) {
    return await App.SetBackupPath(path)
  }
  ;(await loadWailsMock()).mockSetBackupPath(path)
}

/**
 * Prompts user for backup directory via native dialog.
 */
export const selectBackupDirectory = async (): Promise<string> => {
  if (window.go?.main?.App?.SelectBackupDirectory) {
    return await App.SelectBackupDirectory()
  }
  return (await loadWailsMock()).mockSelectBackupDirectory()
}

/**
 * Opens a directory or file in Windows Explorer.
 */
export const openPathInExplorer = async (path: string): Promise<void> => {
  if (window.go?.main?.App?.OpenPathInExplorer) {
    return await App.OpenPathInExplorer(path)
  }
  ;(await loadWailsMock()).mockOpenPathInExplorer(path)
}

/**
 * Returns detected CS2 game CFG path.
 */
export const getCS2CFGPath = async (): Promise<string> => {
  if (window.go?.main?.App?.GetCS2CFGPath) {
    return await App.GetCS2CFGPath()
  }
  return (await loadWailsMock()).mockGetCS2CFGPath()
}

/**
 * 手动指定的 CS2 配置目录（game/csgo/cfg）。空串表示交给自动探测。
 */
export const getCS2Path = async (): Promise<string> => {
  if (window.go?.main?.App?.GetCS2Path) {
    return await App.GetCS2Path()
  }
  return (await loadWailsMock()).mockGetCS2Path()
}

/**
 * 设置 CS2 配置目录。后端会把任意层级归一成 game/csgo/cfg；传空串恢复自动探测。
 */
export const setCS2Path = async (path: string): Promise<void> => {
  if (window.go?.main?.App?.SetCS2Path) {
    await App.SetCS2Path(path)
    return
  }
  ;(await loadWailsMock()).mockSetCS2Path(path)
}

/**
 * 打开目录选择器挑选 CS2 安装目录，返回归一化后的 cfg 目录。
 */
export const selectCS2Directory = async (): Promise<string> => {
  if (window.go?.main?.App?.SelectCS2Directory) {
    return await App.SelectCS2Directory()
  }
  return ''
}

export const backupUser = async (accountID: string): Promise<void> => {
  if (window.go?.main?.App?.BackupUser) {
    return await App.BackupUser(accountID)
  }
  ;(await loadWailsMock()).mockBackupUser(accountID)
}

export const checkActiveAccountChanges = async (): Promise<ActiveAccountChanges> => {
  if (window.go?.main?.App?.CheckActiveAccountChanges) {
    return await App.CheckActiveAccountChanges()
  }
  return (await loadWailsMock()).mockCheckActiveAccountChanges()
}

export const getAppSettings = async (): Promise<AppSettings> => {
  if (window.go?.main?.App?.GetAppSettings) {
    return await App.GetAppSettings()
  }
  return (await loadWailsMock()).mockGetAppSettings()
}

export const saveAppSettings = async (cfg: AppSettings): Promise<void> => {
  if (window.go?.main?.App?.SaveAppSettings) {
    return await App.SaveAppSettings(wire<WireSettings.AppSettings>(cfg))
  }
  ;(await loadWailsMock()).mockSaveAppSettings(cfg)
}

/**
 * Restores userdata for the given target account ID.
 */
export const restoreUser = async (targetAccountID: string, sourceAccountID?: string): Promise<RestoreResult> => {
  if (window.go?.main?.App?.RestoreUser) {
    return wire<RestoreResult>(await App.RestoreUser(targetAccountID, sourceAccountID || targetAccountID))
  }
  return (await loadWailsMock()).mockRestoreVersionSelective([])
}

/**
 * Selectively restores specified categories of userdata for the given target account ID.
 */
export const restoreUserSelective = async (
  targetAccountID: string,
  sourceAccountID: string,
  categories: string[]
): Promise<RestoreResult> => {
  if (window.go?.main?.App?.RestoreUserSelective) {
    return wire<RestoreResult>(
      await App.RestoreUserSelective(targetAccountID, sourceAccountID || targetAccountID, categories)
    )
  }
  return (await loadWailsMock()).mockRestoreVersionSelective(categories)
}

/**
 * Backs up CS2 game config files.
 */
export const backupGameCFG = async (mode: string, selectedFiles: string[] = []): Promise<number> => {
  if (window.go?.main?.App?.BackupGameCFG) {
    return await App.BackupGameCFG(mode, selectedFiles)
  }
  return (await loadWailsMock()).mockBackupGameCFG(mode, selectedFiles)
}

/** 通用 CFG 的历史版本，最新的在前。 */
export const listGameCFGVersions = async (): Promise<string[]> => {
  if (window.go?.main?.App?.ListGameCFGVersions) {
    return await App.ListGameCFGVersions()
  }
  return []
}

/**
 * 把通用 CFG 还原到指定历史版本。
 *
 * 与 restoreGameCFG 的区别：那个只认「最新备份」，这个能回到任意一版。
 */
export const restoreGameCFGVersion = async (versionID: string): Promise<number> => {
  if (window.go?.main?.App?.RestoreGameCFGVersion) {
    return await App.RestoreGameCFGVersion(versionID)
  }
  return 0
}

export const restoreGameCFG = async (): Promise<number> => {
  if (window.go?.main?.App?.RestoreGameCFG) {
    return await App.RestoreGameCFG()
  }
  return 5
}

/**
 * Opens file picker dialog for CFG files.
 */
export const selectCFGFiles = async (): Promise<string[]> => {
  if (window.go?.main?.App?.SelectCFGFiles) {
    return await App.SelectCFGFiles()
  }
  return (await loadWailsMock()).mockSelectCFGFiles()
}

/**
 * Scans game/csgo/cfg and returns every backup-able file with its origin classification.
 */
export const getGameCFGFiles = async (): Promise<GameCFGFile[]> => {
  const api = window.go?.main?.App
  if (api?.ListGameCFGFiles) {
    return await api.ListGameCFGFiles()
  }
  // 桌面端存在后端却没有该接口：说明客户端版本过旧，直接报错而不是回退到假数据
  if (api) {
    throw new Error('当前客户端不支持 CFG 目录扫描，请重新构建后运行')
  }
  // 浏览器 / 开发态：样例 + 本次会话里新建出来的文件
  return (await loadWailsMock()).mockGetGameCFGFiles()
}

/**
 * Scans userdata/<accountID>/730/local/cfg for the config editor.
 */
export const getUserCFGFiles = async (accountID: string): Promise<GameCFGFile[]> => {
  const api = window.go?.main?.App
  if (api?.ListUserCFGFiles) {
    return await api.ListUserCFGFiles(accountID)
  }
  if (api) {
    throw new Error('当前客户端不支持账号配置目录扫描，请重新构建后运行')
  }
  return (await loadWailsMock()).mockGetUserCFGFiles(accountID)
}

/**
 * Retrieves the list of accounts with existing backups.
 */
export const getBackedUpAccounts = async (): Promise<string[]> => {
  if (window.go?.main?.App?.GetBackedUpAccounts) {
    try {
      return await App.GetBackedUpAccounts()
    } catch (e) {
      console.warn('Failed to get backed up accounts:', e)
    }
  }
  return (await loadWailsMock()).mockGetBackedUpAccounts()
}

/**
 * Snapshot & Diff API
 */

export const getSnapshots = async (accountID: string): Promise<SnapshotInfo[]> => {
  if (window.go?.main?.App?.GetSnapshots) {
    try {
      return await App.GetSnapshots(accountID)
    } catch (e) {
      console.warn('Failed to get snapshots:', e)
      throw e
    }
  }
  return (await loadWailsMock()).mockGetSnapshots(accountID)
}

export const createSnapshot = async (accountID: string, note: string): Promise<SnapshotInfo> => {
  if (window.go?.main?.App?.CreateSnapshot) {
    return await App.CreateSnapshot(accountID, note)
  }
  return (await loadWailsMock()).mockCreateSnapshot(accountID, note)
}

export const restoreSnapshot = async (accountID: string, snapshotID: string): Promise<RestoreResult> => {
  if (window.go?.main?.App?.RestoreSnapshot) {
    return wire<RestoreResult>(await App.RestoreSnapshot(accountID, snapshotID))
  }
  return (await loadWailsMock()).mockRestoreVersionSelective([])
}

export const deleteSnapshot = async (accountID: string, snapshotID: string): Promise<void> => {
  if (window.go?.main?.App?.DeleteSnapshot) {
    return await App.DeleteSnapshot(accountID, snapshotID)
  }
  ;(await loadWailsMock()).mockDeleteSnapshot(accountID, snapshotID)
}

export const updateSnapshotNote = async (accountID: string, snapshotID: string, note: string): Promise<SnapshotInfo> => {
  if (window.go?.main?.App?.UpdateSnapshotNote) {
    return await App.UpdateSnapshotNote(accountID, snapshotID, note)
  }
  return (await loadWailsMock()).mockUpdateSnapshotNote(accountID, snapshotID, note)
}

export const toggleSnapshotPin = async (accountID: string, snapshotID: string): Promise<SnapshotInfo> => {
  if (window.go?.main?.App?.ToggleSnapshotPin) {
    return await App.ToggleSnapshotPin(accountID, snapshotID)
  }
  return (await loadWailsMock()).mockToggleSnapshotPin(accountID, snapshotID)
}

export const compareSnapshots = async (
  accountID: string,
  baseSnapshotID: string,
  targetSnapshotID: string
): Promise<FileDiffItem[]> => {
  if (window.go?.main?.App?.CompareSnapshots) {
    return wire<FileDiffItem[]>(await App.CompareSnapshots(accountID, baseSnapshotID, targetSnapshotID))
  }
  return compareSnapshot(accountID, targetSnapshotID)
}

export const compareSnapshot = async (accountID: string, snapshotID: string): Promise<FileDiffItem[]> => {
  if (window.go?.main?.App?.CompareSnapshot) {
    return wire<FileDiffItem[]>(await App.CompareSnapshot(accountID, snapshotID))
  }
  return (await loadWailsMock()).mockCompareSnapshot()
}

export const getTextDiff = async (textA: string, textB: string): Promise<DiffResult> => {
  if (window.go?.main?.App?.GetTextDiff) {
    return wire<DiffResult>(await App.GetTextDiff(textA, textB))
  }
  return (await loadWailsMock()).mockComputeTextDiff()
}

export const isSteamRunning = async (): Promise<boolean> => {
  if (window.go?.main?.App?.IsSteamRunning) {
    return await App.IsSteamRunning()
  }
  return (await loadWailsMock()).mockIsSteamRunning()
}

export const isCS2Running = async (): Promise<boolean> => {
  if (window.go?.main?.App?.IsCS2Running) {
    return await App.IsCS2Running()
  }
  return (await loadWailsMock()).mockIsCS2Running()
}

export const shutdownSteam = async (): Promise<void> => {
  if (window.go?.main?.App?.ShutdownSteam) {
    await App.ShutdownSteam()
    return
  }
  ;(await loadWailsMock()).mockShutdownSteam()
}

export const startSteam = async (launchGame: boolean = false): Promise<void> => {
  if (window.go?.main?.App?.StartSteam) {
    await App.StartSteam(!!launchGame)
    return
  }
  ;(await loadWailsMock()).mockStartSteam()
}

export const startCS2Game = async (): Promise<void> => {
  if (window.go?.main?.App?.StartCS2Game) {
    await App.StartCS2Game()
    return
  }
  return startSteam(true)
}

export const switchSteamAccount = async (accountName: string): Promise<void> => {
  if (window.go?.main?.App?.SwitchSteamAccount) {
    await App.SwitchSteamAccount(accountName)
    return
  }
  ;(await loadWailsMock()).mockSwitchSteamAccount()
}

export const switchSteamAccountWithOptions = async (
  accountName: string,
  launchCS2: boolean,
  serverMode: string,
): Promise<void> => {
  if (window.go?.main?.App?.SwitchSteamAccountWithOptions) {
    await App.SwitchSteamAccountWithOptions(accountName, launchCS2, serverMode)
    return
  }
  ;(await loadWailsMock()).mockSwitchSteamAccount()
}

export const getLaunchOptions = async (accountID: string): Promise<string> => {
  if (window.go?.main?.App?.GetLaunchOptions) {
    return await App.GetLaunchOptions(accountID)
  }
  return (await loadWailsMock()).mockGetLaunchOptions(accountID)
}

export const setLaunchOptions = async (accountID: string, options: string): Promise<void> => {
  if (window.go?.main?.App?.SetLaunchOptions) {
    await App.SetLaunchOptions(accountID, options)
    return
  }
  ;(await loadWailsMock()).mockSetLaunchOptions(accountID, options)
}

export const syncLaunchOptions = async (
  accountIDs: string[],
  options: string
): Promise<LaunchOptionsSyncResult> => {
  if (window.go?.main?.App?.SyncLaunchOptions) {
    return wire<LaunchOptionsSyncResult>(await App.SyncLaunchOptions(accountIDs, options))
  }
  return (await loadWailsMock()).mockSyncLaunchOptions(accountIDs, options)
}

// Video Settings and Presets

export const getVideoSettings = async (accountID: string): Promise<VideoConfigData> => {
  if (window.go?.main?.App?.GetVideoSettings) {
    return await App.GetVideoSettings(accountID)
  }
  return (await loadWailsMock()).mockGetVideoSettings(accountID)
}

export const saveVideoSettings = async (
  accountID: string,
  settings: Record<string, string>,
  readOnly: boolean
): Promise<void> => {
  if (window.go?.main?.App?.SaveVideoSettings) {
    await App.SaveVideoSettings(accountID, settings, readOnly)
    return
  }
  ;(await loadWailsMock()).mockSaveVideoSettings(accountID, settings, readOnly)
}

/**
 * Enumerates display modes supported by the primary monitor (Windows).
 */
export const getDisplayModes = async (): Promise<DisplayMode[]> => {
  const api = window.go?.main?.App
  if (api?.GetDisplayModes) {
    try {
      return await api.GetDisplayModes()
    } catch {
      return []
    }
  }
  return (await loadWailsMock()).mockGetDisplayModes()
}

export const selectVideoConfigFile = async (): Promise<string> => {
  if (window.go?.main?.App?.SelectVideoConfigFile) {
    return await App.SelectVideoConfigFile()
  }
  return (await loadWailsMock()).mockSelectVideoConfigFile()
}

export const importVideoPreset = async (
  filePath: string,
  name: string,
  setAsDefault: boolean
): Promise<VideoPreset> => {
  if (window.go?.main?.App?.ImportVideoPreset) {
    return await App.ImportVideoPreset(filePath, name, setAsDefault)
  }
  return (await loadWailsMock()).mockImportVideoPreset(name, setAsDefault)
}

export const saveAsVideoPreset = async (
  accountID: string,
  name: string,
  setAsDefault: boolean
): Promise<VideoPreset> => {
  if (window.go?.main?.App?.SaveAsVideoPreset) {
    return await App.SaveAsVideoPreset(accountID, name, setAsDefault)
  }
  return (await loadWailsMock()).mockSaveAsVideoPreset(accountID, name, setAsDefault)
}

export const getVideoPresets = async (): Promise<VideoPreset[]> => {
  if (window.go?.main?.App?.GetVideoPresets) {
    return await App.GetVideoPresets()
  }
  return (await loadWailsMock()).mockGetVideoPresets()
}

export const setDefaultVideoPreset = async (presetID: string): Promise<void> => {
  if (window.go?.main?.App?.SetDefaultVideoPreset) {
    await App.SetDefaultVideoPreset(presetID)
    return
  }
  ;(await loadWailsMock()).mockSetDefaultVideoPreset(presetID)
}

export const deleteVideoPreset = async (presetID: string): Promise<void> => {
  if (window.go?.main?.App?.DeleteVideoPreset) {
    await App.DeleteVideoPreset(presetID)
    return
  }
  ;(await loadWailsMock()).mockDeleteVideoPreset(presetID)
}

export const applyVideoPreset = async (
  accountID: string,
  presetID: string,
  setReadOnly: boolean
): Promise<void> => {
  if (window.go?.main?.App?.ApplyVideoPreset) {
    await App.ApplyVideoPreset(accountID, presetID, setReadOnly)
    return
  }
  ;(await loadWailsMock()).mockApplyVideoPreset(accountID, presetID, setReadOnly)
}

export const applyDefaultVideoPreset = async (
  accountID: string,
  setReadOnly: boolean
): Promise<void> => {
  if (window.go?.main?.App?.ApplyDefaultVideoPreset) {
    await App.ApplyDefaultVideoPreset(accountID, setReadOnly)
    return
  }
  ;(await loadWailsMock()).mockApplyDefaultVideoPreset(accountID, setReadOnly)
}

// LAN Sharing bindings

export const startLANServer = async (port: number, name: string): Promise<void> => {
  if (window.go?.main?.App?.StartLANServer) {
    await App.StartLANServer(port, name)
    return
  }
  ;(await loadWailsMock()).mockStartLANServer(port, name)
}

/**
 * 指定局域网共享只在哪张网卡的地址上提供服务。传空串表示全部网卡。
 *
 * 重启共享服务后才生效——监听地址是在启动时绑定的。
 */
export const setLANBindAddress = async (addr: string): Promise<void> => {
  if (window.go?.main?.App?.SetLANBindAddress) {
    await App.SetLANBindAddress(addr)
    return
  }
  ;(await loadWailsMock()).mockSetLANBindAddress(addr)
}

/**
 * 设置局域网共享的出站限速（bytes/sec）。传 0 表示不限。
 *
 * 限速挂在服务端写出层，所以对桌面端和浏览器端同时生效。
 */
export const setLANRateLimit = async (bytesPerSec: number): Promise<void> => {
  if (window.go?.main?.App?.SetLANRateLimit) {
    await App.SetLANRateLimit(bytesPerSec)
    return
  }
  ;(await loadWailsMock()).mockSetLANRateLimit(bytesPerSec)
}

/**
 * 把账号还原到指定历史版本。
 *
 * 与 restoreUser 的区别：那个只认「最新备份」镜像，这个能回到任意一个版本，
 * 并且还原前会自动留一个「还原前自动留底」的版本。
 */
export const restoreVersion = async (accountID: string, versionID: string): Promise<RestoreResult> => {
  if (window.go?.main?.App?.RestoreVersion) {
    return wire<RestoreResult>(await App.RestoreVersion(accountID, versionID))
  }
  return (await loadWailsMock()).mockRestoreVersionSelective([])
}

/**
 * 把账号按所选分类选择性还原到指定历史版本（快照），还原前自动留底。
 */
export const restoreVersionSelective = async (
  accountID: string,
  snapshotID: string,
  categories: string[]
): Promise<RestoreResult> => {
  if (window.go?.main?.App?.RestoreVersionSelective) {
    return wire<RestoreResult>(await App.RestoreVersionSelective(accountID, snapshotID, categories))
  }
  return (await loadWailsMock()).mockRestoreVersionSelective(categories)
}

/** 收敛时会删掉哪些历史版本——只查不删，给确认框用。 */
export const previewBackupPrune = async (accountID: string): Promise<string[]> => {
  if (window.go?.main?.App?.PreviewBackupPrune) {
    return await App.PreviewBackupPrune(accountID)
  }
  return []
}

/** 按当前上限收敛历史版本，返回被删的 ID。 */
export const applyBackupPrune = async (accountID: string): Promise<string[]> => {
  if (window.go?.main?.App?.ApplyBackupPrune) {
    return await App.ApplyBackupPrune(accountID)
  }
  return []
}

export const getBackupRetention = async (): Promise<number> => {
  if (window.go?.main?.App?.GetBackupRetention) {
    return await App.GetBackupRetention()
  }
  return 10
}

/**
 * 设置历史版本保留上限，0 表示不清理。
 *
 * 只影响之后的备份：改小不会立刻删掉现有历史，等下一次备份时才收敛。
 */
export const setBackupRetention = async (n: number): Promise<void> => {
  if (window.go?.main?.App?.SetBackupRetention) {
    await App.SetBackupRetention(n)
  }
}

export const stopLANServer = async (): Promise<void> => {
  if (window.go?.main?.App?.StopLANServer) {
    await App.StopLANServer()
    return
  }
  ;(await loadWailsMock()).mockStopLANServer()
}

export const getLANServerStatus = async (): Promise<LANServerStatus> => {
  if (window.go?.main?.App?.GetLANServerStatus) {
    return await App.GetLANServerStatus()
  }
  return (await loadWailsMock()).mockGetLANServerStatus()
}

export const toggleLANPin = async (enabled: boolean): Promise<void> => {
  if (window.go?.main?.App?.ToggleLANPin) {
    await App.ToggleLANPin(enabled)
    return
  }
  ;(await loadWailsMock()).mockToggleLANPin(enabled)
}

export const regenerateLANPin = async (): Promise<string> => {
  if (window.go?.main?.App?.RegenerateLANPin) {
    return await App.RegenerateLANPin()
  }
  return (await loadWailsMock()).mockRegenerateLANPin()
}

export const setLANSharedBackups = async (accountIDs: string[], zipPaths: string[]): Promise<void> => {
  if (window.go?.main?.App?.SetLANSharedBackups) {
    await App.SetLANSharedBackups(accountIDs, zipPaths)
    return
  }
  ;(await loadWailsMock()).mockSetLANSharedBackups(accountIDs, zipPaths)
}

export const createLANPackage = async (
  accountID: string,
  name: string,
  includeCfg: boolean,
  includeUserdata: boolean
): Promise<string> => {
  if (window.go?.main?.App?.CreateLANPackage) {
    return await App.CreateLANPackage(accountID, name, includeCfg, includeUserdata)
  }
  return (await loadWailsMock()).mockCreateLANPackage(accountID, name)
}

export const getLANPackages = async (): Promise<LANPackageInfo[]> => {
  if (window.go?.main?.App?.GetLANPackages) {
    return await App.GetLANPackages()
  }
  return (await loadWailsMock()).mockGetLANPackages()
}

/**
 * Exports a validated offline portable ZIP package to a user-selected path.
 * Returns "" if the user cancels the save dialog.
 */
export const exportPortablePackage = async (
  accountID: string,
  name: string,
  includeCfg: boolean,
  includeUserdata: boolean
): Promise<string> => {
  if (window.go?.main?.App?.ExportPortablePackage) {
    return await App.ExportPortablePackage(accountID, name, includeCfg, includeUserdata)
  }
  return (await loadWailsMock()).mockExportPortablePackage(accountID, name, includeCfg, includeUserdata)
}

/**
 * Prompts the user for a portable ZIP package, validates SHA-256, and unpacks it to userdata_backup/remote_<ts>.
 * Returns null if the user cancels the file picker dialog.
 */
export const importPortablePackage = async (): Promise<DownloadedBackupResult | null> => {
  if (window.go?.main?.App?.ImportPortablePackage) {
    const res = await App.ImportPortablePackage()
    return res ?? null
  }
  return (await loadWailsMock()).mockImportPortablePackage()
}

/**
 * Deletes a ZIP package strictly inside <backupPath>/lan_packages/*.zip.
 */
export const deleteLANPackage = async (zipPath: string): Promise<void> => {
  if (window.go?.main?.App?.DeleteLANPackage) {
    await App.DeleteLANPackage(zipPath)
    return
  }
  ;(await loadWailsMock()).mockDeleteLANPackage(zipPath)
}

/**
 * UDP Discovery & Remote Backup Sync API
 */

export const startDiscovery = async (): Promise<void> => {
  if (window.go?.main?.App?.StartDiscovery) {
    return await App.StartDiscovery()
  }
}

export const stopDiscovery = async (): Promise<void> => {
  if (window.go?.main?.App?.StopDiscovery) {
    return await App.StopDiscovery()
  }
}

export const getDiscoveredDevices = async (): Promise<DiscoveredDevice[]> => {
  if (window.go?.main?.App?.GetDiscoveredDevices) {
    return await App.GetDiscoveredDevices()
  }
  return (await loadWailsMock()).mockGetDiscoveredDevices()
}

export const addManualDevice = async (ip: string, port: number): Promise<void> => {
  if (window.go?.main?.App?.AddManualDevice) {
    return await App.AddManualDevice(ip, port)
  }
  ;(await loadWailsMock()).mockAddManualDevice(ip, port)
}

export const removeManualDevice = async (ip: string, port: number): Promise<void> => {
  if (window.go?.main?.App?.RemoveManualDevice) {
    await App.RemoveManualDevice(ip, port)
    return
  }
  ;(await loadWailsMock()).mockRemoveManualDevice(ip, port)
}

export const connectRemoteDevice = async (ip: string, port: number, pin: string): Promise<RemoteBackupItem[]> => {
  if (window.go?.main?.App?.ConnectRemoteDevice) {
    return await App.ConnectRemoteDevice(ip, port, pin)
  }
  return (await loadWailsMock()).mockConnectRemoteDevice(pin)
}

export const downloadRemoteBackup = async (
  ip: string,
  port: number,
  pin: string,
  backupID: string
): Promise<DownloadedBackupResult> => {
  if (window.go?.main?.App?.DownloadRemoteBackup) {
    return await App.DownloadRemoteBackup(ip, port, pin, backupID)
  }
  return (await loadWailsMock()).mockDownloadRemoteBackup(ip)
}

// In-App Config Text Editor bindings

export const readConfigFile = async (accountId: string, relPath: string): Promise<string> => {
  const cleanRel = normalizeConfigRelPath(relPath)
  if (window.go?.main?.App?.ReadConfigFile) {
    return await App.ReadConfigFile(accountId, cleanRel)
  }
  return (await loadWailsMock()).mockReadConfigFile(accountId, cleanRel)
}

/**
 * 新建一个空的 cfg 文件，返回最终文件名（后端会补 .cfg 后缀）。
 *
 * 与保存的区别：这个**只能新建**，同名已存在会抛错。别拿 saveConfigFileText
 * 来实现「新建」——那是覆盖写，用户输个 autoexec 就把原配置清空了。
 */
export const createConfigFile = async (accountId: string, name: string): Promise<string> => {
  const cleanName = name.trim()
  if (window.go?.main?.App?.CreateConfigFile) {
    return await App.CreateConfigFile(accountId, cleanName)
  }
  return (await loadWailsMock()).mockCreateConfigFile(accountId, cleanName)
}

export const getConfigFileReadOnly = async (accountId: string, relPath: string): Promise<boolean> => {
  const cleanRel = normalizeConfigRelPath(relPath)
  if (window.go?.main?.App?.GetConfigFileReadOnly) {
    return await App.GetConfigFileReadOnly(accountId, cleanRel)
  }
  return (await loadWailsMock()).mockGetConfigFileReadOnly(accountId, cleanRel)
}

export const saveConfigFileText = async (
  accountId: string,
  relPath: string,
  content: string,
  restoreReadOnly = false
): Promise<void> => {
  const cleanRel = normalizeConfigRelPath(relPath)
  if (window.go?.main?.App?.SaveConfigFileText) {
    await App.SaveConfigFileText(accountId, cleanRel, content, !!restoreReadOnly)
    return
  }
  ;(await loadWailsMock()).mockSaveConfigFileText(accountId, cleanRel, content, restoreReadOnly)
}

/**
 * Rollback & Restore Reversion APIs
 */
export const getBackedUpLaunchOptions = async (): Promise<BackupLaunchOptionsMeta[]> => {
  if (window.go?.main?.App?.GetBackedUpLaunchOptions) {
    try {
      return await App.GetBackedUpLaunchOptions()
    } catch {
      return []
    }
  }
  return (await loadWailsMock()).mockGetBackedUpLaunchOptions()
}

export const getUserRollbackInfo = async (accountId: string): Promise<UserRollbackInfo> => {
  if (window.go?.main?.App?.GetUserRollbackInfo) {
    try {
      return await App.GetUserRollbackInfo(accountId)
    } catch {
      return {
        has_rollback: false,
        has_files_rollback: false,
        has_launch_options: false,
        previous_launch_options: '',
      }
    }
  }
  return (await loadWailsMock()).mockGetUserRollbackInfo(accountId)
}

export const hasUserRollback = async (accountId: string): Promise<boolean> => {
  if (window.go?.main?.App?.HasUserRollback) {
    try {
      return await App.HasUserRollback(accountId)
    } catch {
      return false
    }
  }
  return false
}

export const rollbackUserRestore = async (accountId: string): Promise<void> => {
  if (window.go?.main?.App?.RollbackUserRestore) {
    await App.RollbackUserRestore(accountId)
    return
  }
}

export const rollbackUserRestoreSkipLaunchOptions = async (accountId: string): Promise<void> => {
  if (window.go?.main?.App?.RollbackUserRestoreSkipLaunchOptions) {
    await App.RollbackUserRestoreSkipLaunchOptions(accountId)
    return
  }
}

export const hasGameCFGRollback = async (): Promise<boolean> => {
  if (window.go?.main?.App?.HasGameCFGRollback) {
    try {
      return await App.HasGameCFGRollback()
    } catch {
      return false
    }
  }
  return false
}

export const rollbackGameCFG = async (): Promise<number> => {
  if (window.go?.main?.App?.RollbackGameCFG) {
    return await App.RollbackGameCFG()
  }
  return 0
}

/**
 * 准星设置 APIs
 */

/** 与 Go 侧 crosshair.Default() 保持一致的默认准星。 */
export const defaultCrosshair = (): Crosshair => ({
  format: 'cs2-v1',
  style: 7,
  follow_recoil: true,
  dot: false,
  t_style: false,
  outline_mode: 1,
  color: { r: 0, g: 255, b: 0, a: 255 },
  outline_color: { r: 0, g: 0, b: 0, a: 255 },
  gap: 4,
  length: 8,
  thickness: 2,
  spread_limit: 255,
  split_dist: 3,
  inner_alpha: 0,
  outer_alpha: 1,
  split_ratio: 1,
  screen_height: 1080,
  scope_dot_scale: 1,
  scope_dot_use_color: false,
})

export const getCrosshairState = async (accountID = ''): Promise<CrosshairState> => {
  if (window.go?.main?.App?.GetCrosshairState) {
    return wire<CrosshairState>(await App.GetCrosshairState(accountID))
  }
  return (await loadWailsMock()).mockGetCrosshairState(accountID)
}

export const saveCrosshair = async (crosshair: Crosshair): Promise<CrosshairSaveResult> => {
  if (window.go?.main?.App?.SaveCrosshair) {
    return wire<CrosshairSaveResult>(await App.SaveCrosshair(crosshairArg(crosshair)))
  }
  return (await loadWailsMock()).mockSaveCrosshair(crosshair)
}

/**
 * 解析分享码。accountID 用来取该账号的 CS2 分辨率——旧版码的尺寸是比例值，
 * 换算成像素要知道「当前高度」，传空则退回 1080。
 */
export const decodeCrosshairCode = async (accountID: string, code: string): Promise<Crosshair> => {
  if (window.go?.main?.App?.DecodeCrosshairCode) {
    return wire<Crosshair>(await App.DecodeCrosshairCode(accountID, code))
  }
  return (await loadWailsMock()).mockDecodeCrosshairCode()
}

export const encodeCrosshairCode = async (crosshair: Crosshair): Promise<string> => {
  if (window.go?.main?.App?.EncodeCrosshairCode) {
    return await App.EncodeCrosshairCode(crosshairArg(crosshair))
  }
  return (await loadWailsMock()).mockEncodeCrosshairCode()
}

export const exportCrosshairCFG = async (crosshair: Crosshair): Promise<string> => {
  if (window.go?.main?.App?.ExportCrosshairCFG) {
    return await App.ExportCrosshairCFG(crosshairArg(crosshair))
  }
  return (await loadWailsMock()).mockExportCrosshairCFG(crosshair)
}

export const getCrosshairConsole = async (crosshair: Crosshair): Promise<string> => {
  if (window.go?.main?.App?.GetCrosshairConsole) {
    return await App.GetCrosshairConsole(crosshairArg(crosshair))
  }
  return ''
}

export const getCrosshairPresets = async (): Promise<CrosshairPreset[]> => {
  if (window.go?.main?.App?.GetCrosshairPresets) {
    return wire<CrosshairPreset[]>(await App.GetCrosshairPresets())
  }
  return (await loadWailsMock()).mockGetCrosshairPresets()
}

export const getHiddenCrosshairPresets = async (): Promise<CrosshairPreset[]> => {
  if (window.go?.main?.App?.GetHiddenCrosshairPresets) {
    return wire<CrosshairPreset[]>(await App.GetHiddenCrosshairPresets())
  }
  return (await loadWailsMock()).mockGetHiddenCrosshairPresets()
}

export const saveCrosshairPreset = async (name: string, crosshair: Crosshair): Promise<CrosshairPreset> => {
  if (window.go?.main?.App?.SaveCrosshairPreset) {
    return wire<CrosshairPreset>(await App.SaveCrosshairPreset(name, crosshairArg(crosshair)))
  }
  return (await loadWailsMock()).mockSaveCrosshairPreset(name, crosshair)
}

export const deleteCrosshairPreset = async (id: string): Promise<void> => {
  if (window.go?.main?.App?.DeleteCrosshairPreset) {
    await App.DeleteCrosshairPreset(id)
    return
  }
  ;(await loadWailsMock()).mockDeleteCrosshairPreset(id)
}

export const setCrosshairPresetHidden = async (id: string, hidden: boolean): Promise<void> => {
  if (window.go?.main?.App?.SetCrosshairPresetHidden) {
    await App.SetCrosshairPresetHidden(id, hidden)
    return
  }
  ;(await loadWailsMock()).mockSetCrosshairPresetHidden(id, hidden)
}

export const getCrosshairCommands = async (crosshair: Crosshair): Promise<CrosshairCommandPreview> => {
  if (window.go?.main?.App?.GetCrosshairCommands) {
    return wire<CrosshairCommandPreview>(await App.GetCrosshairCommands(crosshairArg(crosshair)))
  }
  return (await loadWailsMock()).mockGetCrosshairCommands(crosshair)
}

/**
 * 持枪视角（Viewmodel）APIs
 */

/** 与 Go 侧 viewmodel.Default() 保持一致的默认持枪视角（Classic 预设）。 */
export const defaultViewmodel = (): ViewmodelConfig => ({
  fov: 68,
  offset_x: 2.5,
  offset_y: 0,
  offset_z: -1.5,
  presetpos: 3,
  left_handed: false,
})

export const loadViewmodel = async (accountID: string): Promise<ViewmodelLoadResult> => {
  if (window.go?.main?.App?.LoadViewmodel) {
    return wire<ViewmodelLoadResult>(await App.LoadViewmodel(accountID))
  }
  return (await loadWailsMock()).mockLoadViewmodel()
}

export const saveViewmodelToAutoexec = async (vm: ViewmodelConfig): Promise<ViewmodelWriteReport> => {
  if (window.go?.main?.App?.SaveViewmodelToAutoexec) {
    return wire<ViewmodelWriteReport>(await App.SaveViewmodelToAutoexec(viewmodelArg(vm)))
  }
  return (await loadWailsMock()).mockSaveViewmodelToAutoexec(vm)
}

export const exportViewmodelCFG = async (vm: ViewmodelConfig, targetPath = ''): Promise<string> => {
  if (window.go?.main?.App?.ExportViewmodelCFG) {
    return await App.ExportViewmodelCFG(viewmodelArg(vm), targetPath)
  }
  return (await loadWailsMock()).mockExportViewmodelCFG(vm, targetPath)
}

export const listViewmodelPresets = async (): Promise<ViewmodelPreset[]> => {
  if (window.go?.main?.App?.ListViewmodelPresets) {
    return wire<ViewmodelPreset[]>(await App.ListViewmodelPresets())
  }
  return (await loadWailsMock()).mockListViewmodelPresets()
}

export const saveViewmodelPreset = async (
  name: string,
  vm: ViewmodelConfig,
  note = '',
): Promise<ViewmodelPreset> => {
  if (window.go?.main?.App?.SaveViewmodelPreset) {
    return wire<ViewmodelPreset>(await App.SaveViewmodelPreset(name, viewmodelArg(vm), note))
  }
  return (await loadWailsMock()).mockSaveViewmodelPreset(name, vm, note)
}

export const deleteViewmodelPreset = async (id: string): Promise<void> => {
  if (window.go?.main?.App?.DeleteViewmodelPreset) {
    await App.DeleteViewmodelPreset(id)
    return
  }
  ;(await loadWailsMock()).mockDeleteViewmodelPreset(id)
}

export const hideBuiltinViewmodelPreset = async (id: string): Promise<void> => {
  if (window.go?.main?.App?.HideBuiltinViewmodelPreset) {
    await App.HideBuiltinViewmodelPreset(id)
    return
  }
  ;(await loadWailsMock()).mockHideBuiltinViewmodelPreset(id)
}

export const restoreBuiltinViewmodelPresets = async (): Promise<void> => {
  if (window.go?.main?.App?.RestoreBuiltinViewmodelPresets) {
    await App.RestoreBuiltinViewmodelPresets()
    return
  }
  ;(await loadWailsMock()).mockRestoreBuiltinViewmodelPresets()
}

export const listHiddenBuiltinViewmodelPresets = async (): Promise<ViewmodelPreset[]> => {
  if (window.go?.main?.App?.ListHiddenBuiltinViewmodelPresets) {
    return wire<ViewmodelPreset[]>(await App.ListHiddenBuiltinViewmodelPresets())
  }
  return (await loadWailsMock()).mockListHiddenBuiltinViewmodelPresets()
}

export const getAccountConfigProfile = async (accountID: string): Promise<ConfigProfile> => {
  if (window.go?.main?.App?.GetAccountConfigProfile) {
    return wire<ConfigProfile>(await App.GetAccountConfigProfile(accountID))
  }
  return (await loadWailsMock()).mockGetAccountConfigProfile()
}

export const diagnoseAccountConfig = async (accountID: string): Promise<DoctorReport> => {
  if (window.go?.main?.App?.DiagnoseAccountConfig) {
    return wire<DoctorReport>(await App.DiagnoseAccountConfig(accountID))
  }
  return (await loadWailsMock()).mockDiagnoseAccountConfig()
}

export const compareAccountProfiles = async (
  leftAccountID: string,
  rightAccountID: string,
): Promise<SemanticDiffReport> => {
  if (window.go?.main?.App?.CompareAccountProfiles) {
    return wire<SemanticDiffReport>(await App.CompareAccountProfiles(leftAccountID, rightAccountID))
  }
  return (await loadWailsMock()).mockCompareAccountProfiles(leftAccountID, rightAccountID)
}

export const compareSnapshotSemanticDiff = async (
  accountID: string,
  snapshotID: string,
  targetSnapshotID = '',
): Promise<SemanticDiffReport> => {
  if (window.go?.main?.App?.CompareSnapshotSemanticDiff) {
    return wire<SemanticDiffReport>(await App.CompareSnapshotSemanticDiff(accountID, snapshotID, targetSnapshotID))
  }
  return (await loadWailsMock()).mockCompareSnapshotSemanticDiff(snapshotID, targetSnapshotID)
}

export const getManagedKeybinds = async (accountID: string): Promise<ManagedKeybindsState> => {
  if (window.go?.main?.App?.GetManagedKeybinds) {
    return wire<ManagedKeybindsState>(await App.GetManagedKeybinds(accountID))
  }
  return (await loadWailsMock()).mockGetManagedKeybinds()
}

export const saveManagedKeybind = async (
  req: ManagedKeybindMutation,
): Promise<ManagedKeybindWriteReport> => {
  if (window.go?.main?.App?.SaveManagedKeybind) {
    return wire<ManagedKeybindWriteReport>(await App.SaveManagedKeybind(keybindMutationArg(req)))
  }
  return (await loadWailsMock()).mockSaveManagedKeybind(req)
}

export const clearManagedKeybinds = async (): Promise<ManagedKeybindWriteReport> => {
  if (window.go?.main?.App?.ClearManagedKeybinds) {
    return wire<ManagedKeybindWriteReport>(await App.ClearManagedKeybinds())
  }
  return (await loadWailsMock()).mockClearManagedKeybinds()
}

export const getManagedScripts = async (accountID: string): Promise<ManagedScriptsState> => {
  if (window.go?.main?.App?.GetManagedScripts) {
    return wire<ManagedScriptsState>(await App.GetManagedScripts(accountID))
  }
  return (await loadWailsMock()).mockGetManagedScripts()
}

export const saveManagedScript = async (
  req: ManagedScriptMutation,
): Promise<ManagedScriptWriteReport> => {
  if (window.go?.main?.App?.SaveManagedScript) {
    return wire<ManagedScriptWriteReport>(await App.SaveManagedScript(scriptMutationArg(req)))
  }
  return (await loadWailsMock()).mockSaveManagedScript(req)
}

export const deleteManagedScript = async (
  req: ManagedScriptDeleteRequest,
): Promise<ManagedScriptWriteReport> => {
  if (window.go?.main?.App?.DeleteManagedScript) {
    return wire<ManagedScriptWriteReport>(await App.DeleteManagedScript(scriptDeleteArg(req)))
  }
  return (await loadWailsMock()).mockDeleteManagedScript(req)
}

export const clearManagedScripts = async (
  removeBoundKeybinds = false,
): Promise<ManagedScriptWriteReport> => {
  if (window.go?.main?.App?.ClearManagedScripts) {
    return wire<ManagedScriptWriteReport>(await App.ClearManagedScripts(removeBoundKeybinds))
  }
  return (await loadWailsMock()).mockClearManagedScripts(removeBoundKeybinds)
}

export const getManagedConvars = async (accountID: string): Promise<ManagedConvarsState> => {
  if (window.go?.main?.App?.GetManagedConvars) {
    return wire<ManagedConvarsState>(await App.GetManagedConvars(accountID))
  }
  return (await loadWailsMock()).mockGetManagedConvars()
}

export const saveManagedConvars = async (
  req: ManagedConvarsMutation,
): Promise<ManagedConvarsWriteReport> => {
  if (window.go?.main?.App?.SaveManagedConvars) {
    return wire<ManagedConvarsWriteReport>(await App.SaveManagedConvars(convarsMutationArg(req)))
  }
  return (await loadWailsMock()).mockSaveManagedConvars(req)
}

export const clearManagedConvars = async (): Promise<ManagedConvarsWriteReport> => {
  if (window.go?.main?.App?.ClearManagedConvars) {
    return wire<ManagedConvarsWriteReport>(await App.ClearManagedConvars())
  }
  return (await loadWailsMock()).mockClearManagedConvars()
}

export const saveConfigCardFile = async (
  defaultFilename: string,
  format: 'png' | 'md' | 'txt',
  content: string,
): Promise<string> => {
  if (window.go?.main?.App?.SaveConfigCardFile) {
    return await App.SaveConfigCardFile(defaultFilename, format, content)
  }
  return (await loadWailsMock()).mockSaveConfigCardFile(defaultFilename, format, content)
}

export const applyConfigDoctorFix = async (
  accountID: string,
  fixKind: string,
  target = '',
): Promise<DoctorFixReport> => {
  if (window.go?.main?.App?.ApplyConfigDoctorFix) {
    return wire<DoctorFixReport>(await App.ApplyConfigDoctorFix(accountID, fixKind, target))
  }
  return (await loadWailsMock()).mockApplyConfigDoctorFix(fixKind, target)
}

export const createPracticeCFG = async (accountID: string): Promise<string> => {
  if (window.go?.main?.App?.CreatePracticeCFG) {
    return await App.CreatePracticeCFG(accountID)
  }
  return (await loadWailsMock()).mockCreatePracticeCFG(accountID)
}

export const deleteConfigFile = async (accountID: string, relPath: string): Promise<void> => {
  const cleanRel = normalizeConfigRelPath(relPath)
  if (window.go?.main?.App?.DeleteConfigFile) {
    await App.DeleteConfigFile(accountID, cleanRel)
    return
  }
  ;(await loadWailsMock()).mockDeleteConfigFile(accountID, cleanRel)
}

export const renameConfigFile = async (
  accountID: string,
  oldRelPath: string,
  newName: string,
): Promise<string> => {
  const cleanRel = normalizeConfigRelPath(oldRelPath)
  if (window.go?.main?.App?.RenameConfigFile) {
    return await App.RenameConfigFile(accountID, cleanRel, newName)
  }
  return (await loadWailsMock()).mockRenameConfigFile(accountID, cleanRel, newName)
}

export const exportDiagnosticBundle = async (): Promise<string> => {
  if (window.go?.main?.App?.ExportDiagnosticBundle) {
    return await App.ExportDiagnosticBundle()
  }
  return (await loadWailsMock()).mockExportDiagnosticBundle()
}

export const checkForUpdates = async (): Promise<UpdateCheckResult> => {
  if (window.go?.main?.App?.CheckForUpdates) {
    return wire<UpdateCheckResult>(await App.CheckForUpdates())
  }
  return (await loadWailsMock()).mockCheckForUpdates()
}

export const openReleasePage = async (targetURL: string): Promise<void> => {
  if (window.go?.main?.App?.OpenReleasePage) {
    await App.OpenReleasePage(targetURL)
    return
  }
  if (typeof window !== 'undefined' && targetURL.startsWith('https://github.com/mu1T/cs2backup111123/')) {
    window.open(targetURL, '_blank', 'noopener,noreferrer')
  }
}

export const previewBackupCleanup = async (minAgeDays = 0): Promise<BackupResiduePreview> => {
  if (window.go?.main?.App?.PreviewBackupCleanup) {
    return wire<BackupResiduePreview>(await App.PreviewBackupCleanup(minAgeDays))
  }
  return (await loadWailsMock()).mockPreviewBackupCleanup(minAgeDays)
}

export const cleanBackupResidue = async (minAgeDays = 0): Promise<BackupCleanupResult> => {
  if (window.go?.main?.App?.CleanBackupResidue) {
    return wire<BackupCleanupResult>(await App.CleanBackupResidue(minAgeDays))
  }
  return (await loadWailsMock()).mockCleanBackupResidue(minAgeDays)
}

export const verifySnapshotIntegrity = async (
  accountID: string,
  snapshotID: string,
): Promise<SnapshotIntegrityReport> => {
  if (window.go?.main?.App?.VerifySnapshotIntegrity) {
    return wire<SnapshotIntegrityReport>(await App.VerifySnapshotIntegrity(accountID, snapshotID))
  }
  return (await loadWailsMock()).mockVerifySnapshotIntegrity(accountID, snapshotID)
}

export const checkSwitchLaunchConflict = async (
  accountID: string,
  serverMode: string,
): Promise<SwitchLaunchConflict> => {
  if (window.go?.main?.App?.CheckSwitchLaunchConflict) {
    return wire<SwitchLaunchConflict>(await App.CheckSwitchLaunchConflict(accountID, serverMode))
  }
  return (await loadWailsMock()).mockCheckSwitchLaunchConflict(accountID, serverMode)
}

// ---- Wave 2: External CFG & Snippet Safe Cherry-Pick Importer (B1) ----

export const pickExternalCFGFile = async (): Promise<ExternalCFGFileLoadResult> => {
  if (window.go?.main?.App?.PickExternalCFGFile) {
    return wire<ExternalCFGFileLoadResult>(await App.PickExternalCFGFile())
  }
  return (await loadWailsMock()).mockPickExternalCFGFile()
}

export const previewExternalCFGImport = async (
  rawText: string,
  selectedIDs: string[] = [],
  useSelection = false,
): Promise<ExternalCFGImportPreview> => {
  if (window.go?.main?.App?.PreviewExternalCFGImport) {
    return wire<ExternalCFGImportPreview>(
      await App.PreviewExternalCFGImport(rawText, selectedIDs, useSelection),
    )
  }
  return (await loadWailsMock()).mockPreviewExternalCFGImport(rawText, selectedIDs, useSelection)
}

export const applyExternalCFGImport = async (
  req: ExternalCFGApplyRequest,
): Promise<ExternalCFGApplyResult> => {
  if (window.go?.main?.App?.ApplyExternalCFGImport) {
    return wire<ExternalCFGApplyResult>(await App.ApplyExternalCFGImport(cfgImportApplyArg(req)))
  }
  return (await loadWailsMock()).mockApplyExternalCFGImport(req)
}

// ---- Wave 2: Multi-Scene Profiles, Smurf Clone & Netcafe Temp Mode (B2) ----

export const getScenePresetSuggestions = async (): Promise<ScenePresetSuggestion[]> => {
  if (window.go?.main?.App?.GetScenePresetSuggestions) {
    return wire<ScenePresetSuggestion[]>(await App.GetScenePresetSuggestions())
  }
  return (await loadWailsMock()).mockGetScenePresetSuggestions()
}

export const listSceneProfiles = async (): Promise<SceneProfile[]> => {
  if (window.go?.main?.App?.ListSceneProfiles) {
    return wire<SceneProfile[]>(await App.ListSceneProfiles())
  }
  return (await loadWailsMock()).mockListSceneProfiles()
}

export const saveSceneProfile = async (req: SaveSceneRequest): Promise<SceneProfile> => {
  if (window.go?.main?.App?.SaveSceneProfile) {
    return wire<SceneProfile>(await App.SaveSceneProfile(saveSceneArg(req)))
  }
  return (await loadWailsMock()).mockSaveSceneProfile(req)
}

export const applySceneProfile = async (req: ApplySceneRequest): Promise<ApplySceneResult> => {
  if (window.go?.main?.App?.ApplySceneProfile) {
    return wire<ApplySceneResult>(await App.ApplySceneProfile(applySceneArg(req)))
  }
  return (await loadWailsMock()).mockApplySceneProfile(req)
}

export const deleteSceneProfile = async (profileID: string): Promise<void> => {
  if (window.go?.main?.App?.DeleteSceneProfile) {
    await App.DeleteSceneProfile(profileID)
    return
  }
  ;(await loadWailsMock()).mockDeleteSceneProfile(profileID)
}

export const cloneAccountConfig = async (req: SmurfCloneRequest): Promise<SmurfCloneResult> => {
  if (window.go?.main?.App?.CloneAccountConfig) {
    return wire<SmurfCloneResult>(await App.CloneAccountConfig(smurfCloneArg(req)))
  }
  return (await loadWailsMock()).mockCloneAccountConfig(req)
}

export const getNetcafeSessionStatus = async (): Promise<NetcafeSessionStatus> => {
  if (window.go?.main?.App?.GetNetcafeSessionStatus) {
    return wire<NetcafeSessionStatus>(await App.GetNetcafeSessionStatus())
  }
  return (await loadWailsMock()).mockGetNetcafeSessionStatus()
}

export const pickNetcafePortablePackage = async (): Promise<string> => {
  if (window.go?.main?.App?.PickNetcafePortablePackage) {
    return await App.PickNetcafePortablePackage()
  }
  return (await loadWailsMock()).mockPickNetcafePortablePackage()
}

export const enterNetcafeSession = async (
  req: EnterNetcafeRequest,
): Promise<NetcafeSessionStatus> => {
  if (window.go?.main?.App?.EnterNetcafeSession) {
    return wire<NetcafeSessionStatus>(await App.EnterNetcafeSession(enterNetcafeArg(req)))
  }
  return (await loadWailsMock()).mockEnterNetcafeSession(req)
}

export const exitNetcafeSession = async (req: ExitNetcafeRequest): Promise<ExitNetcafeResult> => {
  if (window.go?.main?.App?.ExitNetcafeSession) {
    return wire<ExitNetcafeResult>(await App.ExitNetcafeSession(exitNetcafeArg(req)))
  }
  return (await loadWailsMock()).mockExitNetcafeSession(req)
}

// ---- Wave 2: Demo Recording Manager (B3) ----

export const scanDemoFiles = async (): Promise<DemoScanReport> => {
  if (window.go?.main?.App?.ScanDemoFiles) {
    return wire<DemoScanReport>(await App.ScanDemoFiles())
  }
  return (await loadWailsMock()).mockScanDemoFiles()
}

export const deleteDemoFiles = async (relPaths: string[]): Promise<DemoDeleteResult> => {
  if (window.go?.main?.App?.DeleteDemoFiles) {
    return wire<DemoDeleteResult>(await App.DeleteDemoFiles(relPaths))
  }
  return (await loadWailsMock()).mockDeleteDemoFiles(relPaths)
}

export const openDemoFolder = async (): Promise<void> => {
  if (window.go?.main?.App?.OpenDemoFolder) {
    await App.OpenDemoFolder()
    return
  }
  ;(await loadWailsMock()).mockOpenDemoFolder()
}

// ---- Wave 2: WebDAV Cloud Snapshot Sync (B4) ----

export const getWebDAVConfig = async (): Promise<WebDAVConfigView> => {
  if (window.go?.main?.App?.GetWebDAVConfig) {
    return wire<WebDAVConfigView>(await App.GetWebDAVConfig())
  }
  return (await loadWailsMock()).mockGetWebDAVConfig()
}

export const saveWebDAVConfig = async (
  req: WebDAVSaveConfigRequest,
): Promise<WebDAVConfigView> => {
  if (window.go?.main?.App?.SaveWebDAVConfig) {
    return wire<WebDAVConfigView>(await App.SaveWebDAVConfig(webdavSaveConfigArg(req)))
  }
  return (await loadWailsMock()).mockSaveWebDAVConfig(req)
}

export const testWebDAVConnection = async (
  req: WebDAVSaveConfigRequest,
): Promise<WebDAVConnectionTestResult> => {
  if (window.go?.main?.App?.TestWebDAVConnection) {
    return wire<WebDAVConnectionTestResult>(await App.TestWebDAVConnection(webdavSaveConfigArg(req)))
  }
  return (await loadWailsMock()).mockTestWebDAVConnection(req)
}

export const previewWebDAVSync = async (): Promise<WebDAVSyncPreview> => {
  if (window.go?.main?.App?.PreviewWebDAVSync) {
    return wire<WebDAVSyncPreview>(await App.PreviewWebDAVSync())
  }
  return (await loadWailsMock()).mockPreviewWebDAVSync()
}

export const syncWebDAV = async (
  direction: WebDAVSyncDirection | string,
): Promise<WebDAVSyncResult> => {
  if (window.go?.main?.App?.SyncWebDAV) {
    return wire<WebDAVSyncResult>(await App.SyncWebDAV(direction))
  }
  return (await loadWailsMock()).mockSyncWebDAV(direction)
}

/**
 * 切换桌面应用窗口全屏状态：
 * Wails 桌面端调用原生 WindowFullscreen / WindowUnfullscreen；
 * 浏览器预览模式降级调用 Fullscreen API。
 */
export const setWindowFullscreen = async (enabled: boolean): Promise<void> => {
  if (typeof window === 'undefined') return
  if (window.runtime) {
    if (enabled) {
      WindowFullscreen()
    } else {
      WindowUnfullscreen()
    }
    return
  }
  try {
    if (enabled) {
      if (!document.fullscreenElement && document.documentElement?.requestFullscreen) {
        await document.documentElement.requestFullscreen()
      }
    } else if (document.fullscreenElement && document.exitFullscreen) {
      await document.exitFullscreen()
    }
  } catch {
    // 浏览器可能拦截非手势触发的全屏切换，忽略并保留页面内全屏布局
  }
}
