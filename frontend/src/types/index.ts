export type LogLevel = 'info' | 'success' | 'warning' | 'error'

export interface LogChange {
  kind: string
  action: string
  key: string
  old_value?: string
  new_value?: string
  note?: string
}

export interface LogEntry {
  id: number
  timestamp: string
  level: LogLevel
  category?: string
  target?: string
  message: string
  changes?: LogChange[]
  truncated_count?: number
}

export interface AppInfo {
  name: string
  version: string
  description: string
  os: string
  arch: string
}

export type CS2LaunchServer = '' | 'perfectworld' | 'worldwide'

export interface AppSettings {
  auto_start: boolean
  minimize_to_tray: boolean
  sniff_changes: boolean
  auto_backup_on_cs2_exit: boolean
  launch_cs2_after_switch?: boolean
  cs2_launch_server?: CS2LaunchServer | string
}

export interface ActiveAccountChanges {
  accountId: string
  username: string
  hasBackup: boolean
  hasChanges: boolean
  changedCount: number
  addedCount: number
  modifiedCount: number
  deletedCount: number
  changedFiles: string[]
  fingerprint: string
}

export interface UserCardInfo {
  account_id: string
  steam64: string
  username: string
  account_name?: string
  remember_password?: boolean
  is_recent: boolean
  avatar_url: string
  notes: string
  tags?: string[]
  last_backup_at?: string
  snapshot_count?: number
}

export interface TrayActionResult {
  action: 'backup' | 'switch_account' | string
  success: boolean
  blocked: boolean
  code: string
  account_id: string
  account_name: string
  message: string
}

export type ActiveTab = 'local' | 'lan' | 'cloud'

// Snapshot types
export interface SnapshotInfo {
  id: string
  account_id: string
  created_at: string
  note: string
  pinned?: boolean
  total_files: number
  total_bytes: number
  file_hashes: Record<string, string>
  launch_options?: string
  launch_options_captured?: boolean
}

export type SteamCloudState = 'active' | 'disabled' | 'not_tracked'

export interface SteamCloudStatus {
  state: SteamCloudState | string
  cloud_tracked: boolean
  cloud_enabled: boolean
  cloud_flag_present: boolean
  remote_cache_exists: boolean
  tracked_file_count: number
  tracked_files: string[]
  has_sync_record: boolean
  summary: string
  guidance: string
}

export interface BackupLaunchOptionsMeta {
  account_id: string
  launch_options: string
  launch_options_captured: boolean
}

export interface UserRollbackInfo {
  has_rollback: boolean
  has_files_rollback: boolean
  has_launch_options: boolean
  previous_launch_options: string
}

export interface LaunchOptionsSyncAccountResult {
  account_id: string
  success: boolean
  unchanged: boolean
  old_options: string
  new_options: string
  error?: string
  changes?: LogChange[]
}

export interface LaunchOptionsSyncResult {
  options: string
  total_count: number
  success_count: number
  skipped_count: number
  failed_count: number
  results: LaunchOptionsSyncAccountResult[]
}

export const USERDATA_FILE_RESTORE_CATEGORIES = ['keys', 'convars', 'video', 'machine', 'other'] as const
export const ALL_RESTORE_CATEGORIES = ['keys', 'convars', 'video', 'machine', 'other', 'launch_options'] as const
export type RestoreCategory = (typeof ALL_RESTORE_CATEGORIES)[number]

export interface RestoreResult {
  dropped_versions: string[]
  selective: boolean
  categories: string[]
  restored_files?: string[]
  changes?: LogChange[]
  steam_cloud_status?: SteamCloudStatus
  launch_options_restored?: boolean
  launch_options_skipped?: boolean
  launch_options_value?: string
}

// Diff types
export type DiffType = 'same' | 'add' | 'del' | 'mod'

export interface DiffLine {
  type: DiffType
  old_line_num: number
  new_line_num: number
  content: string
  old_content?: string
}

export interface DiffResult {
  lines: DiffLine[]
  add_count: number
  del_count: number
  mod_count: number
}

export interface FileDiffItem {
  rel_path: string
  status: 'modified' | 'added' | 'deleted' | 'identical'
  snapshot_hash?: string
  live_hash?: string
  diff?: DiffResult
}

// Display modes (Windows EnumDisplaySettings)
export interface DisplayMode {
  width: number
  height: number
  refresh_rate: number
  bits_per_pel: number
}

// Video Config & Preset types

/**
 * CFG 来源的**唯一**清单。
 * 类型、徽标元数据、计数初值、渲染顺序都从这里派生——
 * 加一种来源只需在这里加一项，其余地方会因为类型不全而编译报错，
 * 不会出现「后端加了一档、前端漏了徽标」的漂移。
 */
export const CFG_SOURCES = ['player', 'pwa', 'fivee', 'platform', 'valve'] as const
export type CfgSource = (typeof CFG_SOURCES)[number]

export interface GameCFGFile {
  name: string
  size: number
  modified: string
  ext: string
  source: CfgSource
  read_only: boolean
}
export interface VideoConfigData {
  file_path: string
  read_only: boolean
  settings: Record<string, string>
}

export interface VideoPreset {
  id: string
  name: string
  created_at: string
  is_default: boolean
  file_path: string
  settings: Record<string, string>
}

// LAN Sharing types
export interface LANServerStatus {
  running: boolean
  url: string
  all_urls: string[]
  port: number
  share_name: string
  pin: string
  pin_enabled: boolean
  shared_count: number
  connections: number
  shared_local_ids: string[]
  shared_zip_paths: string[]
  /** 出站限速（bytes/sec），0 表示不限。 */
  rate_limit: number
  /** 只提供服务的网卡地址，空串表示全部网卡。 */
  bind_address: string
  /** 本机所有可共享的地址，与运行状态无关——界面用它填「监听网卡」的选项。 */
  available_addresses: string[]
}

export interface LANPackageInfo {
  filename: string
  path: string
  size: number
}

export interface SharedBackupItem {
  id: string
  filename: string
  size: number
  backup_name: string
  created_at: string
  contains_cfg: boolean
  contains_userdata: boolean
  is_local: boolean
  account_id?: string
}


export interface DiscoveredDevice {
  ip: string
  port: number
  name: string
  version: string
  last_seen: string
  is_manual?: boolean
}

export type RemoteBackupItem = SharedBackupItem

export interface DownloadedBackupResult {
  account_id: string
  dest_dir: string
  total_files: number
  total_bytes: number
  source_name: string
  download_time: string
}

// Crosshair types
//
// 全部按 2026-09 准星系统重构后的「整数像素制」表达。旧键（cl_crosshairgap、
// cl_crosshaircolor 等）已从游戏删除，不在类型里留位置。

/** 准星分享码容器。legacy 只读兼容，导出永远走 cs2-v1。 */
export type CrosshairFormat = 'cs2-v1' | 'legacy-v1' | 'legacy-v3' | 'legacy-v4'

export interface CrosshairRGBA {
  r: number
  g: number
  b: number
  a: number
}

export interface Crosshair {
  format: CrosshairFormat
  style: number
  follow_recoil: boolean
  dot: boolean
  t_style: boolean
  outline_mode: number
  color: CrosshairRGBA
  outline_color: CrosshairRGBA
  gap: number
  length: number
  thickness: number
  spread_limit: number
  split_dist: number
  inner_alpha: number
  outer_alpha: number
  split_ratio: number
  screen_height: number
  scope_dot_scale: number
  scope_dot_use_color: boolean
}

export interface CrosshairParsedCFG {
  crosshair: Crosshair
  found_keys: string[]
  missing_keys: string[]
  display_toggle: string
  display_toggle_present: boolean
}

/** 准星生效来源层级（与后端 internal/crosshair、internal/vcfg 保持一致）。 */
export type CrosshairSource = 'default' | 'machine_convars' | 'user_convars' | 'autoexec'

export interface CrosshairState {
  path: string
  exists: boolean
  parsed: CrosshairParsedCFG
  share_code: string
  source: CrosshairSource
  sources: Record<string, string>
  from_autoexec: boolean
  autoexec_found_keys: string[]
}

export interface CrosshairWriteReport {
  replaced_keys: string[]
  appended_keys: string[]
  commented_keys: string[]
  display_toggle: string
  preserved_toggle: boolean
  changes?: LogChange[]
}

export interface CrosshairSaveResult {
  path: string
  report: CrosshairWriteReport
  backup_path: string
  share_code: string
  created: boolean
}

export interface CrosshairPreset {
  id: string
  name: string
  description: string
  /** true = 内置职业选手预设；false = 用户自己存的。 */
  builtin: boolean
  crosshair: Crosshair
}

/** 一条准星指令，例如 `cl_crosshair_gap 4`。 */
export interface CrosshairConvar {
  key: string
  value: string
}

/** 编辑器里「看得见的键」：逐条指令 + 单行控制台串 + 分享码。 */
export interface CrosshairCommandPreview {
  lines: CrosshairConvar[]
  console: string
  share: string
}

/**
 * 样式清单，顺序与官方设置界面的下拉一致（静态在前）。
 *
 * `short` 用于十宫格里的按钮：窄窗口下每个格子只有 60px 左右，
 * 全称会折成三行把整行撑高，短名更稳；全称仍用于「当前：xxx」提示。
 */
export const CROSSHAIR_STYLES: { value: number; label: string; short: string }[] = [
  { value: 4, label: '静态十字', short: '静态十字' },
  { value: 3, label: '静态圆形', short: '静态圆形' },
  { value: 8, label: '静态方形', short: '静态方形' },
  { value: 6, label: '仅中心点', short: '仅中心点' },
  { value: 9, label: '静态四分', short: '静态四分' },
  { value: 0, label: '动态十字', short: '动态十字' },
  { value: 1, label: '动态圆形', short: '动态圆形' },
  { value: 2, label: '动态十字（经典）', short: '动态经典' },
  { value: 5, label: '静态十字（射击反馈）', short: '射击反馈' },
  { value: 7, label: '动态四分', short: '动态四分' },
]

/** 会用到动态分裂参数的样式：2 经典动态、9 静态四分。 */
export const CROSSHAIR_DYNAMIC_STYLES = [2, 9]

/**
 * 样式按几何形状分组。绘制、预览、描述三处都要用到这些分类，
 * 集中在这里定义，避免同一个集合散在多个文件里各写一份。
 */
export const CROSSHAIR_CROSS_STYLES = [0, 2, 4, 5, 7]
export const CROSSHAIR_CIRCLE_STYLES = [1, 3]
/** 圆环类几何（含静态四分的扇环），判断「准星占多大范围」时用。 */
export const CROSSHAIR_ROUND_STYLES = [1, 3, 9]
/** 静止态要用「给中心点让位」的间距、而不是用户设的 gap 的样式。 */
export const CROSSHAIR_DYNAMIC_GAP_STYLES = [0, 1]

export const CROSSHAIR_OUTLINE_MODES: { value: number; label: string }[] = [
  { value: 0, label: '无描边' },
  { value: 1, label: '完整描边' },
  { value: 2, label: '半描边' },
]

export const CROSSHAIR_SCREEN_HEIGHTS = [720, 768, 900, 960, 1080, 1440, 2160]

/** 场景预览可用的三张地图参考图。 */
export type SceneMap = 'dust2' | 'ancient' | 'nuke' | 'mirage' | 'inferno'

/** 持枪视角（Viewmodel）配置生效来源。 */
export type ViewmodelSource = 'default' | 'machine_convars' | 'user_convars' | 'autoexec'

/** 持枪视角预设分类。 */
export type ViewmodelPresetCategory = 'official' | 'pro' | 'user'

/** CS2 持枪视角的 6 个核心参数。 */
export interface ViewmodelConfig {
  fov: number
  offset_x: number
  offset_y: number
  offset_z: number
  presetpos: number
  left_handed: boolean
}

/** 三层配置聚合读取结果（default < machine_convars < user_convars < autoexec.cfg）。 */
export interface ViewmodelLoadResult {
  viewmodel: ViewmodelConfig
  sources: Record<string, string>
  from_autoexec: boolean
  autoexec_found_keys: string[]
}

/** 一次 autoexec.cfg 持枪视角受管区块写入报告。 */
export interface ViewmodelWriteReport {
  replaced_keys: string[]
  appended_keys: string[]
  commented_keys: string[]
  changes?: LogChange[]
}

/** 可整体套用的持枪视角预设（官方三档 / 职业选手 / 用户自定义）。 */
export interface ViewmodelPreset {
  id: string
  name: string
  category: ViewmodelPresetCategory
  builtin: boolean
  viewmodel: ViewmodelConfig
  note: string
}

/** 四层 Config Profile 的来源层标识。 */
export type ConfigSource =
  | 'default'
  | 'machine_convars'
  | 'user_convars'
  | 'user_keys'
  | 'autoexec'
  | 'launch_exec'
  | 'launch_cvar'

export interface ConvarEntry {
  name: string
  value: string
  raw_key?: string
  version: number
  source: ConfigSource | string
  source_file?: string
  overridden_value?: string
  overridden_source?: string
  overridden_by_cfg: boolean
  vcfg_value?: string
  vcfg_source?: string
}

export type BindingLogicKind = 'toggle' | 'incrementvar' | 'multvar' | 'hold_release' | 'state_machine'

export interface LogicStep {
  label: string
  alias_name?: string
  commands: string[]
  next_target?: string
  raw_body?: string
}

export interface BindingLogic {
  kind: BindingLogicKind | string
  summary: string
  convar?: string
  values?: string[]
  min?: string
  max?: string
  delta?: string
  factor?: string
  hold_alias?: string
  release_alias?: string
  hold_body?: string
  release_body?: string
  dispatcher_name?: string
  is_cyclic: boolean
  steps: LogicStep[]
  source_files?: string[]
  involved_aliases?: string[]
}

export interface BindingEntry {
  key: string
  raw_key: string
  action: string
  is_unbound: boolean
  source: ConfigSource | string
  source_file?: string
  overridden_action?: string
  overridden_source?: string
  overridden_by_cfg: boolean
  vcfg_action?: string
  vcfg_source?: string
  logic?: BindingLogic
}

export interface AnalogBindingEntry {
  key: string
  raw_key: string
  action: string
  source: ConfigSource | string
  source_file?: string
}

export interface AliasEntry {
  name: string
  body: string
  source: ConfigSource | string
  source_file?: string
  line: number
  overridden_body?: string
  overridden_source?: string
}

export interface ScannedCFGFile {
  path: string
  has_bom: boolean
  depth: number
  via: string
  line_count: number
}

export interface ExecIssue {
  kind: string
  target: string
  source_file: string
  line?: number
  message: string
}

export interface LaunchFlag {
  name: string
  raw: string
  value: string
}

export interface LaunchExec {
  target: string
  optional?: boolean
}

export interface LaunchConvar {
  name: string
  value: string
}

export interface ParsedLaunchOptions {
  raw: string
  flags: LaunchFlag[]
  execs: LaunchExec[]
  convars: LaunchConvar[]
  has_autoexec: boolean
}

export interface ConfigProfile {
  convars: Record<string, ConvarEntry>
  bindings: Record<string, BindingEntry>
  analog_bindings: Record<string, AnalogBindingEntry>
  aliases: Record<string, AliasEntry>
  launch_options: ParsedLaunchOptions
  files_loaded: string[]
  scanned_cfg_files: ScannedCFGFile[]
  exec_issues: ExecIssue[]
  autoexec_exists: boolean
  autoexec_in_launch_options: boolean
  autoexec_missing_launch: boolean
  autoexec_has_bom: boolean
  extra_slot_files: string[]
  ignored_files: string[]
  unbind_all_seen: boolean
}

export type DoctorSeverity = 'warning' | 'suggestion'

export type DoctorCheckStatus = 'pass' | 'info' | 'warning' | 'suggestion'

export type DoctorCategory = 'files' | 'launch' | 'compliance' | 'environment'

export type DoctorActionKind = '' | 'open_cfg' | 'launch_options' | 'open_keybinds'

export interface DoctorFinding {
  id: string
  severity: DoctorSeverity | string
  category?: DoctorCategory | string
  title: string
  detail: string
  evidence?: string[]
  action_kind: DoctorActionKind | string
  action_target: string
}

export interface DoctorCheckItem {
  id: string
  category: DoctorCategory | string
  name: string
  status: DoctorCheckStatus | string
  summary: string
  evidence: string[]
  action_kind: DoctorActionKind | string
  action_target: string
}

export interface DoctorReport {
  warning_count: number
  suggestion_count: number
  passed_count?: number
  healthy: boolean
  findings: DoctorFinding[]
  checks?: DoctorCheckItem[]
  steam_cloud_status?: SteamCloudStatus
}

export type SemanticDiffMode = 'cross_account' | 'snapshot_live' | 'snapshot_pair'
export type SemanticStatus = 'added' | 'removed' | 'modified' | 'same'

export interface SemanticConvarDiff {
  name: string
  status: SemanticStatus | string
  left_value: string
  right_value: string
  left_source: ConfigSource | string
  right_source: ConfigSource | string
  left_source_file?: string
  right_source_file?: string
  left_vcfg_value?: string
  right_vcfg_value?: string
  left_vcfg_source?: string
  right_vcfg_source?: string
  shared_autoexec_override: boolean
  underlying_vcfg_differs: boolean
}

export interface SemanticBindingDiff {
  key: string
  raw_key: string
  status: SemanticStatus | string
  left_action: string
  right_action: string
  left_is_unbound: boolean
  right_is_unbound: boolean
  left_source: ConfigSource | string
  right_source: ConfigSource | string
  left_source_file?: string
  right_source_file?: string
  left_vcfg_action?: string
  right_vcfg_action?: string
  left_vcfg_source?: string
  right_vcfg_source?: string
  left_logic?: BindingLogic
  right_logic?: BindingLogic
  shared_autoexec_override: boolean
  underlying_vcfg_differs: boolean
}

export interface SemanticLaunchOptionDiff {
  key: string
  kind: 'flag' | 'exec' | 'convar' | string
  status: SemanticStatus | string
  left_value: string
  right_value: string
}

export interface SemanticDiffSummary {
  convar_total: number
  convar_changed: number
  convar_added: number
  convar_removed: number
  convar_modified: number
  convar_same: number
  binding_total: number
  binding_changed: number
  binding_added: number
  binding_removed: number
  binding_modified: number
  binding_same: number
  launch_option_total: number
  launch_option_changed: number
  shared_autoexec_overrides: number
  underlying_vcfg_diff_count: number
}

export interface SemanticDiffReport {
  mode: SemanticDiffMode | string
  left_label: string
  right_label: string
  live_autoexec_exists: boolean
  autoexec_notice?: string
  left_launch_options_raw?: string
  right_launch_options_raw?: string
  left_aliases: Record<string, AliasEntry>
  right_aliases: Record<string, AliasEntry>
  convars: SemanticConvarDiff[]
  bindings: SemanticBindingDiff[]
  launch_options: SemanticLaunchOptionDiff[]
  summary: SemanticDiffSummary
}

export type ManagedKeybindMode = 'upsert' | 'unbind' | 'remove'

export type HandwrittenBindPosition =
  | 'before_block'
  | 'after_block'
  | 'outside_block'
  | 'included_cfg'
  | 'launch_exec'

export interface ManagedKeybindEntry {
  key: string
  raw_key: string
  action: string
  is_unbound: boolean
  line: number
}

export interface HandwrittenBindConflict {
  key: string
  raw_key: string
  kind: 'bind' | 'bindtoggle' | 'unbind' | 'unbindall' | string
  action: string
  source_file: string
  line: number
  raw: string
  position: HandwrittenBindPosition | string
  overrides: boolean
}

export interface ManagedKeybindsState {
  autoexec_path: string
  autoexec_exists: boolean
  has_managed_block: boolean
  malformed_block: boolean
  autoexec_in_launch_options: boolean
  entries: ManagedKeybindEntry[]
  conflicts: HandwrittenBindConflict[]
  handwritten_binds: HandwrittenBindConflict[]
}

export interface ManagedKeybindMutation {
  mode: ManagedKeybindMode | string
  key: string
  action: string
  previous_key: string
  unbind_previous_key: boolean
}

export interface ManagedKeybindWriteReport {
  autoexec_path: string
  backup_path?: string
  created: boolean
  entry_count: number
  removed_block: boolean
  entries: ManagedKeybindEntry[]
  conflicts: HandwrittenBindConflict[]
  changes: LogChange[]
}

export type ManagedScriptKind =
  | 'macro'
  | 'hold_release'
  | 'toggle'
  | 'incrementvar'
  | 'multvar'
  | 'state_machine'

export interface ManagedScriptStateStep {
  label: string
  commands: string[]
}

export interface ManagedScript {
  id: string
  title: string
  kind: ManagedScriptKind | string
  commands?: string[]
  press_commands?: string[]
  release_commands?: string[]
  convar?: string
  values?: string[]
  min?: string
  max?: string
  step?: string
  states?: ManagedScriptStateStep[]
  entry_action: string
  generated_aliases: string[]
  line: number
  raw_lines?: string[]
}

export interface HandwrittenAliasConflict {
  alias_name: string
  body: string
  source_file: string
  line: number
  raw: string
  position: HandwrittenBindPosition | string
  overrides: boolean
}

export interface ScriptDiagnostic {
  code: string
  severity: 'error' | 'warning' | string
  message: string
  field?: string
  details?: string[]
}

export interface ManagedScriptsState {
  autoexec_path: string
  autoexec_exists: boolean
  has_managed_block: boolean
  malformed_block: boolean
  autoexec_in_launch_options: boolean
  scripts: ManagedScript[]
  conflicts: HandwrittenAliasConflict[]
  handwritten_aliases: HandwrittenAliasConflict[]
}

export interface ManagedScriptMutation {
  script: ManagedScript
  previous_id?: string
  bind_key?: string
  unbind_old_key?: string
  allow_offline_restricted?: boolean
}

export interface ManagedScriptDeleteRequest {
  id: string
  remove_bound_keybinds: boolean
}

export interface ManagedScriptWriteReport {
  autoexec_path: string
  backup_path?: string
  created: boolean
  script_count: number
  removed_block: boolean
  scripts: ManagedScript[]
  conflicts: HandwrittenAliasConflict[]
  diagnostics: ScriptDiagnostic[]
  bound_keys_affected: string[]
  changes: LogChange[]
}

export interface ManagedConvarEntry {
  name: string
  value: string
  line: number
}

export interface ManagedConvarsState {
  autoexec_path: string
  autoexec_exists: boolean
  has_managed_block: boolean
  malformed_block: boolean
  autoexec_in_launch_options: boolean
  entries: ManagedConvarEntry[]
}

export interface ManagedConvarsMutation {
  updates?: Record<string, string>
  remove_keys?: string[]
}

export interface ManagedConvarsWriteReport {
  autoexec_path: string
  backup_path?: string
  created: boolean
  entry_count: number
  removed_block: boolean
  entries: ManagedConvarEntry[]
  changes: LogChange[]
}

export type DoctorFixKind =
  | 'double_ext_cfg'
  | 'utf8_bom'
  | 'missing_autoexec_launch'
  | 'deprecated_launch_flags'

export interface DoctorFixReport {
  fix_kind: DoctorFixKind | string
  summary: string
  fixed_items: string[]
  backup_paths: string[]
  changes: LogChange[]
}

export interface UpdateCheckResult {
  current_version: string
  latest_version: string
  has_update: boolean
  release_url: string
  release_name: string
  published_at: string
  notes_summary: string
}

export type BackupResidueCategory = 'deleted_cfg' | 'game_cfg_bak' | 'localconfig_bak'

export interface BackupResidueItem {
  path: string
  name: string
  category: BackupResidueCategory | string
  size: number
  modified_at: string
  age_days: number
}

export interface BackupResidueGroup {
  category: BackupResidueCategory | string
  label: string
  file_count: number
  total_bytes: number
}

export interface BackupResiduePreview {
  total_files: number
  total_bytes: number
  oldest_at: string
  newest_at: string
  min_age_days: number
  skipped_count: number
  groups: BackupResidueGroup[]
  items: BackupResidueItem[]
}

export interface BackupCleanupResult {
  deleted_files: number
  freed_bytes: number
  skipped_files: number
  deleted_paths: string[]
  failed_paths: string[]
}

export type SnapshotIntegrityStatus = 'ok' | 'missing' | 'tampered' | 'extra'

export interface SnapshotIntegrityFile {
  rel_path: string
  status: SnapshotIntegrityStatus | string
  expected_prefix?: string
  actual_prefix?: string
  size?: number
}

export interface SnapshotIntegrityReport {
  account_id: string
  snapshot_id: string
  healthy: boolean
  total_checked: number
  ok_count: number
  missing_count: number
  tampered_count: number
  extra_count: number
  skipped_count: number
  files: SnapshotIntegrityFile[]
}

export interface SwitchLaunchConflict {
  account_id: string
  requested_mode: string
  existing_flag: string
  existing_mode: string
  has_conflict: boolean
  launch_options: string
  message: string
}

// ---- Wave 2: External CFG & Snippet Safe Cherry-Pick Importer (B1) ----

export type CfgImportCategory =
  | 'crosshair'
  | 'viewmodel'
  | 'radar'
  | 'sensitivity'
  | 'keybinds'
  | 'scripts'
  | 'other_convars'

export type CfgImportStripCategory =
  | 'destructive'
  | 'cheat'
  | 'hardware'
  | 'automation'
  | 'removed_csgo'
  | 'unsupported'

export type CfgImportItemKind =
  | 'convar'
  | 'sharecode'
  | 'keybind'
  | 'unbind'
  | 'script'

export interface ExternalCFGFileLoadResult {
  cancelled: boolean
  file_path: string
  file_name: string
  content: string
  size_bytes: number
  has_bom: boolean
}

export interface ExternalCFGImportItem {
  id: string
  category: CfgImportCategory | string
  category_label: string
  kind: CfgImportItemKind | string
  key: string
  label: string
  value: string
  command: string
  raw_line: string
  line: number
  selected: boolean
  share_code?: string
  script?: ManagedScript
}

export interface ExternalCFGStrippedItem {
  category: CfgImportStripCategory | string
  category_label: string
  command: string
  raw_line: string
  line: number
  reason: string
}

export interface ExternalCFGCategorySummary {
  category: CfgImportCategory | string
  label: string
  total_count: number
  selected_count: number
}

export interface ExternalCFGImportPreview {
  items: ExternalCFGImportItem[]
  stripped_items: ExternalCFGStrippedItem[]
  categories: ExternalCFGCategorySummary[]
  detected_share_code?: string
  autoexec_path: string
  autoexec_exists: boolean
  before_text: string
  after_text: string
  diff?: DiffResult
  selected_count: number
  total_safe_count: number
  stripped_count: number
  has_changes: boolean
  cs2_running: boolean
  warnings: string[]
}

export interface ExternalCFGApplyRequest {
  raw_text: string
  selected_ids: string[]
  use_selection: boolean
  source_name?: string
}

export interface ExternalCFGApplyResult {
  autoexec_path: string
  backup_path?: string
  created: boolean
  applied_count: number
  skipped_count: number
  stripped_count: number
  applied_categories: string[]
  applied_items: ExternalCFGImportItem[]
  diff?: DiffResult
  cs2_running: boolean
  changes: LogChange[]
  warnings: string[]
}

// ---- Wave 2: Multi-Scene Profiles, Smurf Clone & Netcafe Temp Mode (B2) ----

export interface ScenePresetSuggestion {
  key: string
  name: string
  description: string
  icon: string
}

export interface SceneProfile {
  id: string
  name: string
  description: string
  icon: string
  source_account_id?: string
  created_at: string
  updated_at: string
  has_autoexec: boolean
  has_video: boolean
  video_read_only: boolean
  has_launch_options: boolean
  launch_options?: string
  has_userdata_730: boolean
  userdata_730_files: string[]
  autoexec_bytes?: number
  video_bytes?: number
  included_components: string[]
}

export interface SaveSceneRequest {
  id?: string
  name: string
  description?: string
  icon?: string
  account_id?: string
  include_autoexec: boolean
  include_video: boolean
  include_launch_options: boolean
  include_userdata_730: boolean
}

export interface ApplySceneRequest {
  profile_id: string
  account_id?: string
  apply_autoexec: boolean
  apply_video: boolean
  apply_launch_options: boolean
  apply_userdata_730: boolean
}

export interface ApplySceneResult {
  profile_id: string
  profile_name: string
  account_id?: string
  rollback_snapshot_id?: string
  autoexec_backup_path?: string
  autoexec_applied: boolean
  video_applied: boolean
  video_read_only_kept: boolean
  launch_options_applied: boolean
  launch_options_value?: string
  userdata_730_applied: boolean
  userdata_730_files: string[]
  applied_components: string[]
}

export interface SmurfCloneRequest {
  source_account_id: string
  target_account_ids: string[]
  categories: string[]
  preserve_target_video: boolean
}

export interface SmurfCloneTargetResult {
  target_account_id: string
  success: boolean
  rollback_snapshot_id?: string
  copied_count: number
  restored_files: string[]
  launch_options_restored: boolean
  launch_options_skipped: boolean
  error?: string
}

export interface SmurfCloneResult {
  source_account_id: string
  source_snapshot_id?: string
  categories: string[]
  preserve_target_video: boolean
  total_targets: number
  success_count: number
  failed_count: number
  results: SmurfCloneTargetResult[]
}

export type NetcafeSourceType = 'zip' | 'backup'

export interface NetcafeSessionStatus {
  active: boolean
  session_id?: string
  target_account_id?: string
  source_type?: NetcafeSourceType | string
  source_label?: string
  source_id?: string
  temp_imported_source_id?: string
  started_at?: string
  baseline_had_730: boolean
  baseline_had_cfg: boolean
  baseline_video_read_only: boolean
  baseline_cfg_inventory: string[]
  added_cfg_files: string[]
  applied_userdata_730: boolean
  applied_cfg_count: number
  launch_options_modified: boolean
  baseline_launch_options?: string
  applied_launch_options?: string
}

export interface EnterNetcafeRequest {
  target_account_id: string
  source_type?: NetcafeSourceType | string
  zip_path?: string
  source_backup_id?: string
  apply_userdata_730: boolean
  apply_game_cfg: boolean
  apply_launch_options: boolean
}

export interface ExitNetcafeRequest {
  delete_temp_import: boolean
  skip_launch_options?: boolean
}

export interface ExitNetcafeResult {
  session_id: string
  target_account_id: string
  restored_userdata_730: boolean
  restored_cfg_files: string[]
  deleted_cfg_files: string[]
  restored_launch_options: boolean
  restored_launch_options_value?: string
  deleted_temp_import_id?: string
  warnings: string[]
}

// ---- Wave 2: Demo Manager (B3) ----

export type DemoFolder = 'replays' | 'csgo'

export interface DemoFileInfo {
  name: string
  rel_path: string
  folder: DemoFolder | string
  size_bytes: number
  has_info_sidecar: boolean
  info_size_bytes: number
  mod_time: string
  age_days: number
}

export interface DemoScanReport {
  items: DemoFileInfo[]
  total_count: number
  total_bytes: number
  replays_dir: string
  csgo_dir: string
  skipped_symlinks: number
}

export interface DemoDeleteResult {
  deleted_count: number
  sidecars_deleted: number
  freed_bytes: number
  skipped_symlinks: number
  deleted_rel_paths: string[]
  skipped_rel_paths: string[]
  failed_rel_paths: string[]
}

// ---- Wave 2: WebDAV Cloud Snapshot Sync (B4) ----

export type WebDAVSyncDirection = 'push' | 'pull' | 'both'

export interface WebDAVConfigView {
  enabled: boolean
  endpoint_url: string
  remote_path: string
  username: string
  has_password: boolean
  allow_insecure_http: boolean
  last_sync_at: string
  last_sync_summary: string
}

export interface WebDAVSaveConfigRequest {
  enabled: boolean
  endpoint_url: string
  remote_path: string
  username: string
  password?: string
  clear_password?: boolean
  allow_insecure_http: boolean
}

export interface WebDAVConnectionTestResult {
  success: boolean
  status_code: number
  remote_path_exists: boolean
  latency_ms: number
  server?: string
  message: string
}

export interface WebDAVSyncItem {
  account_id: string
  snapshot_id: string
  created_at?: string
  note?: string
  manifest_sha256?: string
  zip_size?: number
  total_files?: number
  remote_file?: string
  device_name?: string
}

export interface WebDAVSyncConflict {
  account_id: string
  snapshot_id: string
  local_created_at?: string
  remote_created_at?: string
  local_manifest_sha256: string
  remote_manifest_sha256: string
  action: string
  preserved_id?: string
  remote_file?: string
  reason: string
}

export interface WebDAVSyncPreview {
  local_total: number
  remote_total: number
  to_upload: WebDAVSyncItem[]
  to_download: WebDAVSyncItem[]
  skipped_count: number
  conflicts: WebDAVSyncConflict[]
  checked_at: string
}

export interface WebDAVSyncResult {
  direction: WebDAVSyncDirection | string
  started_at: string
  completed_at: string
  uploaded: WebDAVSyncItem[]
  downloaded: WebDAVSyncItem[]
  skipped_count: number
  conflicts: WebDAVSyncConflict[]
  uploaded_bytes: number
  downloaded_bytes: number
  summary: string
}
