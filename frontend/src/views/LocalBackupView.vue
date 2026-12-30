<script setup lang="ts">
import { ref, computed, watch, defineAsyncComponent, onMounted, onUnmounted } from 'vue'
import type {
  AppSettings,
  UserCardInfo,
  SnapshotInfo,
  CrosshairSaveResult,
  ViewmodelWriteReport,
} from '../types'
import SvgIcon from '../components/SvgIcon.vue'
import DiffModal from '../components/DiffModal.vue'
import VideoSettingsModal from '../components/VideoSettingsModal.vue'
import CrosshairModal from '../components/CrosshairModal.vue'
import TextEditorModal from '../components/TextEditorModal.vue'
import ConfirmModal from '../components/ConfirmModal.vue'
import RestoreSourceModal from '../components/RestoreSourceModal.vue'
import GameCfgCard from '../components/GameCfgCard.vue'
import CfgVersionPickerModal from '../components/CfgVersionPickerModal.vue'
import AccountConfigCard from '../components/AccountConfigCard.vue'
import ConfigOverviewModal from '../components/ConfigOverviewModal.vue'
import LocalToastStack from '../components/local/LocalToastStack.vue'
import AccountMasterPanel from '../components/local/AccountMasterPanel.vue'
import LocalCommandBar from '../components/local/LocalCommandBar.vue'
import SnapshotsModal from '../components/local/SnapshotsModal.vue'
import LaunchOptionsModal from '../components/local/LaunchOptionsModal.vue'
import SwitchAccountModal from '../components/local/SwitchAccountModal.vue'
import PortableExportModal from '../components/local/PortableExportModal.vue'
import {
  subscribeToUserUpdates,
  onWailsEvent,
  openPathInExplorer,
  getBackupRetention,
  listGameCFGVersions,
  exportPortablePackage,
  importPortablePackage,
} from '../utils/wails'
import { formatSize } from '../utils/format'
import { describeCrosshairToggle, type AccountSummary } from '../utils/accountSummary'
import { useToast } from '../composables/useToast'
import { useConfirm } from '../composables/useConfirm'
import { useCrosshair } from '../composables/useCrosshair'
import { useViewmodel } from '../composables/useViewmodel'
import { useConfigOverview } from '../composables/useConfigOverview'
import { usePaths } from '../composables/usePaths'
import { useSteamProcess } from '../composables/useSteamProcess'
import { useVideoSummary } from '../composables/useVideoSummary'
import { useGameCfg } from '../composables/useGameCfg'
import { useLaunchOptions } from '../composables/useLaunchOptions'
import { useBackup, type RestoreSourcePayload } from '../composables/useBackup'
import { useSnapshots } from '../composables/useSnapshots'
import { useAccounts } from '../composables/useAccounts'
import { useModals } from '../composables/useModals'
import { useHibernationGuard } from '../utils/hibernation'

const props = defineProps<{
  os?: string
  arch?: string
  rememberedAccountId?: string
  backupSyncSeq?: number
  appSettings?: AppSettings
  savedPaths?: {
    seq: number
    steamPath: string
    backupPath: string
    cs2Path: string
  } | null
}>()

const emit = defineEmits<{
  (e: 'log-action', message: string): void
  (e: 'open-settings'): void
  (e: 'select-account', accountId: string): void
}>()

// State
const actionLoading = ref(false)

// 提示条与确认框各是一块独立状态，见 composables/。
const { errorMsg, successMsg, infoTitle, infoMsg, showMessage, showNotice, clearNotice } = useToast()
const {
  confirmState,
  showConfirm,
  onConfirmModalConfirm,
  onConfirmModalSecondary,
  onConfirmModalCancel,
} = useConfirm()

// 准星摘要与编辑器弹窗：账号卡上只展示关键值与分享码，完整编辑在弹窗里。
const {
  modalVisible: crosshairModalVisible,
  summary: crosshairSummary,
  shareCode: crosshairShareCode,
  toggle: crosshairToggle,
  currentCrosshair,
  load: loadCrosshairSummary,
  open: openCrosshairModal,
  close: closeCrosshairModal,
  handleSaved: handleCrosshairSavedRaw,
} = useCrosshair({
  showMessage,
  logAction: (msg) => emit('log-action', msg),
})

const handleCrosshairSaved = async (result: CrosshairSaveResult) => {
  await handleCrosshairSavedRaw(result, selectedAccountId.value)
  if (selectedAccountId.value && selectedAccountId.value !== 'game_cfg') {
    await loadConfigOverview(selectedAccountId.value)
  }
}

// 持枪视角工坊弹窗采用异步懒加载，确保 Three.js 拆入独立 chunk 不影响首屏。
const ViewmodelModal = defineAsyncComponent(() => import('../components/ViewmodelModal.vue'))

const {
  modalVisible: viewmodelModalVisible,
  summaryText: viewmodelSummaryText,
  sourceLabel: viewmodelSourceLabel,
  fromAutoexec: viewmodelFromAutoexec,
  loading: viewmodelLoading,
  load: loadViewmodelSummary,
  open: openViewmodelModal,
  close: closeViewmodelModal,
  handleSaved: handleViewmodelSavedRaw,
} = useViewmodel({
  showMessage,
  logAction: (msg) => emit('log-action', msg),
})

const handleViewmodelSaved = async (report: ViewmodelWriteReport) => {
  await handleViewmodelSavedRaw(report, selectedAccountId.value)
  if (selectedAccountId.value && selectedAccountId.value !== 'game_cfg') {
    await loadConfigOverview(selectedAccountId.value)
  }
}

const {
  modalVisible: configOverviewVisible,
  initialTab: configOverviewInitialTab,
  profile: configOverviewProfile,
  doctorReport: configOverviewDoctorReport,
  summary: configOverviewSummary,
  open: openConfigOverview,
  close: closeConfigOverview,
  load: loadConfigOverview,
} = useConfigOverview()

// 从配置总览打开 autoexec.cfg 或启动项时保留配置总览在底层，
// 关闭子弹窗后直接回到上一级页面（子弹窗 z-index 均高于配置总览，且由 modalStack/a11y LIFO 栈管理）。
const handleOpenCfgFromDoctor = (filename: string) => {
  openTextEditor(filename, 'game')
}

const handleFocusLaunchOptionsFromDoctor = () => {
  openLaunchOptionsModal()
}

const handleKeybindsChanged = () => {
  void loadCfgFiles()
  if (selectedAccountId.value && selectedAccountId.value !== 'game_cfg') {
    void loadConfigOverview(selectedAccountId.value)
    void loadLaunchOptions(selectedAccountId.value)
  }
}

// 三个路径（Steam / 备份 / 手动 CS2 目录）与「打开资源管理器」。
const {
  steamPathInput,
  backupPathInput,
  cs2CfgPath,
  loadSteamPath,
  loadBackupPath,
  loadCS2CFGPath,
  loadCS2PathOverride,
  handlePathSaved,
  handleAutoDetect,
  openSteamInExplorer: handleOpenSteamInExplorer,
  openBackupInExplorer: handleOpenBackupInExplorer,
} = usePaths({
  showMessage,
  logAction: (msg) => emit('log-action', msg),
  reloadAfterPathChange: async () => {
    await loadUsers()
    await loadCS2CFGPath()
    await loadBackedUpAccounts()
    await loadCfgFiles()
    await loadCrosshairSummary(selectedAccountId.value)
    if (selectedAccountId.value && selectedAccountId.value !== 'game_cfg') {
      await loadViewmodelSummary(selectedAccountId.value)
      await loadConfigOverview(selectedAccountId.value)
    }
  },
})

const openUnifiedSettings = () => {
  emit('open-settings')
}

watch(
  () => props.savedPaths?.seq,
  (seq) => {
    if (!seq || !props.savedPaths) return
    void handlePathSaved({
      steamPath: props.savedPaths.steamPath,
      backupPath: props.savedPaths.backupPath,
      cs2Path: props.savedPaths.cs2Path,
    })
  }
)

// Steam 客户端进程与账号切换。
const {
  isSteamActive,
  steamCheckLoading,
  steamActionLoading,
  switchModalVisible,
  switchTargetUser,
  switchActionLoading,
  checkSteamStatus,
  shutdown: handleManualShutdownSteam,
  start: handleStartSteam,
  requestSwitch: handleSwitchAccount,
  confirmSwitch: confirmSwitchAccount,
  closeSwitchModal,
} = useSteamProcess({
  showMessage,
  logAction: (msg) => emit('log-action', msg),
  reloadUsers: () => loadUsers(),
})

// 账号卡片上的画质摘要与右侧两个快捷动作。纯计算在 utils/videoSummary.ts。
const video = useVideoSummary({
  showMessage,
  logAction: (msg) => emit('log-action', msg),
  setBusy: (busy) => {
    actionLoading.value = busy
  },
  confirm: (opts) => showConfirm(opts),
})

const {
  resolutionText: videoResolutionText,
  refreshRateText: videoRefreshRateText,
  defaultPreset: videoDefaultPreset,
  rawSettings: currentRawVideoSettings,
  readOnly: isVideoReadOnly,
  loading: videoSettingsLoading,
  isDefaultPresetApplied,
  load: loadAccountVideoSummary,
} = video

/** 摘要条上的「锁定 / 解锁」按钮：作用于当前选中账号。 */
const handleToggleReadOnlyLock = () => video.toggleReadOnly(selectedAccountId.value)

/** 摘要条上的「套用默认预设」按钮：没传账号时作用于当前选中账号。 */
const handleApplyDefaultVideoPresetQuick = (u?: UserCardInfo) => {
  const target = u || selectedUser.value
  if (!target) return
  return video.applyDefaultPresetTo(target.account_id, target.username)
}

// 共享游戏 CFG 目录的扫描结果与勾选。清单由后端扫描得出，不维护硬编码列表。
const {
  files: cfgFiles,
  selected: cfgSelected,
  scanning: cfgScanning,
  quickFiles: quickCfgFiles,
  load: loadCfgFiles,
  selectAll: selectAllCfgFiles,
  selectOnlyCustom: selectOnlyCustomCfg,
  toggle: toggleCfgFile,
  backupAll: handleBackupAllCFG,
  backupCustom: handleBackupCustomCFG,
  backupChecked: handleBackupCheckedCFG,
  restore: restoreGameCFGNow,
  rollback: handleRollbackCFG,
} = useGameCfg({
  showMessage,
  logAction: (msg) => emit('log-action', msg),
  setBusy: (busy) => {
    actionLoading.value = busy
  },
  confirm: (opts) => showConfirm(opts),
  cfgDir: () => cs2CfgPath.value,
  afterRestore: async () => {
    await checkRollbackStatus()
    await loadGameCFGVersions()
    await loadCrosshairSummary(selectedAccountId.value)
    if (selectedAccountId.value && selectedAccountId.value !== 'game_cfg') {
      await loadViewmodelSummary(selectedAccountId.value)
      await loadConfigOverview(selectedAccountId.value)
    }
  },
})

/** 通用 CFG 的历史版本，最新的在前。用来给「还原」提供版本选择。 */
const cfgVersions = ref<string[]>([])

async function loadGameCFGVersions() {
  try {
    cfgVersions.value = await listGameCFGVersions()
  } catch {
    cfgVersions.value = []
  }
}

/** 还原通用 CFG：先弹版本选择，选完再走确认框。 */
const cfgVersionPickerVisible = ref(false)

const handleRestoreCFG = async () => {
  await loadGameCFGVersions()
  cfgVersionPickerVisible.value = true
}

const confirmRestoreCFG = (version: string) => {
  cfgVersionPickerVisible.value = false
  restoreGameCFGNow(version || undefined)
}

// 画质设置弹窗与内置文本编辑器的开关状态。
const modals = useModals({
  showMessage,
  logAction: (msg) => emit('log-action', msg),
  selectedUser: () => selectedUser.value,
  selectedAccountID: () => selectedAccountId.value,
  reloadVideoSummary: (aid) => loadAccountVideoSummary(aid),
})

const {
  videoVisible: videoModalVisible,
  videoTargetAccountId,
  videoTargetUsername,
  textEditorVisible: isTextEditorOpen,
  textEditorFile: textEditorInitialFile,
  textEditorScope: textEditorInitialScope,
  openVideoGuarded: openVideoModal,
  closeVideo: closeVideoModal,
  handleVideoSaved: handleVideoSettingsSaved,
  openTextEditor,
  openEditorFromDiff: handleOpenEditorFromDiff,
  closeTextEditor: closeTextEditorModal,
  handleTextEditorSaved: handleTextEditorSavedRaw,
} = modals

const handleTextEditorSaved = (filename: string) => {
  handleTextEditorSavedRaw(filename)
  if (selectedAccountId.value && selectedAccountId.value !== 'game_cfg') {
    void loadConfigOverview(selectedAccountId.value)
  }
}

// CS2 启动项：读取、快捷开关、编辑保存。纯文本处理在 utils/launchOptions.ts。
const launch = useLaunchOptions({
  showMessage,
  logAction: (msg) => emit('log-action', msg),
  setBusy: (busy) => {
    actionLoading.value = busy
  },
  copy: (text, onSuccess) => {
    void copyToClipboard(text, onSuccess)
  },
  markSteamStopped: () => {
    isSteamActive.value = false
  },
})

const {
  current: currentLaunchOptions,
  editVisible: editLaunchOptionsVisible,
  editInput: editLaunchOptionsInput,
  steamPromptVisible: launchOptionsSteamPromptVisible,
  copySuccess: copyOptionsSuccess,
  accountOptionsMap: accountLaunchOptionsMap,
  syncOptionsLoading: syncLaunchOptionsLoading,
  load: loadLaunchOptions,
  loadAccountOptions: loadOtherAccountLaunchOptions,
  copyCurrent: handleCopyLaunchOptions,
  openEdit: openEditLaunchOptions,
  toggleInModal: togglePresetInModal,
} = launch

/** 编辑弹窗保存：作用于当前选中账号，可选同步至其他勾选账号。 */
const handleSaveLaunchOptions = async (syncTargetIds?: string[]) => {
  await launch.save(selectedAccountId.value, syncTargetIds || [])
  if (selectedAccountId.value && selectedAccountId.value !== 'game_cfg') {
    await loadConfigOverview(selectedAccountId.value)
  }
}
/** 「需要先退出 Steam」确认框：作用于当前选中账号。 */
const confirmSaveLaunchOptions = async (shouldExitSteam: boolean) => {
  await launch.confirmSave(selectedAccountId.value, shouldExitSteam)
  if (selectedAccountId.value && selectedAccountId.value !== 'game_cfg') {
    await loadConfigOverview(selectedAccountId.value)
  }
}

// 用户配置的备份 / 还原 / 撤销还原。
const backupHook = useBackup({
  showMessage,
  showNotice,
  logAction: (msg) => emit('log-action', msg),
  setBusy: (busy) => {
    actionLoading.value = busy
  },
  confirm: (opts) => showConfirm(opts),
  reloadSnapshots: (aid) => loadSnapshots(aid),
  getSnapshots: () => snapshots.value,
  reloadAccountDetail: async (aid) => {
    await loadAccountVideoSummary(aid)
    await loadLaunchOptions(aid)
    await loadCrosshairSummary(aid)
    await loadViewmodelSummary(aid)
    await loadConfigOverview(aid)
  },
  markSteamStopped: () => {
    isSteamActive.value = false
  },
})

const {
  backedUpAccounts,
  backupLaunchOptions,
  remoteBackups,
  canRollbackUser,
  canRollbackGameCFG,
  restoreSourceModalVisible,
  loadBackedUpAccounts,
  closeRestoreSource: closeRestoreSourceModal,
  offerPrune,
} = backupHook

const restoreSourceInitialType = ref<'self' | 'other' | 'snapshot' | undefined>(undefined)
const restoreSourceInitialSnapshotId = ref<string | undefined>(undefined)

/** 备份当前选中账号。 */
const handleBackupSelectedUser = () => backupHook.backup(selectedAccountId.value)
/** 打开「还原来源」弹窗。 */
const openRestoreSourceModal = () => {
  restoreSourceInitialType.value = undefined
  restoreSourceInitialSnapshotId.value = undefined
  backupHook.openRestoreSource(selectedAccountId.value)
}
/** 关闭「还原来源」弹窗并清理预选状态。 */
const handleCloseRestoreSourceModal = () => {
  closeRestoreSourceModal()
  restoreSourceInitialType.value = undefined
  restoreSourceInitialSnapshotId.value = undefined
}
/** 「还原来源」弹窗点了确认。 */
const handleConfirmRestoreSource = (payload: RestoreSourcePayload) => {
  restoreSourceInitialType.value = undefined
  restoreSourceInitialSnapshotId.value = undefined
  return backupHook.confirmRestore(selectedAccountId.value, payload)
}
/** 撤销当前账号的上一次还原。 */
const handleRollbackUser = () => backupHook.rollbackUser(selectedAccountId.value)
/** 重查撤销状态。 */
const checkRollbackStatus = () => backupHook.checkRollbackStatus(selectedAccountId.value)

// 主工作台一键便携 ZIP 导入 / 导出
const portableExportVisible = ref(false)
const portableBusy = ref(false)

useHibernationGuard(computed(() => portableExportVisible.value || portableBusy.value))

const openPortableExportModal = () => {
  portableExportVisible.value = true
}

const handleSubmitPortableExport = async (payload: {
  accountId: string
  name: string
  includeUserdata: boolean
  includeCfg: boolean
}) => {
  if (portableBusy.value) return
  portableBusy.value = true
  try {
    const savedPath = await exportPortablePackage(
      payload.accountId,
      payload.name,
      payload.includeCfg,
      payload.includeUserdata
    )
    if (!savedPath || !savedPath.trim()) return
    portableExportVisible.value = false
    showMessage(`离线便携包已导出：${savedPath}`)
    emit('log-action', `主工作台导出便携包: ${savedPath}`)
  } catch (err: any) {
    showMessage(`导出便携包失败: ${err?.message || err}`, true)
  } finally {
    portableBusy.value = false
  }
}

const handleImportPortable = async () => {
  if (portableBusy.value) return
  portableBusy.value = true
  try {
    const res = await importPortablePackage()
    if (!res) return
    await loadBackedUpAccounts()
    showMessage(
      `已导入便携包 [${res.account_id}]（${res.total_files} 个文件，${formatSize(res.total_bytes)}），点账号卡「还原」即可选择应用`
    )
    emit('log-action', `主工作台导入便携包: ${res.account_id}`)
  } catch (err: any) {
    showMessage(`导入便携包失败: ${err?.message || err}`, true)
  } finally {
    portableBusy.value = false
  }
}

// 配置快照：列表、新建、还原、删除、差异比对。
const snaps = useSnapshots({
  showMessage,
  showNotice,
  logAction: (msg) => emit('log-action', msg),
  setBusy: (busy) => {
    actionLoading.value = busy
  },
  confirm: (opts) => showConfirm(opts),
  reloadBackedUpAccounts: () => loadBackedUpAccounts(),
  reloadAccountDetail: async (aid) => {
    await checkRollbackStatus()
    await loadAccountVideoSummary(aid)
    await loadLaunchOptions(aid)
    await loadCrosshairSummary(aid)
    await loadViewmodelSummary(aid)
    await loadConfigOverview(aid)
  },
  markSteamStopped: () => {
    isSteamActive.value = false
  },
})

const {
  list: snapshots,
  loading: snapshotsLoading,
  note: newSnapshotNote,
  modalVisible: snapshotsModalVisible,
  diffVisible: diffModalVisible,
  diffSnapshotId: diffModalSnapshotId,
  diffTargetSnapshotId: diffModalTargetSnapshotId,
  diffItems,
  diffLoading,
  compareBaseId,
  load: loadSnapshots,
  close: closeSnapshotsModal,
} = snaps

/** 打开快照面板。 */
const openSnapshotsModal = () => {
  void snaps.open(selectedAccountId.value)
}
/** 为当前账号新建快照。 */
const handleCreateSnapshot = () => snaps.create(selectedAccountId.value)
/** 还原某个快照。 */
const handleRestoreSnapshot = (snap: SnapshotInfo) => snaps.restore(selectedAccountId.value, snap)
/** 针对指定快照打开「选择性还原」弹窗。 */
const handleSelectiveRestoreSnapshot = (snap: SnapshotInfo) => {
  restoreSourceInitialType.value = 'snapshot'
  restoreSourceInitialSnapshotId.value = snap.id
  backupHook.openRestoreSource(selectedAccountId.value)
}
/** 删除某个快照。 */
const handleDeleteSnapshot = (snap: SnapshotInfo) => snaps.remove(selectedAccountId.value, snap)
/** 比对快照与本地实时配置。 */
const handleOpenDiff = (snap: SnapshotInfo) => snaps.openDiff(selectedAccountId.value, snap)
/** 切换快照置顶状态（置顶快照豁免自动清理）。 */
const handleToggleSnapshotPin = (snap: SnapshotInfo) => snaps.togglePin(selectedAccountId.value, snap)
/** 保存行内编辑的快照备注。 */
const handleSaveSnapshotNote = (snap: SnapshotInfo, note: string) =>
  snaps.updateNote(selectedAccountId.value, snap.id, note)
/** 选择对比基准或与基准对比另一份快照。 */
const handleSnapshotPairAction = (snap: SnapshotInfo) => {
  if (!compareBaseId.value) {
    compareBaseId.value = snap.id
    return
  }
  if (compareBaseId.value === snap.id) {
    compareBaseId.value = ''
    return
  }
  void snaps.comparePair(selectedAccountId.value, compareBaseId.value, snap.id)
}

// Steam 账号列表：加载、选中、筛选、搜索、备注、复制标识符。这是工作台的中心块。
const accounts = useAccounts({
  showMessage,
  logAction: (msg) => emit('log-action', msg),
  setError: (msg) => {
    errorMsg.value = msg
  },
  copy: (text, onSuccess) => {
    void copyToClipboard(text, onSuccess)
  },
  backedUpAccounts,
  afterUsersLoaded: async (aid) => {
    await loadBackedUpAccounts()
    await loadCS2CFGPath()
    if (aid && aid !== 'game_cfg') {
      await loadSnapshots(aid)
      await loadLaunchOptions(aid)
      await loadAccountVideoSummary(aid)
      await loadCrosshairSummary(aid)
      await loadViewmodelSummary(aid)
      await loadConfigOverview(aid)
    } else {
      await loadCrosshairSummary('')
    }
  },
})

const {
  users,
  loading,
  selectedAccountId,
  searchQuery,
  filterMode: accountFilterMode,
  editingAccountId,
  editingNoteText,
  copySuccessId,
  copySuccessSteam64,
  selectedUser,
  isSelectedUserBackedUp,
  backedUpCount,
  rememberedCount,
  filteredUsers,
  load: loadUsers,
  refreshIdentities: refreshUserIdentities,
  setFilter: setAccountFilter,
  startEditNote,
  saveNote,
  cancelEditNote,
  copyAccountId: handleCopyAccountId,
  copySteam64: handleCopySteam64,
} = accounts

/**
 * 账号卡片要的两条摘要。拼字符串的活在这里做完，卡片只负责显示。
 * 原来这九个值各走一个 prop，父视图因此成了画质/准星显示细节的知情者。
 */
const accountSummary = computed<AccountSummary>(() => {
  const toggle = describeCrosshairToggle(crosshairToggle.value)
  return {
    video: {
      resolutionText: videoResolutionText.value,
      refreshRateText: videoRefreshRateText.value,
      readOnly: isVideoReadOnly.value,
      defaultPresetName: videoDefaultPreset.value?.name ?? null,
      defaultPresetApplied: isDefaultPresetApplied.value,
      loading: videoSettingsLoading.value,
    },
    crosshair: {
      text: crosshairSummary.value,
      shareCode: crosshairShareCode.value,
      toggleLabel: toggle.label,
      toggleOff: toggle.off,
    },
    viewmodel: {
      text: viewmodelSummaryText.value,
      sourceLabel: viewmodelSourceLabel.value,
      fromAutoexec: viewmodelFromAutoexec.value,
      loading: viewmodelLoading.value,
    },
    overview: configOverviewSummary.value,
  }
})

// Account Filter & Quick Game CFG Presets
const resetFilters = () => {
  setAccountFilter('all')
  searchQuery.value = ''
}

// Snapshots and Config Editor modals state (WinUI 3 CommandBar hooks)
const openLaunchOptionsModal = () => {
  if (!selectedUser.value) {
    showMessage('请先选择一个 Steam 账号', true)
    return
  }
  openEditLaunchOptions()
}

// User Actions
const selectUser = async (u: UserCardInfo) => {
  selectedAccountId.value = u.account_id
  emit('log-action', `选中账号: ${u.username || u.account_id} [ID: ${u.account_id}]`)
  await loadSnapshots(u.account_id)
  await loadLaunchOptions(u.account_id)
  await loadAccountVideoSummary(u.account_id)
  await loadCrosshairSummary(u.account_id)
  await loadViewmodelSummary(u.account_id)
  await loadConfigOverview(u.account_id)
  await checkRollbackStatus()
}

const copyToClipboard = async (text: string, onSuccess?: () => void) => {
  try {
    await navigator.clipboard.writeText(text)
    if (onSuccess) onSuccess()
  } catch {
    showConfirm({
      title: '复制内容',
      message: '剪贴板权限受限，请手动复制以下内容：',
      prompt: true,
      promptDefault: text,
      showCancel: false,
      confirmText: '完成',
    })
  }
}

// 后台补到昵称 / 头像后只刷新卡片上的身份信息：
// 不动选中态、不重载快照与画质摘要，避免界面整体抖一下。
let identityTimer: number | undefined
let unsubscribeUserUpdates: (() => void) | null = null
let unsubscribeBackupCompleted: (() => void) | null = null
let unsubscribeBackupUpdated: (() => void) | null = null

const syncExternalBackupChange = async (accountID?: string) => {
  await loadBackedUpAccounts()
  await loadGameCFGVersions()
  const activeId = selectedAccountId.value
  if (activeId && activeId !== 'game_cfg' && (!accountID || accountID === activeId)) {
    await loadSnapshots(activeId)
    await checkRollbackStatus()
  }
}

watch(
  () => props.backupSyncSeq,
  (seq) => {
    if (seq && seq > 0) {
      void syncExternalBackupChange()
    }
  }
)

// 防止存在未关闭的配置编辑/还原弹窗时被托盘 3 秒低内存休眠强行卸载导致草稿丢失
useHibernationGuard(
  computed(
    () =>
      videoModalVisible.value ||
      viewmodelModalVisible.value ||
      crosshairModalVisible.value ||
      configOverviewVisible.value ||
      isTextEditorOpen.value ||
      editLaunchOptionsVisible.value ||
      restoreSourceModalVisible.value ||
      diffModalVisible.value ||
      snapshotsModalVisible.value
  )
)

// 同步当前选中账号给 App 根组件，确保托盘休眠唤醒后保留原先选中的账号
watch(
  selectedAccountId,
  (id) => {
    if (id) {
      emit('select-account', id)
    }
  },
  { immediate: true }
)

onMounted(async () => {
  if (props.rememberedAccountId && !selectedAccountId.value) {
    selectedAccountId.value = props.rememberedAccountId
  }
  unsubscribeUserUpdates = subscribeToUserUpdates(() => {
    if (identityTimer) window.clearTimeout(identityTimer)
    identityTimer = window.setTimeout(refreshUserIdentities, 600)
  })
  unsubscribeBackupCompleted = onWailsEvent('app:backup-completed', (accountID?: string) => {
    void syncExternalBackupChange(typeof accountID === 'string' ? accountID : undefined)
  })
  unsubscribeBackupUpdated = onWailsEvent('backup:updated', (accountID?: string) => {
    void syncExternalBackupChange(typeof accountID === 'string' ? accountID : undefined)
  })
  await loadSteamPath()
  await loadBackupPath()
  await loadBackedUpAccounts()
  await loadUsers()
  await loadGameCFGVersions()
  await checkRollbackStatus()
  // 上限是这一版才加的：存量可能远超，先问一次再收敛。
  try {
    await offerPrune(selectedAccountId.value, await getBackupRetention())
  } catch {
    // 收敛是锦上添花，失败不该影响首屏
  }
  await checkSteamStatus()
  await loadCfgFiles()
  await loadCrosshairSummary(selectedAccountId.value)
  await loadCS2PathOverride()
})

onUnmounted(() => {
  unsubscribeUserUpdates?.()
  unsubscribeBackupCompleted?.()
  unsubscribeBackupUpdated?.()
  if (identityTimer) window.clearTimeout(identityTimer)
})
</script>

<template>
  <div class="local-backup-view">
    <LocalToastStack
      :success-msg="successMsg"
      :info-title="infoTitle"
      :info-msg="infoMsg"
      :error-msg="errorMsg"
      @dismiss-success="successMsg = ''"
      @dismiss-info="clearNotice"
      @dismiss-error="errorMsg = ''"
    />

    <!-- Master-Detail Split Workbench Layout -->
    <div class="workbench-layout">
      <AccountMasterPanel
        :is-steam-active="isSteamActive"
        :steam-check-loading="steamCheckLoading"
        :steam-action-loading="steamActionLoading"
        :steam-path="steamPathInput"
        :backup-path="backupPathInput"
        :users="users"
        :filtered-users="filteredUsers"
        :loading="loading"
        :selected-account-id="selectedAccountId"
        :backed-up-accounts="backedUpAccounts"
        :search-query="searchQuery"
        :filter-mode="accountFilterMode"
        :remembered-count="rememberedCount"
        :backed-up-count="backedUpCount"
        :editing-account-id="editingAccountId"
        :editing-note-text="editingNoteText"
        :copy-success-id="copySuccessId"
        @shutdown-steam="handleManualShutdownSteam"
        @start-steam="() => handleStartSteam(false)"
        @check-steam-status="checkSteamStatus"
        @open-steam-explorer="handleOpenSteamInExplorer"
        @open-backup-explorer="handleOpenBackupInExplorer"
        @update:search-query="(val: string) => (searchQuery = val)"
        @set-filter="setAccountFilter"
        @reload-users="loadUsers"
        @auto-detect="handleAutoDetect"
        @reset-filters="resetFilters"
        @select-user="selectUser"
        @switch-account="handleSwitchAccount"
        @copy-account-id="(id: string, e: Event) => handleCopyAccountId(id, id, e)"
        @update:editing-note-text="(val: string) => (editingNoteText = val)"
        @start-edit-note="startEditNote"
        @save-note="saveNote"
        @cancel-edit-note="cancelEditNote"
      />

      <!-- Detail Panel (Right, flex: 1) -->
      <section class="workbench-detail">
        <LocalCommandBar
          :has-selected-user="Boolean(selectedUser)"
          :snapshot-count="snapshots.length"
          :portable-busy="portableBusy"
          @open-text-editor="() => openTextEditor(undefined, 'user')"
          @open-snapshots="openSnapshotsModal"
          @export-portable="openPortableExportModal"
          @import-portable="handleImportPortable"
        />

        <!-- 3 Clean Section Cards Stack -->
        <div class="workbench-cards-stack">
          <!-- Card 1: 当前账号配置 -->
          <AccountConfigCard
            v-if="selectedUser"
            :user="selectedUser"
            :is-backed-up="isSelectedUserBackedUp"
            :launch-options="currentLaunchOptions"
            :copy-success-id="copySuccessId"
            :copy-success-steam64="copySuccessSteam64"
            :copy-options-success="copyOptionsSuccess"
            :action-loading="actionLoading"
            :can-rollback="canRollbackUser"
            :summary="accountSummary"
            @switch-account="handleSwitchAccount(selectedUser)"
            @copy-account-id="(id: string) => handleCopyAccountId(id, id)"
            @copy-steam64="(id: string) => handleCopySteam64(id)"
            @copy-launch-options="handleCopyLaunchOptions"
            @open-launch-options="openLaunchOptionsModal"
            @toggle-readonly="handleToggleReadOnlyLock"
            @apply-default-preset="handleApplyDefaultVideoPresetQuick()"
            @open-video="openVideoModal"
            @backup="handleBackupSelectedUser"
            @restore="openRestoreSourceModal"
            @rollback="handleRollbackUser"
            @open-crosshair="openCrosshairModal"
            @open-viewmodel="openViewmodelModal"
            @open-overview="openConfigOverview('overview')"
            @open-keybinds="openConfigOverview('keybinds')"
            @open-doctor="openConfigOverview('doctor')"
          />

          <!-- Empty account placeholder if no user is selected -->
          <div v-else class="winui-card detail-empty-placeholder">
            <div class="placeholder-icon-wrap">
              <SvgIcon name="user" size="32" />
            </div>
            <h4 class="placeholder-title">未选中 Steam 账号</h4>
            <p class="placeholder-desc">请在左侧选一个 Steam 账号，或点顶部「设置」自动查找 Steam 目录。</p>
          </div>

          <!-- Card 2: 游戏通用 CFG -->
          <GameCfgCard
            :cs2-cfg-path="cs2CfgPath"
            :files="cfgFiles"
            :selected="cfgSelected"
            :quick-files="quickCfgFiles"
            :action-loading="actionLoading"
            :scanning="cfgScanning"
            :can-rollback="canRollbackGameCFG"
            @backup-all="handleBackupAllCFG"
            @backup-custom="handleBackupCustomCFG"
            @restore="handleRestoreCFG"
            @rollback="handleRollbackCFG"
            @open-dir="openPathInExplorer(cs2CfgPath)"
            @open-path-settings="openUnifiedSettings"
            @edit-file="(n: string) => openTextEditor(n, 'game')"
            @toggle-file="toggleCfgFile"
            @select-all="selectAllCfgFiles(true)"
            @select-none="selectAllCfgFiles(false)"
            @select-player="selectOnlyCustomCfg"
            @refresh="loadCfgFiles"
            @backup-checked="handleBackupCheckedCFG"
          />
        </div>
      </section>
    </div>

    <!-- Diff Comparison Modal -->
    <DiffModal
      :visible="diffModalVisible"
      :account-id="selectedAccountId"
      :snapshot-id="diffModalSnapshotId"
      :target-snapshot-id="diffModalTargetSnapshotId"
      :diff-items="diffItems"
      @close="diffModalVisible = false"
      @open-editor="handleOpenEditorFromDiff"
    />

    <!-- Video Settings Modal (Mounted for Ticket 03/05 integration) -->
    <VideoSettingsModal
      :visible="videoModalVisible"
      :account-id="videoTargetAccountId"
      :username="videoTargetUsername"
      @close="closeVideoModal"
      @saved="handleVideoSettingsSaved"
    />

    <!-- 通用 CFG 还原：版本选择 -->
    <CfgVersionPickerModal
      :visible="cfgVersionPickerVisible"
      :versions="cfgVersions"
      :remote-backups="remoteBackups"
      @close="cfgVersionPickerVisible = false"
      @confirm="confirmRestoreCFG"
    />

    <!-- Crosshair Settings Modal -->
    <CrosshairModal
      :visible="crosshairModalVisible"
      :account-id="selectedAccountId"
      :username="selectedUser?.username || ''"
      @close="closeCrosshairModal"
      @saved="handleCrosshairSaved"
    />

    <!-- Viewmodel Workshop Modal (Async lazy chunk for Three.js) -->
    <ViewmodelModal
      v-if="viewmodelModalVisible"
      :visible="viewmodelModalVisible"
      :account-id="selectedAccountId"
      :username="selectedUser?.username || ''"
      :video-settings="currentRawVideoSettings"
      :crosshair="currentCrosshair"
      @close="closeViewmodelModal"
      @saved="handleViewmodelSaved"
    />

    <!-- Account Config Profile Overview Modal (Read-only) -->
    <ConfigOverviewModal
      :visible="configOverviewVisible"
      :account-id="selectedAccountId"
      :username="selectedUser?.username || ''"
      :accounts="users"
      :initial-profile="configOverviewProfile"
      :initial-doctor-report="configOverviewDoctorReport"
      :initial-tab="configOverviewInitialTab"
      :crosshair-summary-text="crosshairSummary"
      :crosshair-share-code="crosshairShareCode"
      :video-resolution-text="videoResolutionText"
      :video-refresh-rate-text="videoRefreshRateText"
      @close="closeConfigOverview"
      @open-viewmodel="openViewmodelModal"
      @open-crosshair="openCrosshairModal"
      @open-cfg-file="handleOpenCfgFromDoctor"
      @focus-launch-options="handleFocusLaunchOptionsFromDoctor"
      @keybinds-changed="handleKeybindsChanged"
    />

    <!-- Snapshots & Diff Modal Dialog -->
    <SnapshotsModal
      :visible="snapshotsModalVisible"
      :selected-user="selectedUser"
      :selected-account-id="selectedAccountId"
      :snapshots="snapshots"
      :snapshots-loading="snapshotsLoading"
      :action-loading="actionLoading"
      :diff-loading="diffLoading"
      :new-snapshot-note="newSnapshotNote"
      :compare-base-id="compareBaseId"
      :save-note="handleSaveSnapshotNote"
      @close="closeSnapshotsModal"
      @update:new-snapshot-note="(val: string) => (newSnapshotNote = val)"
      @update:compare-base-id="(val: string) => (compareBaseId = val)"
      @create-snapshot="handleCreateSnapshot"
      @toggle-pin="handleToggleSnapshotPin"
      @pair-action="handleSnapshotPairAction"
      @open-diff="handleOpenDiff"
      @restore-snapshot="handleRestoreSnapshot"
      @selective-restore-snapshot="handleSelectiveRestoreSnapshot"
      @delete-snapshot="handleDeleteSnapshot"
    />

    <!-- In-App Config Text Editor Modal (Ticket 05) -->
    <TextEditorModal
      :visible="isTextEditorOpen"
      :account-id="selectedAccountId"
      :initial-file="textEditorInitialFile"
      :initial-scope="textEditorInitialScope"
      @close="closeTextEditorModal"
      @saved="handleTextEditorSaved"
    />

    <!-- Edit Launch Options & Steam Exit Confirmation Modal -->
    <LaunchOptionsModal
      :visible="editLaunchOptionsVisible"
      :steam-prompt-visible="launchOptionsSteamPromptVisible"
      :model-value="editLaunchOptionsInput"
      :selected-user="selectedUser"
      :selected-account-id="selectedAccountId"
      :action-loading="actionLoading"
      :users="users"
      :account-launch-options="accountLaunchOptionsMap"
      :sync-options-loading="syncLaunchOptionsLoading"
      @update:model-value="(val: string) => (editLaunchOptionsInput = val)"
      @toggle-preset="togglePresetInModal"
      @load-sync-options="loadOtherAccountLaunchOptions"
      @save="handleSaveLaunchOptions"
      @close="editLaunchOptionsVisible = false"
      @confirm-steam-exit="confirmSaveLaunchOptions"
    />

    <!-- Switch Account WinUI 3 Confirmation Modal -->
    <SwitchAccountModal
      :visible="switchModalVisible"
      :target-user="switchTargetUser"
      :loading="switchActionLoading"
      :default-launch-cs2="Boolean(appSettings?.launch_cs2_after_switch)"
      :default-launch-server="appSettings?.cs2_launch_server || ''"
      @confirm="confirmSwitchAccount"
      @close="closeSwitchModal"
    />

    <!-- Portable ZIP Export Modal -->
    <PortableExportModal
      :visible="portableExportVisible"
      :selected-user="selectedUser"
      :exporting="portableBusy"
      @submit="handleSubmitPortableExport"
      @close="portableExportVisible = false"
    />

    <!-- Restore Source Modal -->
    <RestoreSourceModal
      :visible="restoreSourceModalVisible"
      :target-account-id="selectedAccountId"
      :target-username="selectedUser?.username"
      :backed-up-accounts="backedUpAccounts"
      :snapshots="snapshots"
      :users="users"
      :remote-backups="remoteBackups"
      :backup-launch-options="backupLaunchOptions"
      :initial-type="restoreSourceInitialType"
      :initial-snapshot-id="restoreSourceInitialSnapshotId"
      @confirm="handleConfirmRestoreSource"
      @close="handleCloseRestoreSourceModal"
    />

    <!-- Global WinUI 3 Confirm Modal -->
    <ConfirmModal
      :visible="confirmState.visible"
      :title="confirmState.title"
      :message="confirmState.message"
      :detail="confirmState.detail"
      :icon="confirmState.icon"
      :confirm-text="confirmState.confirmText"
      :secondary-text="confirmState.secondaryText"
      :cancel-text="confirmState.cancelText"
      :is-danger="confirmState.isDanger"
      :show-cancel="confirmState.showCancel"
      :prompt="confirmState.prompt"
      :prompt-placeholder="confirmState.promptPlaceholder"
      :prompt-default="confirmState.promptDefault"
      @confirm="onConfirmModalConfirm"
      @secondary="onConfirmModalSecondary"
      @cancel="onConfirmModalCancel"
    />
  </div>
</template>

<style scoped>
.local-backup-view {
  display: flex;
  flex-direction: column;
  gap: 12px;
  height: 100%;
  width: 100%;
}

/* Master-Detail Split Workbench Layout */
.workbench-layout {
  display: flex;
  gap: 18px;
  flex: 1;
  min-height: 0;
  height: 100%;
  width: 100%;
  overflow: hidden;
}

/* 矮窗口（如 1080x680 最小尺寸）：压缩留白，保证卡片首屏完整 */
@media (max-height: 760px) {
  .winui-card {
    padding: 12px 14px;
    gap: 10px;
  }

  /* 通用配置卡片带了更高特异性的内边距，矮窗口下需要同步压缩 */
  .winui-card.card-game-cfg {
    padding: 12px 14px;
    gap: 10px;
  }

  .workbench-cards-stack {
    gap: 10px;
    padding-bottom: 0;
  }

  .workbench-detail {
    gap: 10px;
  }
}

/* ============================================================
   Detail Panel (Right, flex: 1)
   ============================================================ */
.workbench-detail {
  flex: 1;
  min-width: 0;
  height: 100%;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding-right: 4px;
}

.workbench-detail::-webkit-scrollbar {
  width: 5px;
}

.workbench-detail::-webkit-scrollbar-track {
  background: transparent;
}

.workbench-detail::-webkit-scrollbar-thumb {
  background: var(--stroke-3);
  border-radius: 4px;
}

.workbench-detail::-webkit-scrollbar-thumb:hover {
  background: rgba(255, 255, 255, 0.3);
}

/* Detail Placeholder */
.detail-empty-placeholder {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  height: 100%;
  min-height: 360px;
  background-color: #12141a;
  border: 1px dashed var(--stroke-2);
  border-radius: 10px;
  text-align: center;
  padding: 40px 20px;
  gap: 12px;
}

.placeholder-icon-wrap {
  width: 64px;
  height: 64px;
  border-radius: 50%;
  background-color: rgba(255, 255, 255, 0.05);
  display: flex;
  align-items: center;
  justify-content: center;
  color: #64748b;
}

.placeholder-title {
  font-size: 16px;
  font-weight: 600;
  color: #ffffff;
  margin: 0;
}

.placeholder-desc {
  font-size: 13px;
  color: var(--color-text-secondary);
  max-width: 420px;
  line-height: 1.5;
  margin: 0;
}

/* 3 Section Cards Stack */
.workbench-cards-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding-bottom: 20px;
}

.winui-card {
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  border-radius: 8px;
  padding: 16px 18px;
  display: flex;
  flex-direction: column;
  gap: 14px;
  box-sizing: border-box;
  transition: border-color 0.15s ease;
}

.winui-card.card-highlighted {
  border-color: rgba(0, 103, 192, 0.5);
  box-shadow: 0 0 0 1px rgba(0, 103, 192, 0.3);
}

/* 卡片主次：账号卡片（主）压住通用配置卡片（次） */
.winui-card.card-account-config {
  background: rgba(255, 255, 255, 0.066);
  border-color: rgba(255, 255, 255, 0.105);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.22);
}

.winui-card.card-game-cfg {
  background: rgba(255, 255, 255, 0.018);
  border-color: rgba(255, 255, 255, 0.045);
  padding: 14px 16px;
  gap: 12px;
}

@media (max-width: 980px) {
  .workbench-layout {
    flex-direction: column;
    height: auto;
    overflow: visible;
  }

  .workbench-detail {
    height: auto;
    overflow-y: visible;
  }
}
</style>
