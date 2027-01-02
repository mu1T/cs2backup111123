/**
 * Go ↔ TS 的类型契约检查。
 *
 * 这个文件不导出任何运行时代码，它的全部价值是「编译不过就说明契约漂移了」。
 *
 * 背景：`types/index.ts` 里的这些接口是照着 Go 结构体手抄的。手抄的问题是
 * 改了 Go 侧一个 json tag，TS 侧不报错，运行时字段变 `undefined` → `NaN` →
 * 被后端的 Normalize 静默夹到边界值，用户看到的是「我的设置被改了」。
 *
 * 现在 `frontend/wailsjs/go/models.ts` 由 `wails generate module` 从 Go 结构体
 * 生成。这里断言 **Go 的每个数据字段在 TS 侧都存在**——Go 加字段忘了同步，
 * 就会在这里编译失败。
 *
 * 只断言「Go 的字段 ⊆ TS 的字段」，不要求双向相等：
 * - 生成出来的 class 带一个 `convertValues()` 辅助方法，那是 Wails 用来把嵌套
 *   对象转成类实例的，不是契约的一部分，双向比会把它算进去导致每条都假红；
 * - 前端有意保留几个收窄过的字段类型（例如 `format` 是字面量联合而不是
 *   `string`），那是为了分支收窄，不该被「对齐」掉。
 *
 * 重新生成绑定：`wails generate module`（需要 Wails v2 CLI）。
 */

import type { app, backup, cfgimport, crosshair, lan, logger, profiles, settings, steam, vcfg, version, video, viewmodel, webdav } from '../../wailsjs/go/models'
import type {
  ActiveAccountChanges,
  AppSettings,
  LogEntry,
  LogChange,
  Crosshair,
  CrosshairParsedCFG,
  CrosshairState,
  CrosshairWriteReport,
  UserCardInfo,
  SteamCloudStatus,
  SnapshotInfo,
  BackupLaunchOptionsMeta,
  UserRollbackInfo,
  LaunchOptionsSyncAccountResult,
  LaunchOptionsSyncResult,
  RestoreResult,
  LANServerStatus,
  VideoPreset,
  GameCFGFile,
  FileDiffItem,
  ViewmodelConfig,
  ViewmodelLoadResult,
  ViewmodelWriteReport,
  ViewmodelPreset,
  ConvarEntry,
  LogicStep,
  BindingLogic,
  BindingEntry,
  AnalogBindingEntry,
  AliasEntry,
  ScannedCFGFile,
  ExecIssue,
  LaunchFlag,
  LaunchExec,
  LaunchConvar,
  ParsedLaunchOptions,
  ConfigProfile,
  DoctorFinding,
  DoctorCheckItem,
  DoctorReport,
  SemanticConvarDiff,
  SemanticBindingDiff,
  SemanticLaunchOptionDiff,
  SemanticDiffSummary,
  SemanticDiffReport,
  ManagedKeybindEntry,
  HandwrittenBindConflict,
  ManagedKeybindsState,
  ManagedKeybindMutation,
  ManagedKeybindWriteReport,
  ManagedScriptStateStep,
  ManagedScript,
  HandwrittenAliasConflict,
  ScriptDiagnostic,
  ManagedScriptsState,
  ManagedScriptMutation,
  ManagedScriptDeleteRequest,
  ManagedScriptWriteReport,
  ManagedConvarEntry,
  ManagedConvarsState,
  ManagedConvarsMutation,
  ManagedConvarsWriteReport,
  DoctorFixReport,
  UpdateCheckResult,
  BackupResidueItem,
  BackupResidueGroup,
  BackupResiduePreview,
  BackupCleanupResult,
  SnapshotIntegrityFile,
  SnapshotIntegrityReport,
  SwitchLaunchConflict,
  ExternalCFGFileLoadResult,
  ExternalCFGImportItem,
  ExternalCFGStrippedItem,
  ExternalCFGCategorySummary,
  ExternalCFGImportPreview,
  ExternalCFGApplyRequest,
  ExternalCFGApplyResult,
  ScenePresetSuggestion,
  SceneProfile,
  SaveSceneRequest,
  ApplySceneRequest,
  ApplySceneResult,
  SmurfCloneRequest,
  SmurfCloneTargetResult,
  SmurfCloneResult,
  NetcafeSessionStatus,
  EnterNetcafeRequest,
  ExitNetcafeRequest,
  ExitNetcafeResult,
  DemoFileInfo,
  DemoScanReport,
  DemoDeleteResult,
  WebDAVConfigView,
  WebDAVSaveConfigRequest,
  WebDAVConnectionTestResult,
  WebDAVSyncItem,
  WebDAVSyncConflict,
  WebDAVSyncPreview,
  WebDAVSyncResult,
} from './index'

/** 只取数据字段，把方法剔掉。 */
type DataKeys<T> = {
  [K in keyof T]: T[K] extends (...args: never[]) => unknown ? never : K
}[keyof T]

/** Go 的每个字段都在 TS 里存在。 */
type Covers<Ts, Go> = Exclude<DataKeys<Go>, DataKeys<Ts>> extends never ? true : false

/** 断言写成调用：类型不成立时这里就是编译错误。 */
function assertCovers<T extends true>(): T | void {
  return undefined
}

// 准星：19 个字段，最容易漏的是 2026-09 重构后新增的像素制字段。
assertCovers<Covers<ActiveAccountChanges, app.ActiveAccountChanges>>()
assertCovers<Covers<AppSettings, settings.AppSettings>>()
assertCovers<Covers<LogEntry, logger.LogEntry>>()
assertCovers<Covers<LogChange, logger.LogChange>>()
assertCovers<Covers<Crosshair, crosshair.Crosshair>>()
assertCovers<Covers<CrosshairParsedCFG, crosshair.ParsedCFG>>()
assertCovers<Covers<CrosshairState, crosshair.State>>()
assertCovers<Covers<CrosshairWriteReport, crosshair.WriteReport>>()
assertCovers<Covers<SnapshotInfo, backup.SnapshotInfo>>()
assertCovers<Covers<BackupLaunchOptionsMeta, backup.BackupLaunchOptionsMeta>>()
assertCovers<Covers<UserRollbackInfo, backup.UserRollbackInfo>>()
assertCovers<Covers<RestoreResult, backup.RestoreResult>>()
assertCovers<Covers<UserCardInfo, steam.UserCardInfo>>()
assertCovers<Covers<SteamCloudStatus, steam.SteamCloudStatus>>()
assertCovers<Covers<LaunchOptionsSyncAccountResult, steam.LaunchOptionsSyncAccountResult>>()
assertCovers<Covers<LaunchOptionsSyncResult, steam.LaunchOptionsSyncResult>>()
assertCovers<Covers<LANServerStatus, lan.LANServerStatus>>()
assertCovers<Covers<VideoPreset, video.VideoPreset>>()
assertCovers<Covers<GameCFGFile, backup.GameCFGFile>>()
assertCovers<Covers<FileDiffItem, backup.FileDiffItem>>()
assertCovers<Covers<ViewmodelConfig, viewmodel.Viewmodel>>()
assertCovers<Covers<ViewmodelLoadResult, viewmodel.LoadResult>>()
assertCovers<Covers<ViewmodelWriteReport, viewmodel.WriteReport>>()
assertCovers<Covers<ViewmodelPreset, viewmodel.Preset>>()
assertCovers<Covers<ConvarEntry, vcfg.ConvarEntry>>()
assertCovers<Covers<LogicStep, vcfg.LogicStep>>()
assertCovers<Covers<BindingLogic, vcfg.BindingLogic>>()
assertCovers<Covers<BindingEntry, vcfg.BindingEntry>>()
assertCovers<Covers<AnalogBindingEntry, vcfg.AnalogBindingEntry>>()
assertCovers<Covers<AliasEntry, vcfg.AliasEntry>>()
assertCovers<Covers<ScannedCFGFile, vcfg.ScannedCFGFile>>()
assertCovers<Covers<ExecIssue, vcfg.ExecIssue>>()
assertCovers<Covers<LaunchFlag, vcfg.LaunchFlag>>()
assertCovers<Covers<LaunchExec, vcfg.LaunchExec>>()
assertCovers<Covers<LaunchConvar, vcfg.LaunchConvar>>()
assertCovers<Covers<ParsedLaunchOptions, vcfg.ParsedLaunchOptions>>()
assertCovers<Covers<ConfigProfile, vcfg.ConfigProfile>>()
assertCovers<Covers<DoctorFinding, vcfg.DoctorFinding>>()
assertCovers<Covers<DoctorCheckItem, vcfg.DoctorCheckItem>>()
assertCovers<Covers<DoctorReport, vcfg.DoctorReport>>()
assertCovers<Covers<SemanticConvarDiff, vcfg.SemanticConvarDiff>>()
assertCovers<Covers<SemanticBindingDiff, vcfg.SemanticBindingDiff>>()
assertCovers<Covers<SemanticLaunchOptionDiff, vcfg.SemanticLaunchOptionDiff>>()
assertCovers<Covers<SemanticDiffSummary, vcfg.SemanticDiffSummary>>()
assertCovers<Covers<SemanticDiffReport, vcfg.SemanticDiffReport>>()
assertCovers<Covers<ManagedKeybindEntry, vcfg.ManagedKeybindEntry>>()
assertCovers<Covers<HandwrittenBindConflict, vcfg.HandwrittenBindConflict>>()
assertCovers<Covers<ManagedKeybindsState, vcfg.ManagedKeybindsState>>()
assertCovers<Covers<ManagedKeybindMutation, vcfg.ManagedKeybindMutation>>()
assertCovers<Covers<ManagedKeybindWriteReport, vcfg.ManagedKeybindWriteReport>>()
assertCovers<Covers<ManagedScriptStateStep, vcfg.ManagedScriptStateStep>>()
assertCovers<Covers<ManagedScript, vcfg.ManagedScript>>()
assertCovers<Covers<HandwrittenAliasConflict, vcfg.HandwrittenAliasConflict>>()
assertCovers<Covers<ScriptDiagnostic, vcfg.ScriptDiagnostic>>()
assertCovers<Covers<ManagedScriptsState, vcfg.ManagedScriptsState>>()
assertCovers<Covers<ManagedScriptMutation, vcfg.ManagedScriptMutation>>()
assertCovers<Covers<ManagedScriptDeleteRequest, vcfg.ManagedScriptDeleteRequest>>()
assertCovers<Covers<ManagedScriptWriteReport, vcfg.ManagedScriptWriteReport>>()
assertCovers<Covers<ManagedConvarEntry, vcfg.ManagedConvarEntry>>()
assertCovers<Covers<ManagedConvarsState, vcfg.ManagedConvarsState>>()
assertCovers<Covers<ManagedConvarsMutation, vcfg.ManagedConvarsMutation>>()
assertCovers<Covers<ManagedConvarsWriteReport, vcfg.ManagedConvarsWriteReport>>()
assertCovers<Covers<DoctorFixReport, vcfg.DoctorFixReport>>()
assertCovers<Covers<UpdateCheckResult, version.UpdateCheckResult>>()
assertCovers<Covers<BackupResidueItem, backup.BackupResidueItem>>()
assertCovers<Covers<BackupResidueGroup, backup.BackupResidueGroup>>()
assertCovers<Covers<BackupResiduePreview, backup.BackupResiduePreview>>()
assertCovers<Covers<BackupCleanupResult, backup.BackupCleanupResult>>()
assertCovers<Covers<SnapshotIntegrityFile, backup.SnapshotIntegrityFile>>()
assertCovers<Covers<SnapshotIntegrityReport, backup.SnapshotIntegrityReport>>()
assertCovers<Covers<SwitchLaunchConflict, steam.SwitchLaunchConflict>>()
assertCovers<Covers<ExternalCFGFileLoadResult, cfgimport.FileLoadResult>>()
assertCovers<Covers<ExternalCFGImportItem, cfgimport.ImportItem>>()
assertCovers<Covers<ExternalCFGStrippedItem, cfgimport.StrippedItem>>()
assertCovers<Covers<ExternalCFGCategorySummary, cfgimport.CategorySummary>>()
assertCovers<Covers<ExternalCFGImportPreview, cfgimport.ImportPreview>>()
assertCovers<Covers<ExternalCFGApplyRequest, cfgimport.ApplyRequest>>()
assertCovers<Covers<ExternalCFGApplyResult, cfgimport.ApplyResult>>()
assertCovers<Covers<ScenePresetSuggestion, profiles.ScenePresetSuggestion>>()
assertCovers<Covers<SceneProfile, profiles.SceneProfile>>()
assertCovers<Covers<SaveSceneRequest, profiles.SaveSceneRequest>>()
assertCovers<Covers<ApplySceneRequest, profiles.ApplySceneRequest>>()
assertCovers<Covers<ApplySceneResult, profiles.ApplySceneResult>>()
assertCovers<Covers<SmurfCloneRequest, profiles.SmurfCloneRequest>>()
assertCovers<Covers<SmurfCloneTargetResult, profiles.SmurfCloneTargetResult>>()
assertCovers<Covers<SmurfCloneResult, profiles.SmurfCloneResult>>()
assertCovers<Covers<NetcafeSessionStatus, profiles.NetcafeSessionStatus>>()
assertCovers<Covers<EnterNetcafeRequest, profiles.EnterNetcafeRequest>>()
assertCovers<Covers<ExitNetcafeRequest, profiles.ExitNetcafeRequest>>()
assertCovers<Covers<ExitNetcafeResult, profiles.ExitNetcafeResult>>()
assertCovers<Covers<DemoFileInfo, backup.DemoFileInfo>>()
assertCovers<Covers<DemoScanReport, backup.DemoScanReport>>()
assertCovers<Covers<DemoDeleteResult, backup.DemoDeleteResult>>()
assertCovers<Covers<WebDAVConfigView, webdav.ConfigView>>()
assertCovers<Covers<WebDAVSaveConfigRequest, webdav.SaveConfigRequest>>()
assertCovers<Covers<WebDAVConnectionTestResult, webdav.ConnectionTestResult>>()
assertCovers<Covers<WebDAVSyncItem, webdav.SyncItem>>()
assertCovers<Covers<WebDAVSyncConflict, webdav.SyncConflict>>()
assertCovers<Covers<WebDAVSyncPreview, webdav.SyncPreview>>()
assertCovers<Covers<WebDAVSyncResult, webdav.SyncResult>>()

// 引用一下，避免被判为未使用。
void assertCovers

// ---- 方法名契约 ----

/**
 * 手写的 `AppBindings` 与生成的方法表必须**方法名完全一致**。
 *
 * 这里只比名字，不比签名：生成的方法返回的是 `models.ts` 里的 class（带
 * `convertValues()` 辅助方法），而 mock 数据是普通对象字面量——直接把签名
 * 对齐会逼着每个 mock 都去 new 一个 class。名字对得上就足以发现
 * 「Go 那边改了方法名，前端还在调老名字」这类漂移。
 */
import * as WailsApp from '../../wailsjs/go/main/App'
import type { AppBindings } from './bindings'

type GeneratedMethods = keyof typeof WailsApp
type HandWrittenMethods = keyof AppBindings

/**
 * Go 侧存在、但前端不该调用的方法。
 *
 * `SetAssets(assets fs.FS)` 的参数是 Go 的 `fs.FS`，前端拿不到这种值——它是
 * 启动时把内嵌资源注进去用的，Wails 照常生成了绑定，但前端没有调用面。
 * 这类方法必须在这里显式登记，否则契约检查会一直红。
 */
type GoOnlyMethods = 'SetAssets'

/** 手写的每个方法名都必须在生成物里存在（防改名）。 */
assertCovers<Exclude<HandWrittenMethods, GeneratedMethods> extends never ? true : false>()
/** 生成物里的每个方法都被覆盖，或者已登记为 Go 专用（防漏接新绑定）。 */
assertCovers<Exclude<GeneratedMethods, HandWrittenMethods | GoOnlyMethods> extends never ? true : false>()
