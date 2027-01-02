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
  CrosshairConvar,
  CrosshairCommandPreview,
  ViewmodelConfig,
  ViewmodelLoadResult,
  ViewmodelWriteReport,
  ViewmodelPreset,
  ConfigProfile,
  DoctorReport,
  SemanticDiffReport,
  ManagedKeybindEntry,
  ManagedKeybindsState,
  ManagedKeybindMutation,
  ManagedKeybindWriteReport,
  ManagedScript,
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
  BackupResidueCategory,
  BackupResidueGroup,
  BackupResidueItem,
  BackupResiduePreview,
  BackupCleanupResult,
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
  WebDAVSyncPreview,
  WebDAVSyncResult,
} from '../types'
import {
  mockUsers,
  createMockGameCFGFiles,
  createMockUserCFGFiles,
  createMockSnapshots,
} from '../mocks/data'

/**
 * Browser-preview fallback state and mock implementations.
 *
 * Loaded lazily via dynamic `import('./wailsMock')` only when the Wails
 * desktop runtime binding is unavailable or falls back. Keep this module
 * completely decoupled from `./wails` to avoid circular dependencies and
 * keep `../mocks/data` out of the main desktop production chunk.
 */

export const mockGetAppInfo = (): AppInfo => ({
  name: 'CS2 Config Backup & Sync',
  version: 'dev',
  description: 'CS2 个人配置备份与局域网同步工具',
  os: 'browser',
  arch: 'x64',
})

export const mockGetLogs = (): LogEntry[] => {
  const now = new Date().toTimeString().split(' ')[0]
  return [
    {
      id: 1,
      timestamp: now,
      level: 'info',
      message: '系统前端界面初始化完成',
    },
    {
      id: 2,
      timestamp: now,
      level: 'success',
      category: 'crosshair',
      target: 'game/csgo/cfg/autoexec.cfg',
      message: '已更新 autoexec.cfg：原位替换 2 项，追加 1 项，注释旧键 1 项（准星开关保留为 1）',
      changes: [
        { kind: 'convar', action: 'replace', key: 'cl_crosshair_gap', old_value: '-3', new_value: '-2' },
        { kind: 'convar', action: 'replace', key: 'cl_crosshair_length', old_value: '2', new_value: '3' },
        { kind: 'convar', action: 'add', key: 'cl_crosshair_t', new_value: '0' },
        { kind: 'convar', action: 'comment', key: 'cl_crosshairgap', old_value: '-3', note: '已废弃（CS2 2026-09 删除），改用 cl_crosshair_gap' },
      ],
    },
    {
      id: 3,
      timestamp: now,
      level: 'success',
      category: 'restore',
      target: '123456789/20261104_183000',
      message: '账号 [123456789] 已选择性还原到版本 [20261104_183000] (范围: keys, convars)',
      changes: [
        { kind: 'convar', action: 'replace', key: 'sensitivity', old_value: '1.35', new_value: '1.20', note: 'local/cfg/cs2_user_convars_0_slot0.vcfg' },
        { kind: 'bind', action: 'replace', key: 'bind MWHEELDOWN', old_value: 'invnext', new_value: '+jump', note: 'local/cfg/cs2_user_keys_0_slot0.vcfg' },
        { kind: 'file', action: 'skip', key: 'local/cfg/cs2_video.txt', note: '未勾选分类 (video)，保留目标现值' },
      ],
    },
  ]
}

export const mockGetSteamPath = (): string => {
  return localStorage.getItem('cs2_mock_steam_path') || 'C:\\Steam'
}

export const mockSetSteamPath = (path: string): void => {
  localStorage.setItem('cs2_mock_steam_path', path)
}

export const mockDetectSteamPath = (): string => {
  return 'C:\\Program Files (x86)\\Steam'
}

export const mockSelectSteamDirectory = (): string => {
  return prompt('请输入本地 Steam 安装目录路径:', 'C:\\Steam') || ''
}

const mockUserTags: Record<string, string[]> = Object.fromEntries(
  mockUsers.map((u) => [u.account_id, [...(u.tags || [])]]),
)

export const mockGetUsers = (): UserCardInfo[] =>
  mockUsers.map((u) => ({
    ...u,
    tags: [...(mockUserTags[u.account_id] ?? u.tags ?? [])],
  }))

export const mockSaveUserTags = (accountID: string, tags: string[]): string[] => {
  const seen = new Set<string>()
  const normalized: string[] = []
  for (const raw of tags || []) {
    const trimmed = String(raw || '').trim()
    if (!trimmed) continue
    const clipped = [...trimmed].slice(0, 16).join('')
    const key = clipped.toLowerCase()
    if (seen.has(key)) continue
    seen.add(key)
    normalized.push(clipped)
    if (normalized.length >= 6) break
  }
  mockUserTags[accountID] = normalized
  return [...normalized]
}

let mockDownloadedRemoteBackups: UserCardInfo[] = []

export const mockGetRemoteBackups = (): UserCardInfo[] => {
  return JSON.parse(JSON.stringify(mockDownloadedRemoteBackups))
}

export const mockDeleteRemoteBackup = (remoteID: string): void => {
  mockDownloadedRemoteBackups = mockDownloadedRemoteBackups.filter((item) => item.account_id !== remoteID)
}

export const mockSaveUserNote = (accountID: string, note: string): void => {
  const notes = JSON.parse(localStorage.getItem('cs2_mock_notes') || '{}')
  notes[accountID] = note
  localStorage.setItem('cs2_mock_notes', JSON.stringify(notes))
}

export const mockGetBackupPath = (): string => {
  return localStorage.getItem('cs2_mock_backup_path') || 'backup'
}

export const mockSetBackupPath = (path: string): void => {
  localStorage.setItem('cs2_mock_backup_path', path)
}

export const mockSelectBackupDirectory = (): string => {
  return prompt('请输入备份存放目录路径:', 'D:\\CS2_Backups') || ''
}

export const mockOpenPathInExplorer = (path: string): void => {
  console.log(`[Mock] Opened path in Explorer: ${path}`)
}

export const mockGetCS2CFGPath = (): string => {
  return 'C:\\Steam\\steamapps\\common\\Counter-Strike Global Offensive\\game\\csgo\\cfg'
}

export const mockGetCS2Path = (): string => {
  return localStorage.getItem('cs2_mock_cs2_path') || ''
}

export const mockSetCS2Path = (path: string): void => {
  if (path.trim()) localStorage.setItem('cs2_mock_cs2_path', path.trim())
  else localStorage.removeItem('cs2_mock_cs2_path')
}

export const mockBackupUser = (accountID: string): void => {
  const backed = JSON.parse(localStorage.getItem('cs2_mock_backed_up_users') || '[]')
  if (!backed.includes(accountID)) {
    backed.push(accountID)
    localStorage.setItem('cs2_mock_backed_up_users', JSON.stringify(backed))
  }
}

export const mockCheckActiveAccountChanges = (): ActiveAccountChanges => ({
  accountId: '',
  username: '',
  hasBackup: false,
  hasChanges: false,
  changedCount: 0,
  addedCount: 0,
  modifiedCount: 0,
  deletedCount: 0,
  changedFiles: [],
  fingerprint: '',
})

const MOCK_APP_SETTINGS_KEY = 'cs2_mock_app_settings'
const createBaseAppSettings = (): AppSettings => ({
  auto_start: false,
  minimize_to_tray: true,
  sniff_changes: true,
  auto_backup_on_cs2_exit: true,
})

export const mockGetAppSettings = (): AppSettings => {
  try {
    const raw = localStorage.getItem(MOCK_APP_SETTINGS_KEY)
    if (raw) {
      return { ...createBaseAppSettings(), ...JSON.parse(raw) }
    }
  } catch {
    // ignore corrupted preview storage
  }
  return createBaseAppSettings()
}

export const mockSaveAppSettings = (cfg: AppSettings): void => {
  localStorage.setItem(MOCK_APP_SETTINGS_KEY, JSON.stringify(cfg))
}

export const mockBackupGameCFG = (mode: string, selectedFiles: string[] = []): number => {
  return mode === 'custom' ? 2 : (mode === 'selected' ? selectedFiles.length : 5)
}

export const mockSelectCFGFiles = (): string[] => {
  return ['C:\\Steam\\steamapps\\common\\Counter-Strike Global Offensive\\game\\csgo\\cfg\\autoexec.cfg']
}

export const mockGetGameCFGFiles = (): GameCFGFile[] => {
  return mergeMockCreated(createMockGameCFGFiles(), 'game_cfg')
}

export const mockGetUserCFGFiles = (accountID: string): GameCFGFile[] => {
  return mergeMockCreated(createMockUserCFGFiles(), accountID)
}

export const mockGetBackedUpAccounts = (): string[] => {
  return JSON.parse(localStorage.getItem('cs2_mock_backed_up_users') || '["123456789"]')
}

export const mockGetSnapshots = (accountID: string): SnapshotInfo[] => {
  const key = `cs2_mock_snapshots_${accountID}`
  const cached = localStorage.getItem(key)
  if (cached) {
    return JSON.parse(cached)
  }
  return createMockSnapshots(accountID)
}

export const mockCreateSnapshot = (accountID: string, note: string): SnapshotInfo => {
  const key = `cs2_mock_snapshots_${accountID}`
  const existing: SnapshotInfo[] = JSON.parse(localStorage.getItem(key) || '[]')
  const newSnap: SnapshotInfo = {
    id: new Date().toISOString().replace(/[-:T]/g, '').slice(0, 15),
    account_id: accountID,
    created_at: new Date().toISOString(),
    note: note || '用户手动快照',
    total_files: 3,
    total_bytes: 8420,
    file_hashes: {},
  }
  existing.unshift(newSnap)
  localStorage.setItem(key, JSON.stringify(existing))
  return newSnap
}

export const mockDeleteSnapshot = (accountID: string, snapshotID: string): void => {
  const key = `cs2_mock_snapshots_${accountID}`
  const existing: SnapshotInfo[] = JSON.parse(localStorage.getItem(key) || '[]')
  const filtered = existing.filter((s) => s.id !== snapshotID)
  localStorage.setItem(key, JSON.stringify(filtered))
}

export const mockUpdateSnapshotNote = (accountID: string, snapshotID: string, note: string): SnapshotInfo => {
  const key = `cs2_mock_snapshots_${accountID}`
  const existing: SnapshotInfo[] = JSON.parse(localStorage.getItem(key) || '[]')
  const list = existing.length > 0 ? existing : createMockSnapshots(accountID)
  const target = list.find((s) => s.id === snapshotID)
  if (!target) {
    throw new Error(`快照 ${snapshotID} 不存在`)
  }
  target.note = note.trim()
  localStorage.setItem(key, JSON.stringify(list))
  return { ...target }
}

export const mockToggleSnapshotPin = (accountID: string, snapshotID: string): SnapshotInfo => {
  const key = `cs2_mock_snapshots_${accountID}`
  const existing: SnapshotInfo[] = JSON.parse(localStorage.getItem(key) || '[]')
  const list = existing.length > 0 ? existing : createMockSnapshots(accountID)
  const target = list.find((s) => s.id === snapshotID)
  if (!target) {
    throw new Error(`快照 ${snapshotID} 不存在`)
  }
  target.pinned = !target.pinned
  localStorage.setItem(key, JSON.stringify(list))
  return { ...target }
}

export const mockCompareSnapshot = (): FileDiffItem[] => [
  {
    rel_path: 'local/cfg/cs2_video.txt',
    status: 'modified',
    diff: {
      lines: [
        { type: 'same', old_line_num: 1, new_line_num: 1, content: '"VideoConfig"' },
        { type: 'same', old_line_num: 2, new_line_num: 2, content: '{' },
        { type: 'mod', old_line_num: 3, new_line_num: 3, content: '\t"setting.csm_quality_level"\t\t"3"', old_content: '\t"setting.csm_quality_level"\t\t"1"' },
        { type: 'same', old_line_num: 4, new_line_num: 4, content: '\t"setting.defaultres"\t\t"1920"' },
        { type: 'same', old_line_num: 5, new_line_num: 5, content: '\t"setting.defaultresheight"\t\t"1080"' },
        { type: 'add', old_line_num: 0, new_line_num: 6, content: '\t"setting.high_dpi"\t\t"1"' },
        { type: 'same', old_line_num: 6, new_line_num: 7, content: '}' },
      ],
      add_count: 1,
      del_count: 0,
      mod_count: 1,
    },
  },
  {
    rel_path: 'local/cfg/cs2_user_keys_0_slot0.vcfg',
    status: 'identical',
    diff: {
      lines: [
        { type: 'same', old_line_num: 1, new_line_num: 1, content: '"config"' },
        { type: 'same', old_line_num: 2, new_line_num: 2, content: '{' },
        { type: 'same', old_line_num: 3, new_line_num: 3, content: '\t"bindings"' },
        { type: 'same', old_line_num: 4, new_line_num: 4, content: '\t{' },
        { type: 'same', old_line_num: 5, new_line_num: 5, content: '\t\t"w"\t\t"+forward"' },
        { type: 'same', old_line_num: 6, new_line_num: 6, content: '\t}' },
        { type: 'same', old_line_num: 7, new_line_num: 7, content: '}' },
      ],
      add_count: 0,
      del_count: 0,
      mod_count: 0,
    },
  },
]

export const mockComputeTextDiff = (): DiffResult => ({
  lines: [],
  add_count: 0,
  del_count: 0,
  mod_count: 0,
})

let mockSteamRunning = false
let mockCS2Running = false
const mockLaunchOptions: Record<string, string> = {
  '123456789': '-novid -noreflex +fps_max 0',
}

export const mockIsSteamRunning = (): boolean => mockSteamRunning
export const mockIsCS2Running = (): boolean => mockCS2Running
export const mockShutdownSteam = (): void => {
  mockSteamRunning = false
}
export const mockStartSteam = (): void => {
  mockSteamRunning = true
}
export const mockSwitchSteamAccount = (): void => {
  mockSteamRunning = true
}
export const mockGetLaunchOptions = (accountID: string): string => mockLaunchOptions[accountID] || ''
export const mockSetLaunchOptions = (accountID: string, options: string): void => {
  mockLaunchOptions[accountID] = options
}
export const mockSyncLaunchOptions = (accountIDs: string[], options: string): LaunchOptionsSyncResult => {
  const sanitized = options.replace(/\s+/g, ' ').trim()
  const unique = [...new Set(accountIDs.filter((id) => id && id !== 'game_cfg'))]
  let successCount = 0
  let skippedCount = 0
  const results = unique.map((accountID) => {
    const oldVal = (mockLaunchOptions[accountID] || '').replace(/\s+/g, ' ').trim()
    if (oldVal === sanitized) {
      skippedCount++
      return {
        account_id: accountID,
        success: true,
        unchanged: true,
        old_options: oldVal,
        new_options: sanitized,
      }
    }
    mockLaunchOptions[accountID] = sanitized
    successCount++
    return {
      account_id: accountID,
      success: true,
      unchanged: false,
      old_options: oldVal,
      new_options: sanitized,
    }
  })
  return {
    options: sanitized,
    total_count: unique.length,
    success_count: successCount,
    skipped_count: skippedCount,
    failed_count: 0,
    results,
  }
}

export const mockGetBackedUpLaunchOptions = (): BackupLaunchOptionsMeta[] =>
  mockGetBackedUpAccounts().map((accountID) => ({
    account_id: accountID,
    launch_options: mockLaunchOptions[accountID] || '',
    launch_options_captured: true,
  }))

export const mockGetUserRollbackInfo = (_accountID: string): UserRollbackInfo => ({
  has_rollback: false,
  has_files_rollback: false,
  has_launch_options: false,
  previous_launch_options: '',
})

// Video Settings and Presets mock state & implementations

const mockVideoConfig: Record<string, VideoConfigData> = {
  '123456789': {
    file_path: 'C:\\Program Files (x86)\\Steam\\userdata\\123456789\\730\\local\\cfg\\cs2_video.txt',
    read_only: false,
    settings: {
      Version: '16',
      VendorID: '4318',
      DeviceID: '9373',
      'setting.defaultres': '1280',
      'setting.defaultresheight': '960',
      'setting.aspectratiomode': '0',
      'setting.fullscreen': '1',
      'setting.nowindowborder': '0',
      'setting.fullscreen_min_on_focus_loss': '1',
      'setting.monitor_index': '0',
      'setting.high_dpi': '0',
      'setting.refreshrate_numerator': '240',
      'setting.refreshrate_denominator': '1',
      'setting.cpu_level': '0',
      'setting.gpu_level': '0',
      'setting.gpu_mem_level': '0',
      'setting.msaa_samples': '4',
      'setting.r_csgo_cmaa_enable': '0',
      'setting.videocfg_fsr_detail': '0',
      'setting.r_texturefilteringquality': '1',
      'setting.r_low_latency': '1',
      'setting.mat_vsync': '0',
      'setting.videocfg_ao_detail': '0',
      'setting.videocfg_dynamic_shadows': '1',
      'setting.videocfg_shadow_quality': '1',
      'setting.videocfg_particle_detail': '0',
      'setting.videocfg_texture_detail': '0',
      'setting.shaderquality': '0',
      'setting.videocfg_hdr_detail': '3',
    },
  },
}

let mockPresets: VideoPreset[] = [
  {
    id: 'preset_default_competitive',
    name: '默认画质预设 (1280×960)',
    created_at: '2026-11-04 18:00:00',
    is_default: true,
    file_path: 'config/video_presets/preset_default_competitive.txt',
    settings: { ...mockVideoConfig['123456789'].settings },
  },
]

export const mockGetVideoSettings = (accountID: string): VideoConfigData => {
  if (!mockVideoConfig[accountID]) {
    mockVideoConfig[accountID] = {
      file_path: `C:\\Steam\\userdata\\${accountID}\\730\\local\\cfg\\cs2_video.txt`,
      read_only: false,
      settings: { ...mockVideoConfig['123456789'].settings },
    }
  }
  return JSON.parse(JSON.stringify(mockVideoConfig[accountID]))
}

export const mockSaveVideoSettings = (
  accountID: string,
  settings: Record<string, string>,
  readOnly: boolean
): void => {
  if (!mockVideoConfig[accountID]) {
    mockVideoConfig[accountID] = {
      file_path: `C:\\Steam\\userdata\\${accountID}\\730\\local\\cfg\\cs2_video.txt`,
      read_only: readOnly,
      settings: { ...settings },
    }
  } else {
    mockVideoConfig[accountID].settings = { ...mockVideoConfig[accountID].settings, ...settings }
    mockVideoConfig[accountID].read_only = readOnly
  }
}

export const mockGetDisplayModes = (): DisplayMode[] => [
  { width: 1920, height: 1080, refresh_rate: 240, bits_per_pel: 32 },
  { width: 1920, height: 1080, refresh_rate: 144, bits_per_pel: 32 },
  { width: 1920, height: 1080, refresh_rate: 60, bits_per_pel: 32 },
  { width: 1280, height: 960, refresh_rate: 240, bits_per_pel: 32 },
  { width: 1280, height: 960, refresh_rate: 144, bits_per_pel: 32 },
  { width: 1024, height: 768, refresh_rate: 144, bits_per_pel: 32 },
]

export const mockSelectVideoConfigFile = (): string => 'C:\\Downloads\\pro_video.txt'

export const mockImportVideoPreset = (
  name: string,
  setAsDefault: boolean
): VideoPreset => {
  const id = `preset_${Date.now()}`
  if (setAsDefault) {
    mockPresets.forEach((p) => (p.is_default = false))
  }
  const newPreset: VideoPreset = {
    id,
    name: name || '导入预设',
    created_at: new Date().toLocaleString(),
    is_default: setAsDefault,
    file_path: `config/video_presets/${id}.txt`,
    settings: { ...mockVideoConfig['123456789'].settings },
  }
  mockPresets.push(newPreset)
  return newPreset
}

export const mockSaveAsVideoPreset = (
  accountID: string,
  name: string,
  setAsDefault: boolean
): VideoPreset => {
  const id = `preset_${Date.now()}`
  if (setAsDefault) {
    mockPresets.forEach((p) => (p.is_default = false))
  }
  const cfg = mockGetVideoSettings(accountID)
  const newPreset: VideoPreset = {
    id,
    name: name || `账号 ${accountID} 预设`,
    created_at: new Date().toLocaleString(),
    is_default: setAsDefault,
    file_path: `config/video_presets/${id}.txt`,
    settings: { ...cfg.settings },
  }
  mockPresets.push(newPreset)
  return newPreset
}

export const mockGetVideoPresets = (): VideoPreset[] => {
  return JSON.parse(JSON.stringify(mockPresets))
}

export const mockSetDefaultVideoPreset = (presetID: string): void => {
  mockPresets.forEach((p) => {
    p.is_default = p.id === presetID
  })
}

export const mockDeleteVideoPreset = (presetID: string): void => {
  mockPresets = mockPresets.filter((p) => p.id !== presetID)
}

export const mockApplyVideoPreset = (
  accountID: string,
  presetID: string,
  setReadOnly: boolean
): void => {
  const p = mockPresets.find((x) => x.id === presetID)
  if (!p) throw new Error(`预设不存在: ${presetID}`)
  mockSaveVideoSettings(accountID, p.settings, setReadOnly)
}

export const mockApplyDefaultVideoPreset = (
  accountID: string,
  setReadOnly: boolean
): void => {
  const p = mockPresets.find((x) => x.is_default) || mockPresets[0]
  if (!p) throw new Error('未设置默认预设')
  mockSaveVideoSettings(accountID, p.settings, setReadOnly)
}

// LAN Sharing mock state & implementations

let mockLANStatus: LANServerStatus = {
  running: false,
  url: 'http://192.168.1.100:8765',
  all_urls: ['http://192.168.1.100:8765'],
  port: 8765,
  share_name: 'CS2-DESKTOP-LAN',
  pin: '839201',
  pin_enabled: false,
  shared_count: 1,
  connections: 0,
  shared_local_ids: ['123456789'],
  shared_zip_paths: [],
  rate_limit: 0,
  bind_address: '',
  available_addresses: [],
}

let mockLANPackages: LANPackageInfo[] = [
  {
    filename: 'CS2Backup_ZywOo_20261104.zip',
    path: 'backup/lan_packages/CS2Backup_ZywOo_20261104.zip',
    size: 4520384,
  },
]

export const mockStartLANServer = (port: number, name: string): void => {
  mockLANStatus.running = true
  mockLANStatus.port = port || 8765
  mockLANStatus.share_name = name || 'CS2-DEV-LAN'
  mockLANStatus.url = `http://192.168.1.100:${mockLANStatus.port}`
  mockLANStatus.all_urls = [mockLANStatus.url]
}

export const mockSetLANBindAddress = (addr: string): void => {
  mockLANStatus.bind_address = addr
}

export const mockSetLANRateLimit = (bytesPerSec: number): void => {
  mockLANStatus.rate_limit = bytesPerSec
}

export const mockRestoreVersionSelective = (categories: string[]): RestoreResult => {
  const normalized = categories.length > 0 ? categories : ['keys', 'convars', 'video', 'machine', 'other']
  return {
    dropped_versions: [],
    selective: normalized.length > 0 && normalized.length < 5,
    categories: normalized,
    steam_cloud_status: {
      state: 'active',
      cloud_tracked: true,
      cloud_enabled: true,
      cloud_flag_present: false,
      remote_cache_exists: true,
      tracked_file_count: 2,
      tracked_files: ['cfg/cs2_user_convars_0_slot0.vcfg', 'cfg/cs2_user_keys_0_slot0.vcfg'],
      has_sync_record: true,
      summary: '已开启 Steam 云同步，正在同步 2 个 CS2 配置文件',
      guidance: '还原配置后首次启动 CS2 如弹出 Steam 云冲突提示，请选择「上传本地文件」，避免云端旧配置覆盖本地设置。',
    },
  }
}

export const mockStopLANServer = (): void => {
  mockLANStatus.running = false
}

export const mockGetLANServerStatus = (): LANServerStatus => {
  return JSON.parse(JSON.stringify(mockLANStatus))
}

export const mockToggleLANPin = (enabled: boolean): void => {
  mockLANStatus.pin_enabled = enabled
}

export const mockRegenerateLANPin = (): string => {
  const randomPIN = Math.floor(100000 + Math.random() * 900000).toString()
  mockLANStatus.pin = randomPIN
  return randomPIN
}

export const mockSetLANSharedBackups = (accountIDs: string[], zipPaths: string[]): void => {
  mockLANStatus.shared_local_ids = [...accountIDs]
  mockLANStatus.shared_zip_paths = [...zipPaths]
  mockLANStatus.shared_count = accountIDs.length + zipPaths.length
}

export const mockCreateLANPackage = (
  accountID: string,
  name: string
): string => {
  const filename = `CS2Backup_${name || accountID}_${Date.now()}.zip`
  const pkgPath = `backup/lan_packages/${filename}`
  mockLANPackages.unshift({
    filename,
    path: pkgPath,
    size: 3200000,
  })
  if (!mockLANStatus.shared_zip_paths.includes(pkgPath)) {
    mockLANStatus.shared_zip_paths.push(pkgPath)
    mockLANStatus.shared_count++
  }
  return pkgPath
}

export const mockGetLANPackages = (): LANPackageInfo[] => {
  return JSON.parse(JSON.stringify(mockLANPackages))
}

export const mockExportPortablePackage = (
  accountID: string,
  name: string,
  includeCfg: boolean,
  includeUserdata: boolean
): string => {
  if (!includeCfg && !includeUserdata) {
    throw new Error('至少需要包含 Userdata 或全局游戏 CFG 中的一项')
  }
  const filename = `CS2Backup_${name || accountID || 'portable'}_${Date.now()}.zip`
  return `C:\\Exports\\${filename}`
}

export const mockImportPortablePackage = (): DownloadedBackupResult => {
  const timestamp = new Date().toISOString().replace(/[-:T.]/g, '').slice(0, 15)
  const accountID = `remote_${timestamp}`
  const downloadTime = new Date().toLocaleString()
  mockDownloadedRemoteBackups.unshift({
    account_id: accountID,
    steam64: '',
    username: '来自其它设备的备份 (本地导入)',
    avatar_url: '',
    notes: `来源设备: 本地导入 (下载时间: ${downloadTime})`,
    is_recent: false,
  })
  return {
    account_id: accountID,
    dest_dir: `backup/userdata_backup/${accountID}`,
    total_files: 6,
    total_bytes: 128000,
    source_name: '本地导入',
    download_time: downloadTime,
  }
}

export const mockDeleteLANPackage = (zipPath: string): void => {
  mockLANPackages = mockLANPackages.filter((pkg) => pkg.path !== zipPath)
  mockLANStatus.shared_zip_paths = mockLANStatus.shared_zip_paths.filter((p) => p !== zipPath)
  mockLANStatus.shared_count = mockLANStatus.shared_local_ids.length + mockLANStatus.shared_zip_paths.length
}

// UDP Discovery & Remote Backup Sync mocks

const mockDiscoveredDevices: DiscoveredDevice[] = [
  {
    ip: '192.168.1.108',
    port: 8765,
    name: 'ZywOo-Gaming-Laptop',
    version: '2.0.0',
    last_seen: new Date().toISOString(),
    is_manual: false,
  },
  {
    ip: '192.168.1.115',
    port: 8765,
    name: 's1mple-Desktop-PC',
    version: '2.0.0',
    last_seen: new Date().toISOString(),
    is_manual: false,
  },
]

const mockRemoteBackups: RemoteBackupItem[] = [
  {
    id: 'mock_remote_1',
    filename: 'CS2Backup_ZywOo_20261104.zip',
    size: 2850000,
    backup_name: '职业竞技配置 (ZywOo)',
    created_at: new Date().toISOString(),
    contains_cfg: true,
    contains_userdata: true,
    is_local: false,
    account_id: '123456789',
  },
  {
    id: 'mock_remote_2',
    filename: 'CS2Backup_Local_666000333.zip',
    size: 1420000,
    backup_name: '日常排位个人配置',
    created_at: new Date().toISOString(),
    contains_cfg: true,
    contains_userdata: false,
    is_local: true,
    account_id: '666000333',
  },
]

export const mockGetDiscoveredDevices = (): DiscoveredDevice[] => {
  return JSON.parse(JSON.stringify(mockDiscoveredDevices))
}

export const mockAddManualDevice = (ip: string, port: number): void => {
  mockDiscoveredDevices.unshift({
    ip,
    port,
    name: `手动添加设备 (${ip}:${port})`,
    version: 'manual',
    last_seen: new Date().toISOString(),
    is_manual: true,
  })
}

export const mockRemoveManualDevice = (ip: string, port: number): void => {
  const idx = mockDiscoveredDevices.findIndex((d) => d.is_manual && d.ip === ip && d.port === port)
  if (idx >= 0) {
    mockDiscoveredDevices.splice(idx, 1)
  }
}

export const mockConnectRemoteDevice = (pin: string): RemoteBackupItem[] => {
  if (pin && pin !== '123456' && pin !== '666888') {
    throw new Error('PIN 码错误，无法连接到该设备')
  }
  return JSON.parse(JSON.stringify(mockRemoteBackups))
}

export const mockDownloadRemoteBackup = (ip: string): DownloadedBackupResult => {
  const timestamp = new Date().toISOString().replace(/[-:T.]/g, '').slice(0, 15)
  return {
    account_id: `remote_${timestamp}`,
    dest_dir: `backup/userdata_backup/remote_${timestamp}`,
    total_files: 8,
    total_bytes: 2850000,
    source_name: `Remote-${ip}`,
    download_time: new Date().toLocaleString(),
  }
}

// In-App Config Text Editor mocks

const mockConfigFiles: Record<string, string> = {
  '123456789:cs2_user_keys.vcfg': `"config"\n{\n\t"bindings"\n\t{\n\t\t"w"\t\t"+forward"\n\t\t"s"\t\t"+back"\n\t\t"a"\t\t"+left"\n\t\t"d"\t\t"+right"\n\t\t"space"\t\t"+jump"\n\t\t"mwheeldown"\t\t"+jump"\n\t\t"mouse1"\t\t"+attack"\n\t\t"mouse2"\t\t"+attack2"\n\t\t"e"\t\t"+use"\n\t\t"r"\t\t"+reload"\n\t\t"shift"\t\t"+sprint"\n\t\t"ctrl"\t\t"+duck"\n\t}\n}`,
  '123456789:cs2_video.txt': `"video.cfg"\n{\n\t"setting.defaultres"\t\t"1280"\n\t"setting.defaultresheight"\t\t"960"\n\t"setting.refreshrate_numerator"\t\t"240"\n\t"setting.refreshrate_denominator"\t\t"1"\n\t"setting.aspectratiomode"\t\t"0"\n\t"setting.fullscreen"\t\t"1"\n\t"setting.nowindowborder"\t\t"0"\n}`,
  '123456789:cs2_machine_convars.vcfg': `"config"\n{\n\t"convars"\n\t{\n\t\t"cl_crosshaircolor"\t\t"1"\n\t\t"cl_crosshairsize"\t\t"2.5"\n\t\t"cl_crosshairgap"\t\t"-2"\n\t\t"sensitivity"\t\t"1.25"\n\t\t"volume"\t\t"0.6"\n\t\t"fps_max"\t\t"0"\n\t}\n}`,
  '123456789:autoexec.cfg': `// CS2 个人配置 autoexec.cfg (SteamID: 123456789)\n// 每次游戏启动自动载入\nfps_max 0\nbind mwheeldown +jump\nbind mwheelup +jump\nsensitivity 1.25\nvolume 0.65\necho "User autoexec.cfg loaded successfully!"\n`,
  'game_cfg:autoexec.cfg': `// CS2 游戏通用配置 game/csgo/cfg/autoexec.cfg\n// 对本机所有启动 CS2 的玩家全局生效\nrate 1000000\ncl_updaterate 128\ncl_interp 0.015625\ncl_crosshair_friendly_warning 0\necho "CS2 Global Game CFG loaded!"\n`,
  'game_cfg:mycfg/nades.cfg': `// 跑图道具练习脚本 (game/csgo/cfg/mycfg/nades.cfg)\nsv_cheats 1\nsv_infinite_ammo 1\nsv_grenade_trajectory_prac_pipreview 1\n`,
  'game_cfg:gamemode_competitive.cfg': `// CS2 竞技模式默认参数重载\nmp_roundtime 1.92\nmp_freezetime 15\nmp_maxrounds 24\nmp_overtime_enable 1\nmp_c4timer 40\n`,
  'game_cfg:gamemode_casual.cfg': `// CS2 休闲模式默认参数\nmp_roundtime 2.25\nmp_freezetime 5\nmp_maxrounds 12\nmp_c4timer 45\n`,
}

const mockConfigReadOnly: Record<string, boolean> = {}

/**
 * 把「本次会话里新建的文件」并进 mock 列表。
 *
 * 不这么做的话，浏览器里新建完文件，下拉列表里没有它——看起来像功能坏了，
 * 而真实后端是扫目录的，新建的文件一定在。
 */
function mergeMockCreated(list: GameCFGFile[], accountID: string): GameCFGFile[] {
  const prefix = `${accountID}:`
  const known = new Set(list.map((f) => f.name.toLowerCase()))
  const extra: GameCFGFile[] = []

  const addName = (name: string, content: string) => {
    if (known.has(name.toLowerCase())) return
    known.add(name.toLowerCase())
    extra.push({
      name,
      size: content.length,
      modified: new Date().toISOString(),
      ext: '.cfg',
      source: 'player',
      read_only: false,
    })
  }

  for (const key of Object.keys(mockConfigFiles)) {
    if (key.startsWith(prefix)) addName(key.slice(prefix.length), mockConfigFiles[key])
  }
  for (let i = 0; i < localStorage.length; i++) {
    const key = localStorage.key(i) || ''
    if (key.startsWith(`cs2_mock_cfg_${prefix}`)) {
      const name = key.slice(`cs2_mock_cfg_${prefix}`.length)
      addName(name, localStorage.getItem(key) || '')
    }
  }

  return extra.length ? [...list, ...extra] : list
}

export const mockReadConfigFile = (accountId: string, cleanRel: string): string => {
  const key = `${accountId}:${cleanRel}`
  const cached = localStorage.getItem(`cs2_mock_cfg_${key}`)
  if (cached !== null) {
    return cached
  }
  if (mockConfigFiles[key] !== undefined) {
    return mockConfigFiles[key]
  }
  for (const k of Object.keys(mockConfigFiles)) {
    if (k.endsWith(`:${cleanRel}`)) {
      return mockConfigFiles[k]
    }
  }
  return `// ${cleanRel} (${accountId})\n// [DEV MODE] 自动生成模拟配置文本\n`
}

export const mockCreateConfigFile = (accountId: string, cleanName: string): string => {
  const finalName = cleanName.toLowerCase().endsWith('.cfg') ? cleanName : `${cleanName}.cfg`
  const key = `${accountId}:${finalName}`
  const taken = Object.keys(mockConfigFiles).some((k) => k.toLowerCase() === key.toLowerCase())
  if (taken || localStorage.getItem(`cs2_mock_cfg_${key}`) !== null) {
    throw new Error(`${finalName} 已存在，换个名字`)
  }
  mockConfigFiles[key] = ''
  localStorage.setItem(`cs2_mock_cfg_${key}`, '')
  return finalName
}

export const mockGetConfigFileReadOnly = (accountId: string, cleanRel: string): boolean => {
  const key = `${accountId}:${cleanRel}`
  return !!mockConfigReadOnly[key]
}

export const mockSaveConfigFileText = (
  accountId: string,
  cleanRel: string,
  content: string,
  restoreReadOnly = false
): void => {
  const key = `${accountId}:${cleanRel}`
  mockConfigFiles[key] = content
  mockConfigReadOnly[key] = !!restoreReadOnly
  localStorage.setItem(`cs2_mock_cfg_${key}`, content)
}

// Crosshair mocks

const CROSSHAIR_MOCK_KEY = 'cs2_mock_crosshair'
const CROSSHAIR_USER_KEY = 'cs2_mock_crosshair_user_presets'
const CROSSHAIR_HIDDEN_KEY = 'cs2_mock_crosshair_hidden_presets'

const createBaseCrosshair = (): Crosshair => ({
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

const readMockCrosshair = (): Crosshair => {
  try {
    const raw = localStorage.getItem(CROSSHAIR_MOCK_KEY)
    if (!raw) return createBaseCrosshair()
    return { ...createBaseCrosshair(), ...(JSON.parse(raw) as Partial<Crosshair>) }
  } catch {
    return createBaseCrosshair()
  }
}

export const mockEncodeCrosshairCode = (): string => 'CS（浏览器预览模式不生成分享码）'

export const mockDecodeCrosshairCode = (): never => {
  throw new Error('浏览器预览模式不支持解析分享码，请在桌面端使用')
}

export const mockGetCrosshairState = (accountID = ''): CrosshairState => {
  const crosshair = readMockCrosshair()
  const allKeys = Object.keys(crosshair).filter((k) => k !== 'format')
  const hasMock = localStorage.getItem(CROSSHAIR_MOCK_KEY) !== null
  const source = hasMock ? 'autoexec' : accountID && accountID !== 'game_cfg' ? 'user_convars' : 'default'
  return {
    path: 'C://Steam//steamapps//common//Counter-Strike Global Offensive\\game\\csgo\\cfg\\autoexec.cfg',
    exists: hasMock,
    parsed: {
      crosshair,
      found_keys: [],
      missing_keys: allKeys,
      display_toggle: '1',
      display_toggle_present: true,
    },
    share_code: mockEncodeCrosshairCode(),
    source,
    sources: {},
    from_autoexec: hasMock,
    autoexec_found_keys: [],
  }
}

export const mockSaveCrosshair = (crosshair: Crosshair): CrosshairSaveResult => {
  localStorage.setItem(CROSSHAIR_MOCK_KEY, JSON.stringify(crosshair))
  return {
    path: 'C://Steam//steamapps//common//Counter-Strike Global Offensive\\game\\csgo\\cfg\\autoexec.cfg',
    report: {
      replaced_keys: [],
      appended_keys: [],
      commented_keys: [],
      display_toggle: '1',
      preserved_toggle: true,
    },
    backup_path: '',
    share_code: mockEncodeCrosshairCode(),
    created: false,
  }
}

export const mockExportCrosshairCFG = (crosshair: Crosshair): string => {
  localStorage.setItem('cs2_mock_crosshair_cfg', JSON.stringify(crosshair))
  return 'C://Steam//steamapps//common//Counter-Strike Global Offensive\\game\\csgo\\cfg\\crosshair.cfg'
}

interface MockUserPreset {
  id: string
  name: string
  created_at: string
  crosshair: Crosshair
}

/** 浏览器预览用的职业选手预设，取值与 Go 侧 BuiltinPresets() 一致。 */
const MOCK_PRO_PRESETS: CrosshairPreset[] = [
  ['pro-zywoo', 'ZywOo', 2, 2, 2, 768, 0, 233, 255, 200],
  ['pro-donk', 'donk', 2, 2, 1, 960, 37, 255, 0, 255],
  ['pro-monesy', 'm0NESY', 3, 1, 2, 960, 255, 255, 255, 255],
  ['pro-kscerato', 'kscerato', 1, 2, 1, 864, 0, 255, 226, 255],
  ['pro-sh1ro', 'sh1ro', 2, 1, 1, 960, 0, 255, 0, 200],
  ['pro-ropz', 'ropz', 4, 1, 2, 1080, 0, 255, 0, 255],
  ['pro-molodoy', 'molodoy', 2, 2, 2, 768, 16, 255, 255, 200],
  ['pro-spinx', 'spinx', 2, 2, 1, 960, 0, 255, 0, 255],
  ['pro-makazze', 'makazze', 2, 2, 1, 960, 0, 255, 255, 255],
  ['pro-niko', 'NiKo', 2, 2, 2, 960, 0, 255, 145, 255],
  ['pro-kyousuke', 'kyousuke', 2, 2, 1, 960, 0, 255, 0, 200],
  ['pro-b1t', 'b1t', 2, 2, 1, 960, 0, 255, 0, 200],
  ['pro-torzsi', 'torzsi', 2, 2, 1, 960, 0, 255, 0, 255],
  ['pro-910', '910', 2, 2, 1, 960, 255, 255, 255, 200],
  ['pro-flamez', 'flameZ', 3, 1, 2, 960, 0, 229, 255, 255],
  ['pro-yekindar', 'YEKINDAR', 2, 2, 1, 1050, 38, 241, 27, 255],
].map(([id, name, len, thick, gap, h, r, g, b, a]) => ({
  id: id as string,
  name: name as string,
  description: '职业选手预设',
  builtin: true,
  crosshair: {
    ...createBaseCrosshair(),
    style: 4,
    length: len as number,
    thickness: thick as number,
    gap: gap as number,
    screen_height: h as number,
    outline_mode: 0,
    dot: false,
    t_style: false,
    color: { r: r as number, g: g as number, b: b as number, a: a as number },
  },
}))

const readMockHidden = (): string[] => {
  try {
    const raw = localStorage.getItem(CROSSHAIR_HIDDEN_KEY)
    return raw ? (JSON.parse(raw) as string[]) : []
  } catch {
    return []
  }
}

const readMockUserPresets = (): MockUserPreset[] => {
  try {
    const raw = localStorage.getItem(CROSSHAIR_USER_KEY)
    return raw ? (JSON.parse(raw) as MockUserPreset[]) : []
  } catch {
    return []
  }
}

const toPreset = (u: MockUserPreset): CrosshairPreset => ({
  id: u.id,
  name: u.name,
  description: `我的预设 · ${u.created_at}`,
  builtin: false,
  crosshair: u.crosshair,
})

export const mockGetCrosshairPresets = (): CrosshairPreset[] => {
  const hidden = readMockHidden()
  const builtin = MOCK_PRO_PRESETS.filter((p) => !hidden.includes(p.id))
  return [...builtin, ...readMockUserPresets().map(toPreset)]
}

export const mockGetHiddenCrosshairPresets = (): CrosshairPreset[] => {
  const hidden = readMockHidden()
  return MOCK_PRO_PRESETS.filter((p) => hidden.includes(p.id))
}

export const mockSaveCrosshairPreset = (name: string, crosshair: Crosshair): CrosshairPreset => {
  const preset: MockUserPreset = {
    id: `user-${Date.now()}`,
    name: name.trim() || '我的准星',
    created_at: new Date().toLocaleString(),
    crosshair,
  }
  const all = readMockUserPresets()
  all.push(preset)
  localStorage.setItem(CROSSHAIR_USER_KEY, JSON.stringify(all))
  return toPreset(preset)
}

export const mockDeleteCrosshairPreset = (id: string): void => {
  const all = readMockUserPresets().filter((p) => p.id !== id)
  localStorage.setItem(CROSSHAIR_USER_KEY, JSON.stringify(all))
}

export const mockSetCrosshairPresetHidden = (id: string, hidden: boolean): void => {
  const cur = readMockHidden()
  const next = hidden ? [...new Set([...cur, id])] : cur.filter((x) => x !== id)
  localStorage.setItem(CROSSHAIR_HIDDEN_KEY, JSON.stringify(next))
}

export const mockGetCrosshairCommands = (crosshair: Crosshair): CrosshairCommandPreview => {
  const c = crosshair
  const b = (v: boolean) => (v ? '1' : '0')
  const lines: CrosshairConvar[] = [
    { key: 'cl_crosshairstyle', value: String(c.style) },
    { key: 'cl_crosshair_length', value: String(c.length) },
    { key: 'cl_crosshair_thickness', value: String(c.thickness) },
    { key: 'cl_crosshair_gap', value: String(c.gap) },
    { key: 'cl_crosshairdot', value: b(c.dot) },
    { key: 'cl_crosshair_t', value: b(c.t_style) },
    { key: 'cl_crosshair_recoil', value: b(c.follow_recoil) },
    { key: 'cl_crosshaircolor_r', value: String(c.color.r) },
    { key: 'cl_crosshaircolor_g', value: String(c.color.g) },
    { key: 'cl_crosshaircolor_b', value: String(c.color.b) },
    { key: 'cl_crosshaircolor_a', value: String(c.color.a) },
    { key: 'cl_crosshair_drawoutline', value: String(c.outline_mode) },
    { key: 'cl_crosshairoutline_r', value: String(c.outline_color.r) },
    { key: 'cl_crosshairoutline_g', value: String(c.outline_color.g) },
    { key: 'cl_crosshairoutline_b', value: String(c.outline_color.b) },
    { key: 'cl_crosshairoutline_a', value: String(c.outline_color.a) },
    { key: 'cl_crosshair_dynamic_spread_limit', value: String(c.spread_limit) },
    { key: 'cl_crosshair_dynamic_splitdist', value: String(c.split_dist) },
    { key: 'cl_crosshair_dynamic_splitalpha_innermod', value: String(c.inner_alpha) },
    { key: 'cl_crosshair_dynamic_splitalpha_outermod', value: String(c.outer_alpha) },
    { key: 'cl_crosshair_dynamic_maxdist_splitratio', value: String(c.split_ratio) },
    { key: 'cl_ironsight_dot_scale', value: String(c.scope_dot_scale) },
    { key: 'cl_ironsight_usecrosshaircolor', value: b(c.scope_dot_use_color) },
    { key: 'cl_crosshair_screen_height', value: String(c.screen_height) },
  ]
  return {
    lines,
    console: lines.map((l) => `${l.key} ${l.value}`).join('; '),
    share: '',
  }
}

// Viewmodel mocks

const VIEWMODEL_MOCK_KEY = 'cs2_mock_viewmodel'
const VIEWMODEL_USER_PRESETS_KEY = 'cs2_mock_viewmodel_user_presets'
const VIEWMODEL_HIDDEN_PRESETS_KEY = 'cs2_mock_viewmodel_hidden_presets'

const createBaseViewmodel = (): ViewmodelConfig => ({
  fov: 68,
  offset_x: 2.5,
  offset_y: 0,
  offset_z: -1.5,
  presetpos: 3,
  left_handed: false,
})

/** 浏览器预览用的内置持枪预设，与 Go 侧 viewmodel.BuiltinPresets() 保持一致。 */
const MOCK_BUILTIN_VIEWMODEL_PRESETS: ViewmodelPreset[] = [
  {
    id: 'official-desktop',
    name: 'Desktop',
    category: 'official',
    builtin: true,
    viewmodel: { fov: 60, offset_x: 1, offset_y: 1, offset_z: -1.5, presetpos: 1, left_handed: false },
    note: 'CS2 官方预设 1 · 居中偏近，视野 60',
  },
  {
    id: 'official-couch',
    name: 'Couch',
    category: 'official',
    builtin: true,
    viewmodel: { fov: 54, offset_x: 0, offset_y: 0, offset_z: -2, presetpos: 2, left_handed: false },
    note: 'CS2 官方预设 2 · 紧凑低视野，适合远距大屏',
  },
  {
    id: 'official-classic',
    name: 'Classic',
    category: 'official',
    builtin: true,
    viewmodel: { fov: 68, offset_x: 2.5, offset_y: 0, offset_z: -1.5, presetpos: 3, left_handed: false },
    note: 'CS2 官方预设 3 · 职业赛场最常用基准',
  },
  {
    id: 'pro-donk',
    name: 'donk',
    category: 'pro',
    builtin: true,
    viewmodel: { fov: 68, offset_x: 2.5, offset_y: 0, offset_z: -1.5, presetpos: 3, left_handed: false },
    note: 'Spirit · 经典 68 FOV 标准持枪',
  },
  {
    id: 'pro-zywoo',
    name: 'ZywOo',
    category: 'pro',
    builtin: true,
    viewmodel: { fov: 68, offset_x: 2.5, offset_y: 0, offset_z: -1.5, presetpos: 3, left_handed: false },
    note: 'Vitality · 经典 68 FOV 标准持枪',
  },
  {
    id: 'pro-niko',
    name: 'NiKo',
    category: 'pro',
    builtin: true,
    viewmodel: { fov: 68, offset_x: 2.5, offset_y: 0, offset_z: -1.5, presetpos: 3, left_handed: false },
    note: 'Falcons · 经典 68 FOV，稳健右手定位',
  },
  {
    id: 'pro-monesy',
    name: 'm0NESY',
    category: 'pro',
    builtin: true,
    viewmodel: { fov: 68, offset_x: 2.5, offset_y: 2, offset_z: -2, presetpos: 0, left_handed: false },
    note: 'Falcons · 前伸压低视野，减少枪身遮挡',
  },
  {
    id: 'pro-s1mple',
    name: 's1mple',
    category: 'pro',
    builtin: true,
    viewmodel: { fov: 68, offset_x: 2.5, offset_y: 0, offset_z: -1.5, presetpos: 3, left_handed: false },
    note: '经典 68 FOV 狙击手通用持枪',
  },
  {
    id: 'pro-ropz',
    name: 'ropz',
    category: 'pro',
    builtin: true,
    viewmodel: { fov: 68, offset_x: 2.5, offset_y: 0, offset_z: -1.5, presetpos: 3, left_handed: false },
    note: 'Vitality · 经典 68 FOV 极简视野',
  },
  {
    id: 'pro-flamez',
    name: 'flameZ',
    category: 'pro',
    builtin: true,
    viewmodel: { fov: 68, offset_x: 2.5, offset_y: 2, offset_z: -2, presetpos: 0, left_handed: false },
    note: 'Vitality · 前伸贴底，最大化右下角视野',
  },
  {
    id: 'pro-xantares',
    name: 'XANTARES',
    category: 'pro',
    builtin: true,
    viewmodel: { fov: 60, offset_x: 1, offset_y: 1, offset_z: -1.5, presetpos: 1, left_handed: false },
    note: 'Aurora · 60 FOV 桌面档，贴近准星便于控枪',
  },
  {
    id: 'pro-elige',
    name: 'EliGE',
    category: 'pro',
    builtin: true,
    viewmodel: { fov: 68, offset_x: 2.5, offset_y: 0, offset_z: -2, presetpos: 0, left_handed: false },
    note: 'FaZe · 低 Z 轴压枪身，减少底部遮挡',
  },
]

const readMockViewmodel = (): { vm: ViewmodelConfig; saved: boolean } => {
  try {
    const raw = localStorage.getItem(VIEWMODEL_MOCK_KEY)
    if (!raw) return { vm: createBaseViewmodel(), saved: false }
    return { vm: { ...createBaseViewmodel(), ...(JSON.parse(raw) as Partial<ViewmodelConfig>) }, saved: true }
  } catch {
    return { vm: createBaseViewmodel(), saved: false }
  }
}

const readMockHiddenViewmodelPresets = (): string[] => {
  try {
    const raw = localStorage.getItem(VIEWMODEL_HIDDEN_PRESETS_KEY)
    return raw ? (JSON.parse(raw) as string[]) : []
  } catch {
    return []
  }
}

const readMockUserViewmodelPresets = (): ViewmodelPreset[] => {
  try {
    const raw = localStorage.getItem(VIEWMODEL_USER_PRESETS_KEY)
    return raw ? (JSON.parse(raw) as ViewmodelPreset[]) : []
  } catch {
    return []
  }
}

const ALL_VIEWMODEL_KEYS = [
  'viewmodel_fov',
  'viewmodel_offset_x',
  'viewmodel_offset_y',
  'viewmodel_offset_z',
  'viewmodel_presetpos',
  'cl_prefer_lefthanded',
]

export const mockLoadViewmodel = (): ViewmodelLoadResult => {
  const { vm, saved } = readMockViewmodel()
  const source = saved ? 'autoexec' : 'default'
  const sources: Record<string, string> = {}
  for (const key of ALL_VIEWMODEL_KEYS) {
    sources[key] = source
  }
  return {
    viewmodel: vm,
    sources,
    from_autoexec: saved,
    autoexec_found_keys: saved ? [...ALL_VIEWMODEL_KEYS] : [],
  }
}

export const mockSaveViewmodelToAutoexec = (vm: ViewmodelConfig): ViewmodelWriteReport => {
  const prev = localStorage.getItem(VIEWMODEL_MOCK_KEY) !== null
  localStorage.setItem(VIEWMODEL_MOCK_KEY, JSON.stringify({ ...vm, presetpos: 0 }))
  return {
    replaced_keys: prev ? [...ALL_VIEWMODEL_KEYS] : [],
    appended_keys: prev ? [] : [...ALL_VIEWMODEL_KEYS],
    commented_keys: [],
  }
}

export const mockExportViewmodelCFG = (vm: ViewmodelConfig, targetPath = ''): string => {
  localStorage.setItem('cs2_mock_viewmodel_cfg', JSON.stringify(vm))
  return targetPath.trim() || 'C:\\Steam\\steamapps\\common\\Counter-Strike Global Offensive\\game\\csgo\\cfg\\viewmodel.cfg'
}

export const mockListViewmodelPresets = (): ViewmodelPreset[] => {
  const hidden = readMockHiddenViewmodelPresets()
  const builtins = MOCK_BUILTIN_VIEWMODEL_PRESETS.filter((p) => !hidden.includes(p.id))
  return [...builtins, ...readMockUserViewmodelPresets()]
}

export const mockSaveViewmodelPreset = (
  name: string,
  vm: ViewmodelConfig,
  note = ''
): ViewmodelPreset => {
  const trimmedName = name.trim()
  if (!trimmedName) {
    throw new Error('预设名称不能为空')
  }
  const all = readMockUserViewmodelPresets()
  const existingIdx = all.findIndex((p) => p.name === trimmedName)
  const saved: ViewmodelPreset = {
    id: existingIdx >= 0 ? all[existingIdx].id : `user-${Date.now()}`,
    name: trimmedName,
    category: 'user',
    builtin: false,
    viewmodel: { ...vm },
    note: note.trim(),
  }
  if (existingIdx >= 0) {
    all[existingIdx] = saved
  } else {
    all.push(saved)
  }
  localStorage.setItem(VIEWMODEL_USER_PRESETS_KEY, JSON.stringify(all))
  return saved
}

export const mockDeleteViewmodelPreset = (id: string): void => {
  const all = readMockUserViewmodelPresets().filter((p) => p.id !== id)
  localStorage.setItem(VIEWMODEL_USER_PRESETS_KEY, JSON.stringify(all))
}

export const mockHideBuiltinViewmodelPreset = (id: string): void => {
  const cur = readMockHiddenViewmodelPresets()
  const next = [...new Set([...cur, id])]
  localStorage.setItem(VIEWMODEL_HIDDEN_PRESETS_KEY, JSON.stringify(next))
}

export const mockRestoreBuiltinViewmodelPresets = (): void => {
  localStorage.setItem(VIEWMODEL_HIDDEN_PRESETS_KEY, JSON.stringify([]))
}

export const mockListHiddenBuiltinViewmodelPresets = (): ViewmodelPreset[] => {
  const hidden = readMockHiddenViewmodelPresets()
  return MOCK_BUILTIN_VIEWMODEL_PRESETS.filter((p) => hidden.includes(p.id))
}

// Config Profile, Doctor & Semantic Diff mocks

export const mockGetAccountConfigProfile = (): ConfigProfile => ({
  convars: {
    sensitivity: {
      name: 'sensitivity',
      value: '1.25',
      raw_key: 'sensitivity$2',
      version: 2,
      source: 'autoexec',
      source_file: 'autoexec.cfg',
      overridden_value: '1.5',
      overridden_source: 'user_convars',
      overridden_by_cfg: true,
      vcfg_value: '1.5',
      vcfg_source: 'user_convars',
    },
    zoom_sensitivity_ratio: { name: 'zoom_sensitivity_ratio', value: '1', version: -1, source: 'default', overridden_by_cfg: false },
    m_yaw: { name: 'm_yaw', value: '0.022', version: -1, source: 'default', overridden_by_cfg: false },
    sensitivity_y_scale: { name: 'sensitivity_y_scale', value: '1', version: -1, source: 'default', overridden_by_cfg: false },
    cl_radar_scale: { name: 'cl_radar_scale', value: '0.45', version: 2, raw_key: 'cl_radar_scale$2', source: 'user_convars', source_file: 'cs2_user_convars_0_slot0.vcfg', overridden_by_cfg: false, vcfg_value: '0.45', vcfg_source: 'user_convars' },
    cl_hud_radar_scale: { name: 'cl_hud_radar_scale', value: '1.15', version: -1, source: 'user_convars', source_file: 'cs2_user_convars_0_slot0.vcfg', overridden_by_cfg: false, vcfg_value: '1.15', vcfg_source: 'user_convars' },
    hud_scaling: { name: 'hud_scaling', value: '0.95', version: 3, raw_key: 'hud_scaling$3', source: 'user_convars', source_file: 'cs2_user_convars_0_slot0.vcfg', overridden_by_cfg: false, vcfg_value: '0.95', vcfg_source: 'user_convars' },
    volume: { name: 'volume', value: '0.5', version: -1, source: 'machine_convars', source_file: 'cs2_machine_convars.vcfg', overridden_by_cfg: false, vcfg_value: '0.5', vcfg_source: 'machine_convars' },
    fps_max: { name: 'fps_max', value: '400', version: -1, source: 'machine_convars', source_file: 'cs2_machine_convars.vcfg', overridden_by_cfg: false, vcfg_value: '400', vcfg_source: 'machine_convars' },
    viewmodel_fov: { name: 'viewmodel_fov', value: '68', version: -1, source: 'autoexec', source_file: 'autoexec.cfg', overridden_by_cfg: false },
    viewmodel_offset_x: { name: 'viewmodel_offset_x', value: '2.5', version: -1, source: 'autoexec', source_file: 'autoexec.cfg', overridden_by_cfg: false },
    viewmodel_offset_y: { name: 'viewmodel_offset_y', value: '0', version: -1, source: 'autoexec', source_file: 'autoexec.cfg', overridden_by_cfg: false },
    viewmodel_offset_z: { name: 'viewmodel_offset_z', value: '-1.5', version: -1, source: 'autoexec', source_file: 'autoexec.cfg', overridden_by_cfg: false },
    viewmodel_presetpos: { name: 'viewmodel_presetpos', value: '0', version: -1, source: 'autoexec', source_file: 'autoexec.cfg', overridden_by_cfg: false },
    cl_prefer_lefthanded: { name: 'cl_prefer_lefthanded', value: 'false', version: -1, source: 'default', overridden_by_cfg: false },
  },
  bindings: {
    w: { key: 'w', raw_key: 'w', action: '+forward', is_unbound: false, source: 'user_keys', source_file: 'cs2_user_keys_0_slot0.vcfg', overridden_by_cfg: false, vcfg_action: '+forward', vcfg_source: 'user_keys' },
    mouse1: { key: 'mouse1', raw_key: 'MOUSE1', action: '+attack', is_unbound: false, source: 'user_keys', source_file: 'cs2_user_keys_0_slot0.vcfg', overridden_by_cfg: false, vcfg_action: '+attack', vcfg_source: 'user_keys' },
    scancode225: { key: 'scancode225', raw_key: 'scancode225', action: '+sprint', is_unbound: false, source: 'user_keys', source_file: 'cs2_user_keys_0_slot0.vcfg', overridden_by_cfg: false, vcfg_action: '+sprint', vcfg_source: 'user_keys' },
    c: {
      key: 'c',
      raw_key: 'c',
      action: 'toggle cl_radar_scale 0.4 0.85',
      is_unbound: false,
      source: 'autoexec',
      source_file: 'autoexec.cfg',
      overridden_by_cfg: false,
      logic: {
        kind: 'toggle',
        summary: '循环切换 cl_radar_scale（0.4 → 0.85）',
        convar: 'cl_radar_scale',
        values: ['0.4', '0.85'],
        is_cyclic: true,
        steps: [
          { label: '状态 1', commands: ['cl_radar_scale 0.4'], next_target: '状态 2' },
          { label: '状态 2', commands: ['cl_radar_scale 0.85'], next_target: '状态 1' },
        ],
        source_files: ['autoexec.cfg'],
      },
    },
  },
  analog_bindings: {},
  aliases: {},
  launch_options: { raw: '-freq 240 +exec autoexec.cfg', flags: [{ name: 'freq', raw: '-freq', value: '240' }], execs: [{ target: 'autoexec.cfg' }], convars: [], has_autoexec: true },
  files_loaded: ['cs2_machine_convars.vcfg', 'cs2_user_convars_0_slot0.vcfg', 'cs2_user_keys_0_slot0.vcfg', 'autoexec.cfg'],
  scanned_cfg_files: [{ path: 'autoexec.cfg', has_bom: false, depth: 0, via: 'autoexec', line_count: 10 }],
  exec_issues: [],
  autoexec_exists: true,
  autoexec_in_launch_options: true,
  autoexec_missing_launch: false,
  autoexec_has_bom: false,
  extra_slot_files: [],
  ignored_files: [],
  unbind_all_seen: false,
})

export const mockDiagnoseAccountConfig = (): DoctorReport => ({
  warning_count: 0,
  suggestion_count: 0,
  passed_count: 11,
  healthy: true,
  findings: [],
  checks: [
    { id: 'double_ext_cfg', category: 'files', name: '配置文件扩展名（.cfg.txt）', status: 'pass', summary: '未发现误保存为 .cfg.txt 的配置文件', evidence: [], action_kind: '', action_target: '' },
    { id: 'utf8_bom', category: 'files', name: 'UTF-8 无 BOM 编码', status: 'pass', summary: '已扫描 CFG 文件均未包含 UTF-8 BOM 头', evidence: [], action_kind: '', action_target: '' },
    { id: 'missing_autoexec_launch', category: 'launch', name: '启动项 +exec autoexec.cfg', status: 'pass', summary: '已配置 +exec autoexec.cfg，进游戏自动加载', evidence: [], action_kind: '', action_target: '' },
    { id: 'deprecated_launch_flags', category: 'launch', name: 'CS:GO 过时启动参数', status: 'pass', summary: '未检测到 -tickrate / -threads / -high / -novid 等旧参数', evidence: [], action_kind: '', action_target: '' },
    { id: 'restricted_multi_input', category: 'compliance', name: '多输入自动化绑定合规（跳投等）', status: 'pass', summary: '未检测到 +jump 与 -attack/-attack2 组合多输入链', evidence: [], action_kind: '', action_target: '' },
    { id: 'restricted_socd', category: 'compliance', name: '反方向急停 / SOCD（Null-Bind）合规', status: 'pass', summary: '未检测到 SOCD / Null-Bind 急停抵消链', evidence: [], action_kind: '', action_target: '' },
    { id: 'removed_csgo_convars', category: 'compliance', name: '已移除 CS:GO 废弃指令', status: 'pass', summary: '未检测到 net_graph / cl_righthand / cl_interp 等废弃指令', evidence: [], action_kind: '', action_target: '' },
    { id: 'cs2_running_stale_vcfg', category: 'environment', name: 'CS2 运行与本地 .vcfg 同步状态', status: 'pass', summary: 'CS2 未运行，本地 .vcfg 已是最新保存状态', evidence: [], action_kind: '', action_target: '' },
    { id: 'hardware_sound_device_override', category: 'environment', name: '音频设备跨电脑兼容', status: 'pass', summary: '音频跟随系统默认设备，换电脑也不会没声音', evidence: [], action_kind: '', action_target: '' },
    { id: 'display_mode_compat', category: 'environment', name: '显示模式兼容性', status: 'pass', summary: '显示模式 1920x1080 @ 240Hz 受当前显示器支持', evidence: ['1920x1080 @ 240Hz'], action_kind: '', action_target: '' },
    { id: 'windows_mouse_settings', category: 'environment', name: 'Windows 鼠标设置', status: 'pass', summary: '已关闭「提高指针精确度」，指针速度为标准 6/11（10）', evidence: ['EPP: 关闭', '指针速度: 6/11 (10)'], action_kind: '', action_target: '' },
    {
      id: 'steam_cloud_status',
      category: 'environment',
      name: 'Steam 云同步状态',
      status: 'info',
      summary: '已开启 Steam 云同步（当前同步 2 个 CS2 配置文件）。还原配置后如遇 Steam 云冲突提示，请选择「上传本地文件」',
      evidence: ['已开启云同步', '同步 2 个配置文件', '冲突时选「上传本地文件」'],
      action_kind: '',
      action_target: '',
    },
  ],
  steam_cloud_status: {
    state: 'active',
    cloud_tracked: true,
    cloud_enabled: true,
    cloud_flag_present: false,
    remote_cache_exists: true,
    tracked_file_count: 2,
    tracked_files: ['cfg/cs2_user_convars_0_slot0.vcfg', 'cfg/cs2_user_keys_0_slot0.vcfg'],
    has_sync_record: true,
    summary: '已开启 Steam 云同步，正在同步 2 个 CS2 配置文件',
    guidance: '还原配置后首次启动 CS2 如弹出 Steam 云冲突提示，请选择「上传本地文件」，避免云端旧配置覆盖本地设置。',
  },
})

export const mockCompareAccountProfiles = (
  leftAccountID: string,
  rightAccountID: string
): SemanticDiffReport => ({
  mode: 'cross_account',
  left_label: leftAccountID,
  right_label: rightAccountID,
  live_autoexec_exists: true,
  left_launch_options_raw: '-freq 240 +exec autoexec.cfg',
  right_launch_options_raw: '-freq 144 +exec autoexec.cfg',
  left_aliases: {},
  right_aliases: {},
  convars: [
    {
      name: 'cl_radar_scale',
      status: 'modified',
      left_value: '0.45',
      right_value: '0.35',
      left_source: 'user_convars',
      right_source: 'user_convars',
      shared_autoexec_override: false,
      underlying_vcfg_differs: false,
    },
    {
      name: 'sensitivity',
      status: 'same',
      left_value: '1.25',
      right_value: '1.25',
      left_source: 'autoexec',
      right_source: 'autoexec',
      left_source_file: 'autoexec.cfg',
      right_source_file: 'autoexec.cfg',
      left_vcfg_value: '1.5',
      right_vcfg_value: '2.0',
      left_vcfg_source: 'user_convars',
      right_vcfg_source: 'user_convars',
      shared_autoexec_override: true,
      underlying_vcfg_differs: true,
    },
  ],
  bindings: [
    {
      key: 'mouse4',
      raw_key: 'MOUSE4',
      status: 'modified',
      left_action: 'slot7',
      right_action: 'slot8',
      left_is_unbound: false,
      right_is_unbound: false,
      left_source: 'user_keys',
      right_source: 'user_keys',
      shared_autoexec_override: false,
      underlying_vcfg_differs: false,
    },
  ],
  launch_options: [
    {
      key: '-freq',
      kind: 'flag',
      status: 'modified',
      left_value: '240',
      right_value: '144',
    },
  ],
  summary: {
    convar_total: 2,
    convar_changed: 1,
    convar_added: 0,
    convar_removed: 0,
    convar_modified: 1,
    convar_same: 1,
    binding_total: 1,
    binding_changed: 1,
    binding_added: 0,
    binding_removed: 0,
    binding_modified: 1,
    binding_same: 0,
    launch_option_total: 1,
    launch_option_changed: 1,
    shared_autoexec_overrides: 1,
    underlying_vcfg_diff_count: 1,
  },
})

export const mockCompareSnapshotSemanticDiff = (
  snapshotID: string,
  targetSnapshotID = ''
): SemanticDiffReport => {
  const isPair = Boolean(targetSnapshotID)
  return {
    mode: isPair ? 'snapshot_pair' : 'snapshot_live',
    left_label: snapshotID,
    right_label: isPair ? targetSnapshotID : '本地配置',
    live_autoexec_exists: true,
    autoexec_notice: '你本地有 autoexec.cfg，这里只对比两份快照本身，进游戏时 autoexec.cfg 可能会覆盖同名设置。',
    left_aliases: {},
    right_aliases: {},
    convars: [
      {
        name: 'sensitivity',
        status: 'modified',
        left_value: '1.5',
        right_value: '1.8',
        left_source: 'user_convars',
        right_source: 'user_convars',
        shared_autoexec_override: false,
        underlying_vcfg_differs: false,
      },
    ],
    bindings: [
      {
        key: 'q',
        raw_key: 'q',
        status: 'modified',
        left_action: 'lastinv',
        right_action: 'slot3',
        left_is_unbound: false,
        right_is_unbound: false,
        left_source: 'user_keys',
        right_source: 'user_keys',
        shared_autoexec_override: false,
        underlying_vcfg_differs: false,
      },
    ],
    launch_options: [],
    summary: {
      convar_total: 1,
      convar_changed: 1,
      convar_added: 0,
      convar_removed: 0,
      convar_modified: 1,
      convar_same: 0,
      binding_total: 1,
      binding_changed: 1,
      binding_added: 0,
      binding_removed: 0,
      binding_modified: 1,
      binding_same: 0,
      launch_option_total: 0,
      launch_option_changed: 0,
      shared_autoexec_overrides: 0,
      underlying_vcfg_diff_count: 0,
    },
  }
}

// Managed Keybinds browser-preview mocks
const MANAGED_KEYBINDS_MOCK_KEY = 'cs2_mock_managed_keybinds'
const MOCK_AUTOEXEC_PATH =
  'C:\\Steam\\steamapps\\common\\Counter-Strike Global Offensive\\game\\csgo\\cfg\\autoexec.cfg'

const readMockManagedKeybindEntries = (): ManagedKeybindEntry[] => {
  try {
    const raw = localStorage.getItem(MANAGED_KEYBINDS_MOCK_KEY)
    return raw ? (JSON.parse(raw) as ManagedKeybindEntry[]) : []
  } catch {
    return []
  }
}

export const mockGetManagedKeybinds = (): ManagedKeybindsState => {
  const entries = readMockManagedKeybindEntries()
  return {
    autoexec_path: MOCK_AUTOEXEC_PATH,
    autoexec_exists: true,
    has_managed_block: entries.length > 0,
    malformed_block: false,
    autoexec_in_launch_options: true,
    entries,
    conflicts: [],
    handwritten_binds: [],
  }
}

export const mockSaveManagedKeybind = (
  req: ManagedKeybindMutation
): ManagedKeybindWriteReport => {
  const normKey = req.key.trim().toLowerCase()
  const prevNorm = req.previous_key.trim().toLowerCase()
  let entries = readMockManagedKeybindEntries()

  if (req.mode === 'upsert' && prevNorm && prevNorm !== normKey) {
    if (req.unbind_previous_key) {
      entries = entries.filter((e) => e.key !== prevNorm)
      entries.push({
        key: prevNorm,
        raw_key: req.previous_key.trim(),
        action: '<unbound>',
        is_unbound: true,
        line: entries.length + 2,
      })
    } else {
      entries = entries.filter((e) => e.key !== prevNorm)
    }
  }

  entries = entries.filter((e) => e.key !== normKey)
  if (req.mode === 'upsert') {
    entries.push({
      key: normKey,
      raw_key: req.key.trim(),
      action: req.action.trim(),
      is_unbound: false,
      line: entries.length + 2,
    })
  } else if (req.mode === 'unbind') {
    entries.push({
      key: normKey,
      raw_key: req.key.trim(),
      action: '<unbound>',
      is_unbound: true,
      line: entries.length + 2,
    })
  }

  localStorage.setItem(MANAGED_KEYBINDS_MOCK_KEY, JSON.stringify(entries))
  return {
    autoexec_path: MOCK_AUTOEXEC_PATH,
    created: false,
    entry_count: entries.length,
    removed_block: entries.length === 0,
    entries,
    conflicts: [],
    changes: [],
  }
}

export const mockClearManagedKeybinds = (): ManagedKeybindWriteReport => {
  const prev = readMockManagedKeybindEntries()
  localStorage.removeItem(MANAGED_KEYBINDS_MOCK_KEY)
  return {
    autoexec_path: MOCK_AUTOEXEC_PATH,
    created: false,
    entry_count: 0,
    removed_block: prev.length > 0,
    entries: [],
    conflicts: [],
    changes: [],
  }
}

// Managed Scripts browser-preview mocks
const MANAGED_SCRIPTS_MOCK_KEY = 'cs2_mock_managed_scripts'

const readMockManagedScripts = (): ManagedScript[] => {
  try {
    const raw = localStorage.getItem(MANAGED_SCRIPTS_MOCK_KEY)
    return raw ? (JSON.parse(raw) as ManagedScript[]) : []
  } catch {
    return []
  }
}

export const mockGetManagedScripts = (): ManagedScriptsState => {
  const scripts = readMockManagedScripts()
  return {
    autoexec_path: MOCK_AUTOEXEC_PATH,
    autoexec_exists: true,
    has_managed_block: scripts.length > 0,
    malformed_block: false,
    autoexec_in_launch_options: true,
    scripts,
    conflicts: [],
    handwritten_aliases: [],
  }
}

export const mockSaveManagedScript = (
  req: ManagedScriptMutation
): ManagedScriptWriteReport => {
  let scripts = readMockManagedScripts()
  const prevId = (req.previous_id || req.script.id).trim().toLowerCase()
  const entryAction =
    req.script.kind === 'hold_release' ? `+${req.script.id.trim()}` : req.script.id.trim()
  const saved: ManagedScript = {
    ...req.script,
    id: req.script.id.trim(),
    title: req.script.title.trim() || req.script.id.trim(),
    entry_action: entryAction,
    generated_aliases:
      req.script.kind === 'hold_release'
        ? [`+${req.script.id.trim()}`, `-${req.script.id.trim()}`]
        : [req.script.id.trim()],
    line: scripts.length + 2,
  }
  scripts = scripts.filter(
    (s) => s.id.toLowerCase() !== prevId && s.id.toLowerCase() !== saved.id.toLowerCase()
  )
  scripts.push(saved)
  localStorage.setItem(MANAGED_SCRIPTS_MOCK_KEY, JSON.stringify(scripts))

  const boundAffected: string[] = []
  if (req.bind_key?.trim()) {
    mockSaveManagedKeybind({
      mode: 'upsert',
      key: req.bind_key.trim(),
      action: saved.entry_action,
      previous_key: req.unbind_old_key?.trim() || '',
      unbind_previous_key: Boolean(req.unbind_old_key?.trim()),
    })
    boundAffected.push(req.bind_key.trim())
  }

  return {
    autoexec_path: MOCK_AUTOEXEC_PATH,
    created: false,
    script_count: scripts.length,
    removed_block: scripts.length === 0,
    scripts,
    conflicts: [],
    diagnostics: [],
    bound_keys_affected: boundAffected,
    changes: [],
  }
}

export const mockDeleteManagedScript = (
  req: ManagedScriptDeleteRequest
): ManagedScriptWriteReport => {
  const prev = readMockManagedScripts()
  const target = prev.find((s) => s.id.toLowerCase() === req.id.trim().toLowerCase())
  const next = prev.filter((s) => s.id.toLowerCase() !== req.id.trim().toLowerCase())
  localStorage.setItem(MANAGED_SCRIPTS_MOCK_KEY, JSON.stringify(next))

  const boundAffected: string[] = []
  if (req.remove_bound_keybinds && target) {
    const kbs = readMockManagedKeybindEntries()
    const remaining = kbs.filter(
      (k) => k.action.toLowerCase() !== target.entry_action.toLowerCase()
    )
    for (const k of kbs) {
      if (k.action.toLowerCase() === target.entry_action.toLowerCase()) {
        boundAffected.push(k.raw_key)
      }
    }
    localStorage.setItem(MANAGED_KEYBINDS_MOCK_KEY, JSON.stringify(remaining))
  }

  return {
    autoexec_path: MOCK_AUTOEXEC_PATH,
    created: false,
    script_count: next.length,
    removed_block: next.length === 0,
    scripts: next,
    conflicts: [],
    diagnostics: [],
    bound_keys_affected: boundAffected,
    changes: [],
  }
}

export const mockClearManagedScripts = (
  removeBoundKeybinds = false
): ManagedScriptWriteReport => {
  const prev = readMockManagedScripts()
  localStorage.removeItem(MANAGED_SCRIPTS_MOCK_KEY)
  const boundAffected: string[] = []
  if (removeBoundKeybinds && prev.length > 0) {
    const actions = new Set(prev.map((s) => s.entry_action.toLowerCase()))
    const kbs = readMockManagedKeybindEntries()
    const remaining = kbs.filter((k) => !actions.has(k.action.toLowerCase()))
    for (const k of kbs) {
      if (actions.has(k.action.toLowerCase())) {
        boundAffected.push(k.raw_key)
      }
    }
    localStorage.setItem(MANAGED_KEYBINDS_MOCK_KEY, JSON.stringify(remaining))
  }
  return {
    autoexec_path: MOCK_AUTOEXEC_PATH,
    created: false,
    script_count: 0,
    removed_block: prev.length > 0,
    scripts: [],
    conflicts: [],
    diagnostics: [],
    bound_keys_affected: boundAffected,
    changes: [],
  }
}

const MANAGED_CONVARS_MOCK_KEY = 'cs2backup_mock_managed_convars_v1'

function readMockManagedConvars(): ManagedConvarEntry[] {
  try {
    const raw = localStorage.getItem(MANAGED_CONVARS_MOCK_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    return Array.isArray(parsed) ? parsed : []
  } catch {
    return []
  }
}

export const mockGetManagedConvars = (): ManagedConvarsState => {
  const entries = readMockManagedConvars()
  return {
    autoexec_path: MOCK_AUTOEXEC_PATH,
    autoexec_exists: true,
    has_managed_block: entries.length > 0,
    malformed_block: false,
    autoexec_in_launch_options: true,
    entries,
  }
}

export const mockSaveManagedConvars = (
  req: ManagedConvarsMutation
): ManagedConvarsWriteReport => {
  const current = new Map<string, ManagedConvarEntry>()
  for (const e of readMockManagedConvars()) {
    current.set(e.name.toLowerCase(), e)
  }
  const changes: ManagedConvarsWriteReport['changes'] = []
  for (const rawKey of req.remove_keys ?? []) {
    const k = rawKey.trim().toLowerCase()
    const prev = current.get(k)
    if (prev) {
      current.delete(k)
      changes.push({ kind: 'cvar', action: 'remove', key: k, old_value: prev.value })
    }
  }
  for (const [rawKey, rawVal] of Object.entries(req.updates ?? {})) {
    const k = rawKey.trim().toLowerCase()
    const v = String(rawVal).trim()
    const prev = current.get(k)
    if (!prev) {
      current.set(k, { name: k, value: v, line: 0 })
      changes.push({ kind: 'cvar', action: 'add', key: k, new_value: v })
    } else if (prev.value !== v) {
      current.set(k, { name: k, value: v, line: prev.line })
      changes.push({ kind: 'cvar', action: 'replace', key: k, old_value: prev.value, new_value: v })
    }
  }
  const entries = Array.from(current.values()).map((e, idx) => ({ ...e, line: idx + 2 }))
  if (entries.length === 0) {
    localStorage.removeItem(MANAGED_CONVARS_MOCK_KEY)
  } else {
    localStorage.setItem(MANAGED_CONVARS_MOCK_KEY, JSON.stringify(entries))
  }
  return {
    autoexec_path: MOCK_AUTOEXEC_PATH,
    created: false,
    entry_count: entries.length,
    removed_block: entries.length === 0,
    entries,
    changes,
  }
}

export const mockClearManagedConvars = (): ManagedConvarsWriteReport => {
  const prev = readMockManagedConvars()
  localStorage.removeItem(MANAGED_CONVARS_MOCK_KEY)
  return {
    autoexec_path: MOCK_AUTOEXEC_PATH,
    created: false,
    entry_count: 0,
    removed_block: prev.length > 0,
    entries: [],
    changes: prev.map((e) => ({ kind: 'cvar', action: 'remove', key: e.name, old_value: e.value })),
  }
}

export const mockSaveConfigCardFile = (
  defaultFilename: string,
  format: 'png' | 'md' | 'txt',
  content: string
): string => {
  const safeName = defaultFilename.endsWith(`.${format}`) ? defaultFilename : `${defaultFilename}.${format}`
  if (typeof document !== 'undefined' && typeof URL !== 'undefined' && typeof URL.createObjectURL === 'function') {
    try {
      let href = ''
      let revoke = false
      if (format === 'png') {
        href = content.startsWith('data:') ? content : `data:image/png;base64,${content}`
      } else {
        const blob = new Blob([content], { type: 'text/plain;charset=utf-8' })
        href = URL.createObjectURL(blob)
        revoke = true
      }
      const a = document.createElement('a')
      a.href = href
      a.download = safeName
      a.click()
      if (revoke) {
        setTimeout(() => URL.revokeObjectURL(href), 1000)
      }
    } catch {
      // ignore in headless test DOM
    }
  }
  return safeName
}

export const mockApplyConfigDoctorFix = (fixKind: string, target: string): DoctorFixReport => ({
  fix_kind: fixKind,
  summary: `已完成修复 (${fixKind}${target ? `: ${target}` : ''})`,
  fixed_items: target ? [target] : [fixKind],
  backup_paths: [],
  changes: [],
})

export const mockCreatePracticeCFG = (accountID: string): string => {
  const key = `${accountID}:practice.cfg`
  if (Object.prototype.hasOwnProperty.call(mockConfigFiles, key)) {
    throw new Error('practice.cfg 已存在，换个名字')
  }
  mockConfigFiles[key] = '// CS2 跑图练习模板\nsv_cheats 1\nbot_kick\nsv_infinite_ammo 2\nsv_grenade_trajectory_prac_pipreview 1\n'
  return 'practice.cfg'
}

export const mockDeleteConfigFile = (accountID: string, relPath: string): void => {
  delete mockConfigFiles[`${accountID}:${relPath}`]
}

export const mockRenameConfigFile = (accountID: string, oldRelPath: string, newName: string): string => {
  const cleanNew = newName.trim().endsWith('.cfg') ? newName.trim() : `${newName.trim()}.cfg`
  const oldKey = `${accountID}:${oldRelPath}`
  const newKey = `${accountID}:${cleanNew}`
  if (Object.prototype.hasOwnProperty.call(mockConfigFiles, newKey)) {
    throw new Error(`${cleanNew} 已存在，请换一个文件名`)
  }
  mockConfigFiles[newKey] = mockConfigFiles[oldKey] ?? ''
  delete mockConfigFiles[oldKey]
  return cleanNew
}

export const mockExportDiagnosticBundle = (): string => {
  return `C:\\Exports\\cs2backup-diagnostics-${Date.now()}.zip`
}

export const mockCheckForUpdates = (): UpdateCheckResult => ({
  current_version: '2.4.0',
  latest_version: 'v2.4.0',
  has_update: false,
  release_url: 'https://github.com/mu1T/cs2backup111123/releases',
  release_name: 'v2.4.0',
  published_at: new Date().toISOString(),
  notes_summary: '预览模式下模拟检查：当前已是最新版本。',
})

const RESIDUE_GROUP_META: { category: BackupResidueCategory; label: string }[] = [
  { category: 'deleted_cfg', label: '已删除配置留底 (deleted_cfg/)' },
  { category: 'game_cfg_bak', label: '游戏 CFG 修复备份 (.bak.*)' },
  { category: 'localconfig_bak', label: '启动项修复备份 (localconfig.vdf.bak.*)' },
]

let mockBackupResidueItems: BackupResidueItem[] = [
  {
    path: 'backup\\deleted_cfg\\old_practice.cfg.20261115_102030.bak',
    name: 'old_practice.cfg.20261115_102030.bak',
    category: 'deleted_cfg',
    size: 2048,
    modified_at: new Date(Date.now() - 42 * 86400000).toISOString(),
    age_days: 42,
  },
  {
    path: 'C:\\Steam\\steamapps\\common\\Counter-Strike Global Offensive\\game\\csgo\\cfg\\autoexec.cfg.bak.20261215_091500',
    name: 'autoexec.cfg.bak.20261215_091500',
    category: 'game_cfg_bak',
    size: 4096,
    modified_at: new Date(Date.now() - 14 * 86400000).toISOString(),
    age_days: 14,
  },
  {
    path: 'C:\\Steam\\userdata\\123456789\\config\\localconfig.vdf.bak.20261229_201000',
    name: 'localconfig.vdf.bak.20261229_201000',
    category: 'localconfig_bak',
    size: 16384,
    modified_at: new Date(Date.now() - 2 * 86400000).toISOString(),
    age_days: 2,
  },
]

export const mockPreviewBackupCleanup = (minAgeDays = 0): BackupResiduePreview => {
  const safeDays = Math.max(0, Math.floor(minAgeDays || 0))
  const matched = mockBackupResidueItems
    .filter((item) => safeDays <= 0 || item.age_days >= safeDays)
    .map((item) => ({ ...item }))

  const groups: BackupResidueGroup[] = RESIDUE_GROUP_META.map((meta) => {
    const items = matched.filter((it) => it.category === meta.category)
    return {
      category: meta.category,
      label: meta.label,
      file_count: items.length,
      total_bytes: items.reduce((sum, it) => sum + it.size, 0),
    }
  })

  const totalBytes = matched.reduce((sum, it) => sum + it.size, 0)
  return {
    total_files: matched.length,
    total_bytes: totalBytes,
    oldest_at: matched[0]?.modified_at || '',
    newest_at: matched[matched.length - 1]?.modified_at || '',
    min_age_days: safeDays,
    skipped_count: 0,
    groups,
    items: matched,
  }
}

export const mockCleanBackupResidue = (minAgeDays = 0): BackupCleanupResult => {
  const safeDays = Math.max(0, Math.floor(minAgeDays || 0))
  const removed: BackupResidueItem[] = []
  const kept: BackupResidueItem[] = []
  for (const item of mockBackupResidueItems) {
    if (safeDays <= 0 || item.age_days >= safeDays) {
      removed.push(item)
    } else {
      kept.push(item)
    }
  }
  mockBackupResidueItems = kept
  return {
    deleted_files: removed.length,
    freed_bytes: removed.reduce((sum, it) => sum + it.size, 0),
    skipped_files: 0,
    deleted_paths: removed.map((it) => it.path),
    failed_paths: [],
  }
}

export const mockVerifySnapshotIntegrity = (
  accountID: string,
  snapshotID: string,
): SnapshotIntegrityReport => {
  const snaps = mockGetSnapshots(accountID)
  const target = snaps.find((s) => s.id === snapshotID)
  const hashEntries = target && Object.keys(target.file_hashes || {}).length > 0
    ? Object.entries(target.file_hashes)
    : [
        ['local/cfg/cs2_user_convars_0_slot0.vcfg', 'a1b2c3d4e5f60000'],
        ['local/cfg/cs2_user_keys_0_slot0.vcfg', '1122334455660000'],
        ['local/cfg/cs2_video.txt', '9988776655440000'],
      ]
  const files = hashEntries.map(([relPath, hash]) => {
    const prefix = String(hash).toLowerCase().slice(0, 12)
    return {
      rel_path: relPath,
      status: 'ok' as const,
      expected_prefix: prefix,
      actual_prefix: prefix,
      size: 2048,
    }
  })
  return {
    account_id: accountID,
    snapshot_id: snapshotID,
    healthy: true,
    total_checked: files.length,
    ok_count: files.length,
    missing_count: 0,
    tampered_count: 0,
    extra_count: 0,
    skipped_count: 0,
    files,
  }
}

export const mockCheckSwitchLaunchConflict = (
  accountID: string,
  serverMode: string,
): SwitchLaunchConflict => {
  const mode = (serverMode || '').trim().toLowerCase()
  const launchOptions = mockLaunchOptions[accountID] || ''
  const unquoted = launchOptions.replace(/"[^"]*"/g, ' ')
  const tokens = unquoted.split(/\s+/).map((t) => t.toLowerCase()).filter(Boolean)
  const hasPW = tokens.includes('-perfectworld')
  const hasWW = tokens.includes('-worldwide')

  const res: SwitchLaunchConflict = {
    account_id: accountID.trim(),
    requested_mode: mode,
    existing_flag: '',
    existing_mode: '',
    has_conflict: false,
    launch_options: launchOptions,
    message: '',
  }

  if (hasPW && hasWW) {
    res.existing_flag = '-perfectworld / -worldwide'
    res.existing_mode = 'both'
  } else if (hasPW) {
    res.existing_flag = '-perfectworld'
    res.existing_mode = 'perfectworld'
  } else if (hasWW) {
    res.existing_flag = '-worldwide'
    res.existing_mode = 'worldwide'
  }

  if (mode === 'perfectworld' && hasWW) {
    res.has_conflict = true
    res.existing_flag = '-worldwide'
    res.existing_mode = 'worldwide'
    res.message = '该账号启动项已包含 -worldwide（国际服），与本次请求的国服启动参数冲突，可能导致实际进入的区服与预期不一致。'
  } else if (mode === 'worldwide' && hasPW) {
    res.has_conflict = true
    res.existing_flag = '-perfectworld'
    res.existing_mode = 'perfectworld'
    res.message = '该账号启动项已包含 -perfectworld（国服），与本次请求的国际服启动参数冲突，可能导致实际进入的区服与预期不一致。'
  }

  return res
}

// ---- Wave 2 Mocks: External CFG Importer (B1) ----

let mockAutoexecText = [
  '// CS2 Backup Tool Managed Autoexec',
  'sensitivity "1.20"',
  'cl_radar_scale "0.40"',
  'viewmodel_fov "68"',
].join('\n')

const MOCK_IMPORT_CATEGORY_LABELS: Record<string, string> = {
  crosshair: '准星',
  viewmodel: '持枪视角',
  radar: '雷达',
  sensitivity: '灵敏度',
  keybinds: '按键绑定',
  scripts: '脚本/Alias',
  other_convars: '其他安全参数',
}

const MOCK_IMPORT_ORDER = [
  'crosshair',
  'viewmodel',
  'radar',
  'sensitivity',
  'keybinds',
  'scripts',
  'other_convars',
]

export const mockPickExternalCFGFile = (): ExternalCFGFileLoadResult => {
  const content = [
    '// Pro CFG Sample (browser preview)',
    'apply_crosshair_code CSGO-aBcDe-fGhIj-kLmNo-pQrSt-uVwXy',
    'cl_crosshair_gap -2',
    'cl_crosshair_length 2.5',
    'viewmodel_fov 68',
    'viewmodel_offset_x 2.5',
    'cl_radar_scale 0.35',
    'sensitivity 1.25',
    'bind "mwheeldown" "+jump"',
    'cl_righthand 0',
    'sv_cheats 1',
    'unbindall',
  ].join('\n')
  return {
    cancelled: false,
    file_path: 'C:\\Downloads\\pro_config_2026.cfg',
    file_name: 'pro_config_2026.cfg',
    content,
    size_bytes: content.length,
    has_bom: false,
  }
}

export const mockPreviewExternalCFGImport = (
  rawText: string,
  selectedIDs: string[] = [],
  useSelection = false,
): ExternalCFGImportPreview => {
  const lines = (rawText || '').replace(/\r\n/g, '\n').split('\n')
  const items: ExternalCFGImportItem[] = []
  const strippedItems: ExternalCFGStrippedItem[] = []
  let detectedShareCode = ''
  const selectedSet = new Set(selectedIDs || [])

  lines.forEach((rawLine, idx) => {
    const lineNum = idx + 1
    const trimmed = rawLine.trim()
    if (!trimmed || trimmed.startsWith('//')) return
    const tokens = trimmed.split(/\s+/)
    const cmd = tokens[0].toLowerCase()
    const val = tokens.slice(1).join(' ').replace(/^"|"$/g, '')

    if (cmd === 'unbindall' || cmd === 'quit' || cmd === 'exit' || cmd === 'exec') {
      strippedItems.push({
        category: 'destructive',
        category_label: '破坏性/会话/外部调用',
        command: cmd,
        raw_line: trimmed,
        line: lineNum,
        reason: '高风险或外部调用命令，已强制拦截',
      })
      return
    }
    if (cmd.startsWith('sv_') || cmd === 'noclip' || cmd === 'god') {
      strippedItems.push({
        category: 'cheat',
        category_label: '作弊/服务端参数',
        command: cmd,
        raw_line: trimmed,
        line: lineNum,
        reason: '作弊或服务端参数，已强制拦截',
      })
      return
    }
    if (cmd === 'cl_righthand' || cmd === 'cl_bob_lower_amt' || cmd === 'cl_interp_ratio') {
      strippedItems.push({
        category: 'removed_csgo',
        category_label: 'CS2 已移除旧指令',
        command: cmd,
        raw_line: trimmed,
        line: lineNum,
        reason: 'CS:GO 旧版参数在 CS2 中已失效或移除',
      })
      return
    }
    if (cmd.startsWith('sound_device') || cmd.startsWith('setting.') || cmd.startsWith('sdl_')) {
      strippedItems.push({
        category: 'hardware',
        category_label: '硬件/驱动/视频参数',
        command: cmd,
        raw_line: trimmed,
        line: lineNum,
        reason: '宿主机硬件/显示参数，不随外部 CFG 导入',
      })
      return
    }

    let category = 'other_convars'
    let kind: ExternalCFGImportItem['kind'] = 'convar'
    let key = cmd
    let shareCode: string | undefined

    if (cmd === 'apply_crosshair_code' || /^CS(GO)?-[A-Za-z0-9-]+$/.test(trimmed)) {
      category = 'crosshair'
      kind = 'sharecode'
      key = 'crosshair_code'
      shareCode = cmd === 'apply_crosshair_code' ? val : trimmed
      detectedShareCode = shareCode
    } else if (cmd.startsWith('cl_crosshair')) {
      category = 'crosshair'
    } else if (cmd.startsWith('viewmodel_')) {
      category = 'viewmodel'
    } else if (cmd.startsWith('cl_radar') || cmd.startsWith('cl_hud_radar')) {
      category = 'radar'
    } else if (cmd === 'sensitivity' || cmd.startsWith('zoom_sensitivity') || cmd === 'm_yaw') {
      category = 'sensitivity'
    } else if (cmd === 'bind') {
      category = 'keybinds'
      kind = 'keybind'
      key = (tokens[1] || '').replace(/^"|"$/g, '')
    } else if (cmd === 'alias') {
      category = 'scripts'
      kind = 'script'
      key = (tokens[1] || '').replace(/^"|"$/g, '')
    }

    const id = `${category}:${key}:${lineNum}`
    const selected = useSelection ? selectedSet.has(id) : true
    items.push({
      id,
      category,
      category_label: MOCK_IMPORT_CATEGORY_LABELS[category] || category,
      kind,
      key,
      label: key,
      value: val,
      command: trimmed,
      raw_line: trimmed,
      line: lineNum,
      selected,
      ...(shareCode ? { share_code: shareCode } : {}),
    })
  })

  const categories: ExternalCFGCategorySummary[] = MOCK_IMPORT_ORDER.map((cat) => {
    const group = items.filter((it) => it.category === cat)
    return {
      category: cat,
      label: MOCK_IMPORT_CATEGORY_LABELS[cat] || cat,
      total_count: group.length,
      selected_count: group.filter((it) => it.selected).length,
    }
  }).filter((c) => c.total_count > 0)

  const selectedItems = items.filter((it) => it.selected)
  const beforeText = mockAutoexecText
  const addedBlock =
    selectedItems.length > 0
      ? `\n// --- Imported Safe Entries ---\n${selectedItems.map((it) => it.command).join('\n')}`
      : ''
  const afterText = beforeText + addedBlock

  const beforeLines = beforeText.split('\n')
  const afterLines = afterText.split('\n')
  const diffLines: DiffResult['lines'] = beforeLines.map((content, i) => ({
    type: 'same',
    old_line_num: i + 1,
    new_line_num: i + 1,
    content,
  }))
  const extraLines = afterLines.slice(beforeLines.length)
  extraLines.forEach((content, i) => {
    diffLines.push({
      type: 'add',
      old_line_num: 0,
      new_line_num: beforeLines.length + i + 1,
      content,
    })
  })

  return {
    items,
    stripped_items: strippedItems,
    categories,
    ...(detectedShareCode ? { detected_share_code: detectedShareCode } : {}),
    autoexec_path: MOCK_AUTOEXEC_PATH,
    autoexec_exists: true,
    before_text: beforeText,
    after_text: afterText,
    diff: {
      lines: diffLines,
      add_count: extraLines.length,
      del_count: 0,
      mod_count: 0,
    },
    selected_count: selectedItems.length,
    total_safe_count: items.length,
    stripped_count: strippedItems.length,
    has_changes: selectedItems.length > 0,
    cs2_running: false,
    warnings: [],
  }
}

export const mockApplyExternalCFGImport = (
  req: ExternalCFGApplyRequest,
): ExternalCFGApplyResult => {
  const preview = mockPreviewExternalCFGImport(
    req.raw_text,
    req.selected_ids || [],
    req.use_selection,
  )
  const applied = preview.items.filter((it) => it.selected)
  if (applied.length > 0) {
    mockAutoexecText = preview.after_text
  }
  const appliedCategories = Array.from(new Set(applied.map((it) => it.category)))
  return {
    autoexec_path: MOCK_AUTOEXEC_PATH,
    backup_path: `${MOCK_AUTOEXEC_PATH}.bak.20270102_145000`,
    created: false,
    applied_count: applied.length,
    skipped_count: preview.total_safe_count - applied.length,
    stripped_count: preview.stripped_count,
    applied_categories: appliedCategories,
    applied_items: applied,
    diff: preview.diff,
    cs2_running: false,
    changes: applied.map((it) => ({
      kind: it.kind === 'keybind' ? 'bind' : 'convar',
      action: 'add',
      key: it.key,
      new_value: it.value,
      note: req.source_name || '粘贴片段',
    })),
    warnings: [],
  }
}

// ---- Wave 2 Mocks: Scene Profiles, Smurf Clone & Netcafe Temp Mode (B2) ----

const MOCK_SCENE_PRESETS: ScenePresetSuggestion[] = [
  {
    key: 'competitive',
    name: '天梯实战',
    description: '高帧率实战画面与常规竞技 autoexec 配置',
    icon: 'trophy',
  },
  {
    key: 'practice',
    name: '练枪跑图',
    description: '跑图/练枪专用指令与独立练习配置',
    icon: 'target',
  },
  {
    key: 'recording',
    name: '录集锦',
    description: '高画质录制参数与观战演示配置',
    icon: 'video',
  },
]

let mockSceneProfiles: SceneProfile[] = [
  {
    id: 'scene_competitive_01',
    name: '天梯实战',
    description: '4:3 1280×960 拉伸 + 竞技 autoexec',
    icon: 'trophy',
    source_account_id: '123456789',
    created_at: new Date(Date.now() - 5 * 86400 * 1000).toISOString(),
    updated_at: new Date(Date.now() - 2 * 3600 * 1000).toISOString(),
    has_autoexec: true,
    has_video: true,
    video_read_only: true,
    has_launch_options: true,
    launch_options: '-freq 240 -novid +exec autoexec.cfg',
    has_userdata_730: false,
    userdata_730_files: [],
    autoexec_bytes: 4820,
    video_bytes: 1036,
    included_components: ['autoexec', 'video', 'launch_options'],
  },
  {
    id: 'scene_practice_02',
    name: '练枪跑图',
    description: '跑图道具练习指令集 + 常规画质',
    icon: 'target',
    source_account_id: '123456789',
    created_at: new Date(Date.now() - 2 * 86400 * 1000).toISOString(),
    updated_at: new Date(Date.now() - 24 * 3600 * 1000).toISOString(),
    has_autoexec: true,
    has_video: false,
    video_read_only: false,
    has_launch_options: false,
    has_userdata_730: false,
    userdata_730_files: [],
    autoexec_bytes: 3410,
    included_components: ['autoexec'],
  },
]

export const mockGetScenePresetSuggestions = (): ScenePresetSuggestion[] =>
  MOCK_SCENE_PRESETS.map((p) => ({ ...p }))

export const mockListSceneProfiles = (): SceneProfile[] =>
  mockSceneProfiles.map((p) => ({
    ...p,
    userdata_730_files: [...p.userdata_730_files],
    included_components: [...p.included_components],
  }))

export const mockSaveSceneProfile = (req: SaveSceneRequest): SceneProfile => {
  const name = (req.name || '').trim()
  if (!name) {
    throw new Error('场景方案名称不能为空')
  }
  const included: string[] = []
  if (req.include_autoexec) included.push('autoexec')
  if (req.include_video) included.push('video')
  if (req.include_launch_options) included.push('launch_options')
  if (req.include_userdata_730) included.push('userdata_730')
  if (included.length === 0) {
    throw new Error('请至少勾选一项要保存的配置组件')
  }
  const now = new Date().toISOString()
  const existingIdx = req.id ? mockSceneProfiles.findIndex((p) => p.id === req.id) : -1
  const profile: SceneProfile = {
    id: existingIdx >= 0 ? mockSceneProfiles[existingIdx].id : `scene_${Date.now()}`,
    name,
    description: (req.description || '').trim(),
    icon: (req.icon || 'layers').trim(),
    source_account_id: req.account_id || '123456789',
    created_at: existingIdx >= 0 ? mockSceneProfiles[existingIdx].created_at : now,
    updated_at: now,
    has_autoexec: req.include_autoexec,
    has_video: req.include_video,
    video_read_only: req.include_video,
    has_launch_options: req.include_launch_options,
    launch_options: req.include_launch_options ? '-freq 240 +exec autoexec.cfg' : undefined,
    has_userdata_730: req.include_userdata_730,
    userdata_730_files: req.include_userdata_730
      ? ['local/cfg/cs2_user_convars_0_slot0.vcfg', 'local/cfg/cs2_user_keys_0_slot0.vcfg']
      : [],
    autoexec_bytes: req.include_autoexec ? mockAutoexecText.length : undefined,
    video_bytes: req.include_video ? 1036 : undefined,
    included_components: included,
  }
  if (existingIdx >= 0) {
    mockSceneProfiles[existingIdx] = profile
  } else {
    mockSceneProfiles = [profile, ...mockSceneProfiles]
  }
  return { ...profile }
}

export const mockApplySceneProfile = (req: ApplySceneRequest): ApplySceneResult => {
  const profile = mockSceneProfiles.find((p) => p.id === req.profile_id)
  if (!profile) {
    throw new Error(`场景方案不存在: ${req.profile_id}`)
  }
  const useDefault =
    !req.apply_autoexec && !req.apply_video && !req.apply_launch_options && !req.apply_userdata_730
  const applyAutoexec = (useDefault ? profile.has_autoexec : req.apply_autoexec) && profile.has_autoexec
  const applyVideo = (useDefault ? profile.has_video : req.apply_video) && profile.has_video
  const applyLaunch = !useDefault && req.apply_launch_options && profile.has_launch_options
  const applyUserdata =
    (useDefault ? profile.has_userdata_730 : req.apply_userdata_730) && profile.has_userdata_730

  const applied: string[] = []
  if (applyAutoexec) applied.push('autoexec')
  if (applyVideo) applied.push('video')
  if (applyLaunch) applied.push('launch_options')
  if (applyUserdata) applied.push('userdata_730')

  return {
    profile_id: profile.id,
    profile_name: profile.name,
    account_id: req.account_id || profile.source_account_id || '123456789',
    rollback_snapshot_id: `scene_pre_${Date.now()}`,
    autoexec_backup_path: applyAutoexec ? `${MOCK_AUTOEXEC_PATH}.bak.${Date.now()}` : undefined,
    autoexec_applied: applyAutoexec,
    video_applied: applyVideo,
    video_read_only_kept: applyVideo && profile.video_read_only,
    launch_options_applied: applyLaunch,
    launch_options_value: applyLaunch ? profile.launch_options : undefined,
    userdata_730_applied: applyUserdata,
    userdata_730_files: applyUserdata ? [...profile.userdata_730_files] : [],
    applied_components: applied,
  }
}

export const mockDeleteSceneProfile = (profileID: string): void => {
  mockSceneProfiles = mockSceneProfiles.filter((p) => p.id !== profileID)
}

export const mockCloneAccountConfig = (req: SmurfCloneRequest): SmurfCloneResult => {
  const source = (req.source_account_id || '').trim()
  const targets = (req.target_account_ids || []).filter(Boolean)
  if (!source) throw new Error('请选择源账号')
  if (targets.length === 0) throw new Error('请至少选择一个目标小号')
  if (targets.includes(source)) throw new Error('不能将账号克隆到自身')

  let categories = [...(req.categories || ['keys', 'convars', 'machine', 'other'])]
  if (req.preserve_target_video) {
    categories = categories.filter((c) => c !== 'video')
  }
  const results: SmurfCloneTargetResult[] = targets.map((targetID) => ({
    target_account_id: targetID,
    success: true,
    rollback_snapshot_id: `clone_pre_${targetID}_${Date.now()}`,
    copied_count: categories.length + 1,
    restored_files: [
      'local/cfg/cs2_user_keys_0_slot0.vcfg',
      'local/cfg/cs2_user_convars_0_slot0.vcfg',
    ],
    launch_options_restored: categories.includes('launch_options'),
    launch_options_skipped: !categories.includes('launch_options'),
  }))
  return {
    source_account_id: source,
    source_snapshot_id: `src_${Date.now()}`,
    categories,
    preserve_target_video: req.preserve_target_video,
    total_targets: targets.length,
    success_count: results.length,
    failed_count: 0,
    results,
  }
}

let mockNetcafeSession: NetcafeSessionStatus = {
  active: false,
  baseline_had_730: false,
  baseline_had_cfg: false,
  baseline_video_read_only: false,
  baseline_cfg_inventory: [],
  added_cfg_files: [],
  applied_userdata_730: false,
  applied_cfg_count: 0,
  launch_options_modified: false,
}

export const mockGetNetcafeSessionStatus = (): NetcafeSessionStatus => ({
  ...mockNetcafeSession,
  baseline_cfg_inventory: [...mockNetcafeSession.baseline_cfg_inventory],
  added_cfg_files: [...mockNetcafeSession.added_cfg_files],
})

export const mockPickNetcafePortablePackage = (): string =>
  'C:\\Users\\Player\\Desktop\\ZywOo_CS2_portable_20270102.zip'

export const mockEnterNetcafeSession = (req: EnterNetcafeRequest): NetcafeSessionStatus => {
  if (mockNetcafeSession.active) {
    throw new Error('当前已处于网吧临时模式，请先退出并还原原机配置')
  }
  const sourceType = req.source_type || (req.zip_path ? 'zip' : 'backup')
  const sourceLabel =
    sourceType === 'zip'
      ? (req.zip_path || 'ZywOo_CS2_portable.zip').split(/[\\/]/).pop() || 'portable.zip'
      : `本地备份 (${req.source_backup_id || '123456789'})`
  mockNetcafeSession = {
    active: true,
    session_id: `nc_${Date.now()}`,
    target_account_id: req.target_account_id || '123456789',
    source_type: sourceType,
    source_label: sourceLabel,
    source_id: req.source_backup_id || 'remote_temp_netcafe',
    temp_imported_source_id: sourceType === 'zip' ? 'remote_temp_netcafe' : undefined,
    started_at: new Date().toISOString(),
    baseline_had_730: true,
    baseline_had_cfg: true,
    baseline_video_read_only: false,
    baseline_cfg_inventory: ['autoexec.cfg', 'boot.vcfg'],
    added_cfg_files: req.apply_game_cfg ? ['my_practice.cfg', 'nades.cfg'] : [],
    applied_userdata_730: req.apply_userdata_730,
    applied_cfg_count: req.apply_game_cfg ? 3 : 0,
    launch_options_modified: req.apply_launch_options,
    baseline_launch_options: '',
    applied_launch_options: req.apply_launch_options ? '-freq 240 +exec autoexec.cfg' : undefined,
  }
  return mockGetNetcafeSessionStatus()
}

export const mockExitNetcafeSession = (req: ExitNetcafeRequest): ExitNetcafeResult => {
  if (!mockNetcafeSession.active) {
    throw new Error('当前没有进行中的网吧临时会话')
  }
  const prev = mockNetcafeSession
  mockNetcafeSession = {
    active: false,
    baseline_had_730: false,
    baseline_had_cfg: false,
    baseline_video_read_only: false,
    baseline_cfg_inventory: [],
    added_cfg_files: [],
    applied_userdata_730: false,
    applied_cfg_count: 0,
    launch_options_modified: false,
  }
  return {
    session_id: prev.session_id || 'nc_mock',
    target_account_id: prev.target_account_id || '123456789',
    restored_userdata_730: prev.applied_userdata_730,
    restored_cfg_files: [...prev.baseline_cfg_inventory],
    deleted_cfg_files: [...prev.added_cfg_files],
    restored_launch_options: prev.launch_options_modified && !req.skip_launch_options,
    restored_launch_options_value: prev.baseline_launch_options || '',
    deleted_temp_import_id: req.delete_temp_import ? prev.temp_imported_source_id : undefined,
    warnings: [],
  }
}

// ---- Wave 2 Mocks: Demo Recording Manager (B3) ----

let mockDemoFiles: DemoFileInfo[] = [
  {
    name: 'match730_0037124891023481923_1849201923_129.dem',
    rel_path: 'replays/match730_0037124891023481923_1849201923_129.dem',
    folder: 'replays',
    size_bytes: 492 * 1024 * 1024,
    has_info_sidecar: true,
    info_size_bytes: 64 * 1024,
    mod_time: new Date(Date.now() - 45 * 86400 * 1000).toISOString(),
    age_days: 45,
  },
  {
    name: 'match730_0037289104829102384_0928371625_130.dem',
    rel_path: 'replays/match730_0037289104829102384_0928371625_130.dem',
    folder: 'replays',
    size_bytes: 318 * 1024 * 1024,
    has_info_sidecar: true,
    info_size_bytes: 48 * 1024,
    mod_time: new Date(Date.now() - 12 * 86400 * 1000).toISOString(),
    age_days: 12,
  },
  {
    name: 'mirage_clutch_pov.dem',
    rel_path: 'csgo/mirage_clutch_pov.dem',
    folder: 'csgo',
    size_bytes: 126 * 1024 * 1024,
    has_info_sidecar: false,
    info_size_bytes: 0,
    mod_time: new Date(Date.now() - 2 * 86400 * 1000).toISOString(),
    age_days: 2,
  },
]

export const mockScanDemoFiles = (): DemoScanReport => {
  const items = mockDemoFiles.map((d) => ({ ...d }))
  const totalBytes = items.reduce((sum, d) => sum + d.size_bytes + d.info_size_bytes, 0)
  return {
    items,
    total_count: items.length,
    total_bytes: totalBytes,
    replays_dir:
      'C:\\Steam\\steamapps\\common\\Counter-Strike Global Offensive\\game\\csgo\\replays',
    csgo_dir: 'C:\\Steam\\steamapps\\common\\Counter-Strike Global Offensive\\game\\csgo',
    skipped_symlinks: 0,
  }
}

export const mockDeleteDemoFiles = (relPaths: string[]): DemoDeleteResult => {
  const targetSet = new Set(relPaths || [])
  const deletedRelPaths: string[] = []
  const skippedRelPaths: string[] = []
  let sidecarsDeleted = 0
  let freedBytes = 0

  const remaining: DemoFileInfo[] = []
  for (const item of mockDemoFiles) {
    if (targetSet.has(item.rel_path)) {
      deletedRelPaths.push(item.rel_path)
      freedBytes += item.size_bytes + item.info_size_bytes
      if (item.has_info_sidecar) sidecarsDeleted += 1
      targetSet.delete(item.rel_path)
    } else {
      remaining.push(item)
    }
  }
  for (const missing of targetSet) {
    skippedRelPaths.push(missing)
  }
  mockDemoFiles = remaining
  return {
    deleted_count: deletedRelPaths.length,
    sidecars_deleted: sidecarsDeleted,
    freed_bytes: freedBytes,
    skipped_symlinks: 0,
    deleted_rel_paths: deletedRelPaths,
    skipped_rel_paths: skippedRelPaths,
    failed_rel_paths: [],
  }
}

export const mockOpenDemoFolder = (): void => {
  console.log('[Mock] Opened CS2 Demo replays folder')
}

// ---- Wave 2 Mocks: WebDAV Cloud Snapshot Sync (B4) ----

let mockWebDAVConfig: WebDAVConfigView = {
  enabled: false,
  endpoint_url: 'https://dav.jianguoyun.com/dav',
  remote_path: '/cs2backup',
  username: '',
  has_password: false,
  allow_insecure_http: false,
  last_sync_at: '',
  last_sync_summary: '',
}

let mockWebDAVToUpload: WebDAVSyncItem[] = [
  {
    account_id: '123456789',
    snapshot_id: '20261104_183000',
    created_at: new Date(Date.now() - 2 * 3600 * 1000).toISOString(),
    note: '天梯实战配置快照',
    manifest_sha256: 'a1b2c3d4e5f6000011223344',
    zip_size: 18432,
    total_files: 4,
    remote_file: 'snapshots/123456789/20261104_183000.zip',
    device_name: 'DESKTOP-CS2',
  },
]

let mockWebDAVToDownload: WebDAVSyncItem[] = [
  {
    account_id: '12345678',
    snapshot_id: '20261220_211500',
    created_at: new Date(Date.now() - 4 * 86400 * 1000).toISOString(),
    note: '网吧便携端上传快照',
    manifest_sha256: 'ffeeddccbbaa998877665544',
    zip_size: 14200,
    total_files: 3,
    remote_file: 'snapshots/12345678/20261220_211500.zip',
    device_name: 'LAPTOP-AWAY',
  },
]

export const mockGetWebDAVConfig = (): WebDAVConfigView => ({ ...mockWebDAVConfig })

export const mockSaveWebDAVConfig = (req: WebDAVSaveConfigRequest): WebDAVConfigView => {
  const endpoint = (req.endpoint_url || '').trim().replace(/\/+$/, '')
  if (req.enabled && !endpoint) {
    throw new Error('WebDAV 服务器地址不能为空')
  }
  if (endpoint.toLowerCase().startsWith('http://') && !req.allow_insecure_http) {
    throw new Error('默认仅允许 HTTPS 连接；如确需连接局域网 HTTP NAS，请开启允许不安全 HTTP 选项')
  }
  let hasPassword = mockWebDAVConfig.has_password
  if (req.clear_password) {
    hasPassword = false
  } else if (req.password && req.password.trim() !== '') {
    hasPassword = true
  }
  mockWebDAVConfig = {
    ...mockWebDAVConfig,
    enabled: Boolean(req.enabled),
    endpoint_url: endpoint,
    remote_path: (req.remote_path || '/cs2backup').trim() || '/cs2backup',
    username: (req.username || '').trim(),
    has_password: hasPassword,
    allow_insecure_http: Boolean(req.allow_insecure_http),
  }
  return { ...mockWebDAVConfig }
}

export const mockTestWebDAVConnection = (
  req: WebDAVSaveConfigRequest,
): WebDAVConnectionTestResult => {
  const endpoint = (req.endpoint_url || '').trim()
  if (!endpoint) {
    throw new Error('WebDAV 服务器地址不能为空')
  }
  if (endpoint.toLowerCase().startsWith('http://') && !req.allow_insecure_http) {
    throw new Error('默认仅允许 HTTPS 连接；如确需连接局域网 HTTP NAS，请开启允许不安全 HTTP 选项')
  }
  return {
    success: true,
    status_code: 207,
    remote_path_exists: true,
    latency_ms: 82,
    server: 'MockWebDAV/2.5',
    message: 'WebDAV 连接与凭据验证成功（预览模式模拟）',
  }
}

export const mockPreviewWebDAVSync = (): WebDAVSyncPreview => ({
  local_total: 2 + mockWebDAVToUpload.length,
  remote_total: 2 + mockWebDAVToDownload.length,
  to_upload: mockWebDAVToUpload.map((it) => ({ ...it })),
  to_download: mockWebDAVToDownload.map((it) => ({ ...it })),
  skipped_count: 2,
  conflicts: [],
  checked_at: new Date().toISOString(),
})

export const mockSyncWebDAV = (direction: string): WebDAVSyncResult => {
  const dir = (direction || 'both').toLowerCase()
  const startedAt = new Date().toISOString()
  let uploaded: WebDAVSyncItem[] = []
  let downloaded: WebDAVSyncItem[] = []

  if (dir === 'push' || dir === 'both') {
    uploaded = mockWebDAVToUpload.map((it) => ({ ...it }))
    mockWebDAVToUpload = []
  }
  if (dir === 'pull' || dir === 'both') {
    downloaded = mockWebDAVToDownload.map((it) => ({ ...it }))
    mockWebDAVToDownload = []
  }

  const uploadedBytes = uploaded.reduce((sum, it) => sum + (it.zip_size || 0), 0)
  const downloadedBytes = downloaded.reduce((sum, it) => sum + (it.zip_size || 0), 0)
  const completedAt = new Date().toISOString()
  const summary = `WebDAV 同步完成（${dir}）：上传 ${uploaded.length} 个，下载 ${downloaded.length} 个，跳过 2 个，冲突 0 个`
  mockWebDAVConfig = {
    ...mockWebDAVConfig,
    last_sync_at: completedAt,
    last_sync_summary: summary,
  }
  return {
    direction: dir,
    started_at: startedAt,
    completed_at: completedAt,
    uploaded,
    downloaded,
    skipped_count: 2,
    conflicts: [],
    uploaded_bytes: uploadedBytes,
    downloaded_bytes: downloadedBytes,
    summary,
  }
}
