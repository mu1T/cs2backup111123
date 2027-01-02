/**
 * Wails 绑定层的类型契约。
 *
 * 从 `utils/wails.ts` 里抽出来，是为了让 mock 数据也能引用同一份类型：
 * mock 只要写成 `BindingResult<'GetUsers'>`，后端签名一变就会在类型检查阶段报错，
 * 而不是等到浏览器预览时才发现假数据已经过期。
 */
import type {
  AppInfo,
  AppSettings,
  ActiveAccountChanges,
  LogEntry,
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
  WebDAVConfigView,
  WebDAVSaveConfigRequest,
  WebDAVConnectionTestResult,
  WebDAVSyncPreview,
  WebDAVSyncResult,
} from './index'

export interface AppBindings {
  GetAppInfo: () => Promise<AppInfo>
  GetAppSettings: () => Promise<AppSettings>
  SaveAppSettings: (settings: AppSettings) => Promise<void>
  GetLogs: () => Promise<LogEntry[]>
  ClearLogs: () => Promise<void>
  EmitLog: (level: string, message: string) => Promise<LogEntry>
  GetSteamPath: () => Promise<string>
  SetSteamPath: (path: string) => Promise<void>
  DetectSteamPath: () => Promise<string>
  SelectSteamDirectory: () => Promise<string>
  GetUsers: () => Promise<UserCardInfo[]>
  GetRemoteBackups: () => Promise<UserCardInfo[]>
  DeleteRemoteBackup: (remoteID: string) => Promise<void>
  SaveUserNote: (accountID: string, note: string) => Promise<void>
  SaveUserTags: (accountID: string, tags: string[]) => Promise<string[]>
  ResolveUserName: (accountID: string) => Promise<string>
  GetBackupPath: () => Promise<string>
  SetBackupPath: (path: string) => Promise<void>
  SelectBackupDirectory: () => Promise<string>
  GetCS2CFGPath: () => Promise<string>
  GetCS2Path: () => Promise<string>
  SetCS2Path: (path: string) => Promise<void>
  SelectCS2Directory: () => Promise<string>
  BackupUser: (accountID: string) => Promise<void>
  CheckActiveAccountChanges: () => Promise<ActiveAccountChanges>
  RestoreUser: (targetAccountID: string, sourceAccountID: string) => Promise<RestoreResult>
  RestoreUserSelective: (accountID: string, sourceAccountID: string, categories: string[]) => Promise<RestoreResult>
  BackupGameCFG: (mode: string, selectedFiles: string[]) => Promise<number>
  RestoreGameCFG: () => Promise<number>
  ListGameCFGFiles: () => Promise<GameCFGFile[]>
  ListUserCFGFiles: (accountID: string) => Promise<GameCFGFile[]>
  SelectCFGFiles: () => Promise<string[]>
  GetBackedUpAccounts: () => Promise<string[]>
  GetSnapshots: (accountID: string) => Promise<SnapshotInfo[]>
  CreateSnapshot: (accountID: string, note: string) => Promise<SnapshotInfo>
  RestoreSnapshot: (accountID: string, snapshotID: string) => Promise<RestoreResult>
  DeleteSnapshot: (accountID: string, snapshotID: string) => Promise<void>
  CompareSnapshot: (accountID: string, snapshotID: string) => Promise<FileDiffItem[]>
  UpdateSnapshotNote: (accountID: string, snapshotID: string, note: string) => Promise<SnapshotInfo>
  ToggleSnapshotPin: (accountID: string, snapshotID: string) => Promise<SnapshotInfo>
  CompareSnapshots: (accountID: string, baseSnapshotID: string, targetSnapshotID: string) => Promise<FileDiffItem[]>
  GetTextDiff: (textA: string, textB: string) => Promise<DiffResult>
  IsSteamRunning: () => Promise<boolean>
  IsCS2Running: () => Promise<boolean>
  ShutdownSteam: () => Promise<void>
  StartSteam: (launchGame?: boolean) => Promise<void>
  StartCS2Game: () => Promise<void>
  GetLaunchOptions: (accountID: string) => Promise<string>
  SetLaunchOptions: (accountID: string, options: string) => Promise<void>
  SyncLaunchOptions: (accountIDs: string[], options: string) => Promise<LaunchOptionsSyncResult>
  GetVideoSettings: (accountID: string) => Promise<VideoConfigData>
  GetDisplayModes: () => Promise<DisplayMode[]>
  SaveVideoSettings: (accountID: string, settings: Record<string, string>, readOnly: boolean) => Promise<void>
  SelectVideoConfigFile: () => Promise<string>
  ImportVideoPreset: (filePath: string, name: string, setAsDefault: boolean) => Promise<VideoPreset>
  SaveAsVideoPreset: (accountID: string, name: string, setAsDefault: boolean) => Promise<VideoPreset>
  GetVideoPresets: () => Promise<VideoPreset[]>
  SetDefaultVideoPreset: (presetID: string) => Promise<void>
  DeleteVideoPreset: (presetID: string) => Promise<void>
  ApplyVideoPreset: (accountID: string, presetID: string, setReadOnly: boolean) => Promise<void>
  ApplyDefaultVideoPreset: (accountID: string, setReadOnly: boolean) => Promise<void>
  StartLANServer: (port: number, name: string) => Promise<void>
  StopLANServer: () => Promise<void>
  GetLANServerStatus: () => Promise<LANServerStatus>
  ToggleLANPin: (enabled: boolean) => Promise<void>
  RegenerateLANPin: () => Promise<string>
  SetLANSharedBackups: (accountIDs: string[], zipPaths: string[]) => Promise<void>
  CreateLANPackage: (accountID: string, name: string, includeCfg: boolean, includeUserdata: boolean) => Promise<string>
  ExportPortablePackage: (accountID: string, name: string, includeCfg: boolean, includeUserdata: boolean) => Promise<string>
  ImportPortablePackage: () => Promise<DownloadedBackupResult | null>
  DeleteLANPackage: (zipPath: string) => Promise<void>
  GetLANPackages: () => Promise<LANPackageInfo[]>
  StartDiscovery: () => Promise<void>
  StopDiscovery: () => Promise<void>
  GetDiscoveredDevices: () => Promise<DiscoveredDevice[]>
  AddManualDevice: (ip: string, port: number) => Promise<void>
  RemoveManualDevice: (ip: string, port: number) => Promise<void>
  ConnectRemoteDevice: (ip: string, port: number, pin: string) => Promise<RemoteBackupItem[]>
  DownloadRemoteBackup: (ip: string, port: number, pin: string, backupID: string) => Promise<DownloadedBackupResult>
  SwitchSteamAccount: (accountName: string) => Promise<void>
  ReadConfigFile: (accountID: string, relPath: string) => Promise<string>
  GetConfigFileReadOnly: (accountID: string, relPath: string) => Promise<boolean>
  SaveConfigFileText: (accountID: string, relPath: string, content: string, restoreReadOnly: boolean) => Promise<void>
  CreateConfigFile: (accountID: string, name: string) => Promise<string>
  OpenPathInExplorer: (targetPath: string) => Promise<void>
  GetBackedUpLaunchOptions: () => Promise<BackupLaunchOptionsMeta[]>
  GetUserRollbackInfo: (accountID: string) => Promise<UserRollbackInfo>
  HasUserRollback: (accountID: string) => Promise<boolean>
  RollbackUserRestore: (accountID: string) => Promise<void>
  RollbackUserRestoreSkipLaunchOptions: (accountID: string) => Promise<void>
  HasGameCFGRollback: () => Promise<boolean>
  RollbackGameCFG: () => Promise<number>
  GetCrosshairState: (accountID: string) => Promise<CrosshairState>
  SaveCrosshair: (crosshair: Crosshair) => Promise<CrosshairSaveResult>
  DecodeCrosshairCode: (accountID: string, code: string) => Promise<Crosshair>
  EncodeCrosshairCode: (crosshair: Crosshair) => Promise<string>
  ExportCrosshairCFG: (crosshair: Crosshair) => Promise<string>
  GetCrosshairConsole: (crosshair: Crosshair) => Promise<string>
  GetCrosshairPresets: () => Promise<CrosshairPreset[]>
  GetHiddenCrosshairPresets: () => Promise<CrosshairPreset[]>
  SaveCrosshairPreset: (name: string, crosshair: Crosshair) => Promise<CrosshairPreset>
  DeleteCrosshairPreset: (id: string) => Promise<void>
  SetCrosshairPresetHidden: (id: string, hidden: boolean) => Promise<void>
  GetCrosshairCommands: (crosshair: Crosshair) => Promise<CrosshairCommandPreview>
  LoadViewmodel: (accountID: string) => Promise<ViewmodelLoadResult>
  SaveViewmodelToAutoexec: (vm: ViewmodelConfig) => Promise<ViewmodelWriteReport>
  ExportViewmodelCFG: (vm: ViewmodelConfig, targetPath: string) => Promise<string>
  ListViewmodelPresets: () => Promise<ViewmodelPreset[]>
  SaveViewmodelPreset: (name: string, vm: ViewmodelConfig, note: string) => Promise<ViewmodelPreset>
  DeleteViewmodelPreset: (id: string) => Promise<void>
  HideBuiltinViewmodelPreset: (id: string) => Promise<void>
  RestoreBuiltinViewmodelPresets: () => Promise<void>
  ListHiddenBuiltinViewmodelPresets: () => Promise<ViewmodelPreset[]>
  GetAccountConfigProfile: (accountID: string) => Promise<ConfigProfile>
  DiagnoseAccountConfig: (accountID: string) => Promise<DoctorReport>
  CompareAccountProfiles: (leftAccountID: string, rightAccountID: string) => Promise<SemanticDiffReport>
  CompareSnapshotSemanticDiff: (accountID: string, snapshotID: string, targetSnapshotID: string) => Promise<SemanticDiffReport>
  GetManagedKeybinds: (accountID: string) => Promise<ManagedKeybindsState>
  SaveManagedKeybind: (req: ManagedKeybindMutation) => Promise<ManagedKeybindWriteReport>
  ClearManagedKeybinds: () => Promise<ManagedKeybindWriteReport>
  GetManagedScripts: (accountID: string) => Promise<ManagedScriptsState>
  SaveManagedScript: (req: ManagedScriptMutation) => Promise<ManagedScriptWriteReport>
  DeleteManagedScript: (req: ManagedScriptDeleteRequest) => Promise<ManagedScriptWriteReport>
  ClearManagedScripts: (removeBoundKeybinds: boolean) => Promise<ManagedScriptWriteReport>
  GetManagedConvars: (accountID: string) => Promise<ManagedConvarsState>
  SaveManagedConvars: (req: ManagedConvarsMutation) => Promise<ManagedConvarsWriteReport>
  ClearManagedConvars: () => Promise<ManagedConvarsWriteReport>
  SaveConfigCardFile: (defaultFilename: string, format: string, content: string) => Promise<string>
  SwitchSteamAccountWithOptions: (accountName: string, launchCS2: boolean, serverMode: string) => Promise<void>
  ApplyConfigDoctorFix: (accountID: string, fixKind: string, target: string) => Promise<DoctorFixReport>
  CreatePracticeCFG: (accountID: string) => Promise<string>
  DeleteConfigFile: (accountID: string, relPath: string) => Promise<void>
  RenameConfigFile: (accountID: string, oldRelPath: string, newName: string) => Promise<string>
  ExportDiagnosticBundle: () => Promise<string>
  CheckForUpdates: () => Promise<UpdateCheckResult>
  OpenReleasePage: (targetURL: string) => Promise<void>
  SetLANRateLimit: (bytesPerSec: number) => Promise<void>
  SetLANBindAddress: (addr: string) => Promise<void>
  GetBackupRetention: () => Promise<number>
  SetBackupRetention: (n: number) => Promise<void>
  RestoreVersion: (accountID: string, versionID: string) => Promise<RestoreResult>
  RestoreVersionSelective: (accountID: string, snapshotID: string, categories: string[]) => Promise<RestoreResult>
  PreviewBackupPrune: (accountID: string) => Promise<string[]>
  ApplyBackupPrune: (accountID: string) => Promise<string[]>
  PreviewBackupCleanup: (minAgeDays: number) => Promise<BackupResiduePreview>
  CleanBackupResidue: (minAgeDays: number) => Promise<BackupCleanupResult>
  VerifySnapshotIntegrity: (accountID: string, snapshotID: string) => Promise<SnapshotIntegrityReport>
  CheckSwitchLaunchConflict: (accountID: string, serverMode: string) => Promise<SwitchLaunchConflict>
  ListGameCFGVersions: () => Promise<string[]>
  RestoreGameCFGVersion: (versionID: string) => Promise<number>
  PickExternalCFGFile: () => Promise<ExternalCFGFileLoadResult>
  PreviewExternalCFGImport: (rawText: string, selectedIDs: string[], useSelection: boolean) => Promise<ExternalCFGImportPreview>
  ApplyExternalCFGImport: (req: ExternalCFGApplyRequest) => Promise<ExternalCFGApplyResult>
  GetScenePresetSuggestions: () => Promise<ScenePresetSuggestion[]>
  ListSceneProfiles: () => Promise<SceneProfile[]>
  SaveSceneProfile: (req: SaveSceneRequest) => Promise<SceneProfile>
  ApplySceneProfile: (req: ApplySceneRequest) => Promise<ApplySceneResult>
  DeleteSceneProfile: (profileID: string) => Promise<void>
  CloneAccountConfig: (req: SmurfCloneRequest) => Promise<SmurfCloneResult>
  GetNetcafeSessionStatus: () => Promise<NetcafeSessionStatus>
  PickNetcafePortablePackage: () => Promise<string>
  EnterNetcafeSession: (req: EnterNetcafeRequest) => Promise<NetcafeSessionStatus>
  ExitNetcafeSession: (req: ExitNetcafeRequest) => Promise<ExitNetcafeResult>
  ScanDemoFiles: () => Promise<DemoScanReport>
  DeleteDemoFiles: (relPaths: string[]) => Promise<DemoDeleteResult>
  OpenDemoFolder: () => Promise<void>
  GetWebDAVConfig: () => Promise<WebDAVConfigView>
  SaveWebDAVConfig: (req: WebDAVSaveConfigRequest) => Promise<WebDAVConfigView>
  TestWebDAVConnection: (req: WebDAVSaveConfigRequest) => Promise<WebDAVConnectionTestResult>
  PreviewWebDAVSync: () => Promise<WebDAVSyncPreview>
  SyncWebDAV: (direction: string) => Promise<WebDAVSyncResult>
}

/** 取某个绑定的返回值类型，例如 `BindingResult<'GetUsers'>` = `UserCardInfo[]`。 */
export type BindingResult<K extends keyof AppBindings> = Awaited<ReturnType<AppBindings[K]>>

declare global {
  interface Window {
    runtime?: {
      EventsOn: (eventName: string, callback: (...args: any[]) => void) => () => void
      EventsEmit: (eventName: string, ...args: any[]) => void
    }
    go?: {
      main?: {
        App?: AppBindings
      }
    }
  }
}
