import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import type {
  UserCardInfo,
  SnapshotInfo,
  CrosshairSaveResult,
  ViewmodelWriteReport,
} from '../../types'
import {
  getUsers,
  subscribeToUserUpdates,
  onWailsEvent,
  openPathInExplorer,
  getBackupRetention,
  listGameCFGVersions,
} from '../../utils/wails'
import { shouldMirrorBackendLog } from '../../utils/logMirror'
import { describeCrosshairToggle, type AccountSummary } from '../../utils/accountSummary'
import { useToast } from '../../composables/useToast'
import { useConfirm } from '../../composables/useConfirm'
import { useCrosshair } from '../../composables/useCrosshair'
import { useViewmodel } from '../../composables/useViewmodel'
import { useConfigOverview } from '../../composables/useConfigOverview'
import { usePaths } from '../../composables/usePaths'
import { useSteamProcess } from '../../composables/useSteamProcess'
import { useVideoSummary } from '../../composables/useVideoSummary'
import { useGameCfg } from '../../composables/useGameCfg'
import { useLaunchOptions } from '../../composables/useLaunchOptions'
import { useBackup, type RestoreSourcePayload } from '../../composables/useBackup'
import { useSnapshots } from '../../composables/useSnapshots'
import { useAccounts } from '../../composables/useAccounts'
import { useModals } from '../../composables/useModals'
import { useSceneProfiles } from '../../composables/useSceneProfiles'
import { useHibernationGuard } from '../../utils/hibernation'
import { useLocalBackupPortable } from './useLocalBackupPortable'

export interface LocalBackupWorkbenchProps {
  rememberedAccountId?: string
  backupSyncSeq?: number
  savedPaths?: {
    seq: number
    steamPath: string
    backupPath: string
    cs2Path: string
  } | null
}

export interface UseLocalBackupWorkbenchOptions {
  props: LocalBackupWorkbenchProps
  logAction: (message: string) => void
  openSettings: () => void
  selectAccount: (accountId: string) => void
}

/**
 * LocalBackupView 工作台总控 composable：
 * 串联账号、路径、Steam 进程、画质/准星/持枪视角/总览、通用 CFG、启动项、
 * 备份还原、快照比对与便携 ZIP 等全部状态、监听与生命周期钩子。
 */
export function useLocalBackupWorkbench(opts: UseLocalBackupWorkbenchOptions) {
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
    logAction: opts.logAction,
  })

  const handleCrosshairSaved = async (result: CrosshairSaveResult) => {
    await handleCrosshairSavedRaw(result, selectedAccountId.value)
    if (selectedAccountId.value && selectedAccountId.value !== 'game_cfg') {
      await loadConfigOverview(selectedAccountId.value)
    }
  }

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
    logAction: opts.logAction,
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
    logAction: opts.logAction,
    reloadAfterPathChange: async () => {
      await loadUsers()
      await loadCS2CFGPath()
      await loadBackedUpAccounts()
      await loadCfgFiles()
      await loadCrosshairSummary(selectedAccountId.value)
      await loadNetcafeStatus()
      if (selectedAccountId.value && selectedAccountId.value !== 'game_cfg') {
        await loadViewmodelSummary(selectedAccountId.value)
        await loadConfigOverview(selectedAccountId.value)
      }
    },
  })

  const openUnifiedSettings = () => {
    opts.openSettings()
  }

  const openCfgDir = () => {
    void openPathInExplorer(cs2CfgPath.value)
  }

  watch(
    () => opts.props.savedPaths?.seq,
    (seq) => {
      if (!seq || !opts.props.savedPaths) return
      void handlePathSaved({
        steamPath: opts.props.savedPaths.steamPath,
        backupPath: opts.props.savedPaths.backupPath,
        cs2Path: opts.props.savedPaths.cs2Path,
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
    logAction: opts.logAction,
    reloadUsers: () => loadUsers(),
  })

  // 账号卡片上的画质摘要与右侧两个快捷动作。纯计算在 utils/videoSummary.ts。
  const video = useVideoSummary({
    showMessage,
    logAction: opts.logAction,
    setBusy: (busy) => {
      actionLoading.value = busy
    },
    confirm: (optsConfirm) => showConfirm(optsConfirm),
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
    logAction: opts.logAction,
    setBusy: (busy) => {
      actionLoading.value = busy
    },
    confirm: (optsConfirm) => showConfirm(optsConfirm),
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
    logAction: opts.logAction,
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
    logAction: opts.logAction,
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
    logAction: opts.logAction,
    setBusy: (busy) => {
      actionLoading.value = busy
    },
    confirm: (optsConfirm) => showConfirm(optsConfirm),
    reloadSnapshots: (aid) => loadSnapshots(aid),
    getSnapshots: () => snapshots.value,
    reloadAccountDetail: async (aid) => {
      await loadAccountVideoSummary(aid)
      await loadLaunchOptions(aid)
      await loadCrosshairSummary(aid)
      await loadViewmodelSummary(aid)
      await loadConfigOverview(aid)
    },
    reloadUsers: () => refreshUsersSilent(),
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
  const {
    portableExportVisible,
    portableBusy,
    openPortableExportModal,
    closePortableExportModal,
    handleSubmitPortableExport,
    handleImportPortable,
  } = useLocalBackupPortable({
    showMessage,
    logAction: opts.logAction,
    reloadBackedUpAccounts: async () => {
      await loadBackedUpAccounts()
      await refreshUsersSilent()
    },
  })

  // Wave 2 Track B2: 多场景方案 / 一键克隆到小号 / 网吧无痕临时模式
  const {
    sceneModalVisible,
    scenePresets,
    sceneProfiles,
    scenesLoading,
    profilesBusy,
    sceneError,
    sceneSaveSeq,
    lastApplyResult: sceneLastApplyResult,
    loadSceneProfiles,
    openSceneModal,
    closeSceneModal,
    clearSceneResult,
    saveScene: handleSaveSceneProfile,
    applyScene: handleApplySceneProfile,
    deleteScene: handleDeleteSceneProfile,
    smurfModalVisible,
    smurfBusy,
    smurfError,
    lastCloneResult: smurfLastCloneResult,
    openSmurfModal,
    closeSmurfModal,
    resetCloneResult: handleResetSmurfResult,
    executeSmurfClone: handleExecuteSmurfClone,
    netcafeModalVisible,
    netcafeStatus,
    netcafeBusy,
    netcafeError,
    lastExitResult: netcafeLastExitResult,
    loadNetcafeStatus,
    openNetcafeModal,
    closeNetcafeModal,
    dismissExitSummary: handleDismissNetcafeSummary,
    pickPortableZip: handlePickNetcafeZip,
    enterNetcafe: handleEnterNetcafe,
    requestExitNetcafe: handleRequestExitNetcafe,
  } = useSceneProfiles({
    showMessage,
    logAction: opts.logAction,
    confirm: (optsConfirm) => showConfirm(optsConfirm),
    selectedAccountId: () => selectedAccountId.value,
    reloadAfterMutation: async () => {
      await loadBackedUpAccounts()
      await refreshUsersSilent()
      await loadGameCFGVersions()
      await loadCfgFiles()
      const aid = selectedAccountId.value
      if (aid && aid !== 'game_cfg') {
        await loadSnapshots(aid)
        await checkRollbackStatus()
        await loadAccountVideoSummary(aid)
        await loadLaunchOptions(aid)
        await loadCrosshairSummary(aid)
        await loadViewmodelSummary(aid)
        await loadConfigOverview(aid)
      }
    },
  })

  // 配置快照：列表、新建、还原、删除、差异比对。
  const snaps = useSnapshots({
    showMessage,
    showNotice,
    logAction: opts.logAction,
    setBusy: (busy) => {
      actionLoading.value = busy
    },
    confirm: (optsConfirm) => showConfirm(optsConfirm),
    reloadBackedUpAccounts: () => loadBackedUpAccounts(),
    reloadAccountDetail: async (aid) => {
      await checkRollbackStatus()
      await loadAccountVideoSummary(aid)
      await loadLaunchOptions(aid)
      await loadCrosshairSummary(aid)
      await loadViewmodelSummary(aid)
      await loadConfigOverview(aid)
    },
    reloadUsers: () => refreshUsersSilent(),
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
    logAction: opts.logAction,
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
    opts.logAction(`选中账号: ${u.username || u.account_id} [ID: ${u.account_id}]`)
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
  let userRefreshSeq = 0
  let unsubscribeUserUpdates: (() => void) | null = null
  let unsubscribeBackupCompleted: (() => void) | null = null
  let unsubscribeBackupUpdated: (() => void) | null = null
  let unsubscribeProfilesUpdated: (() => void) | null = null
  let unsubscribeNetcafeUpdated: (() => void) | null = null

  /**
   * 静默刷新账号列表的备份元数据（last_backup_at / snapshot_count 等）：
   * 不切换 loading 状态、不重复重载画质/准星/配置总览，也不改动当前选中账号。
   */
  const refreshUsersSilent = async () => {
    const seq = ++userRefreshSeq
    try {
      const fresh = await getUsers()
      if (seq !== userRefreshSeq || !Array.isArray(fresh)) return
      if (users.value.length === 0) {
        users.value = fresh
        return
      }
      const byId = new Map(fresh.map((u) => [u.account_id, u]))
      const existingIds = new Set(users.value.map((u) => u.account_id))
      const merged = users.value.map((u) => {
        const f = byId.get(u.account_id)
        return f
          ? {
              ...u,
              last_backup_at: f.last_backup_at ?? '',
              snapshot_count: f.snapshot_count ?? 0,
              username: f.username || u.username,
              avatar_url: f.avatar_url || u.avatar_url,
            }
          : u
      })
      for (const f of fresh) {
        if (!existingIds.has(f.account_id)) {
          merged.push(f)
        }
      }
      users.value = merged
    } catch {
      // 静默刷新失败时保持现有账号列表，不打断主流程
    }
  }

  /** 以不可变方式同步更新账号标签，避免子组件直接变更 props。 */
  const handleTagsSaved = (accountId: string, tags: string[]) => {
    const normalized = Array.isArray(tags) ? [...tags] : []
    users.value = users.value.map((u) =>
      u.account_id === accountId ? { ...u, tags: normalized } : u
    )
    if (shouldMirrorBackendLog()) {
      opts.logAction(
        `已更新账号 ${accountId} 标签为: ${normalized.length > 0 ? normalized.join(', ') : '(空)'}`
      )
    }
  }

  const syncExternalBackupChange = async (accountID?: string) => {
    await loadBackedUpAccounts()
    await refreshUsersSilent()
    await loadGameCFGVersions()
    const activeId = selectedAccountId.value
    if (activeId && activeId !== 'game_cfg' && (!accountID || accountID === activeId)) {
      await loadSnapshots(activeId)
      await checkRollbackStatus()
    }
  }

  watch(
    () => opts.props.backupSyncSeq,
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
        opts.selectAccount(id)
      }
    },
    { immediate: true }
  )

  onMounted(async () => {
    if (opts.props.rememberedAccountId && !selectedAccountId.value) {
      selectedAccountId.value = opts.props.rememberedAccountId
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
    unsubscribeProfilesUpdated = onWailsEvent('profiles:updated', () => {
      void loadSceneProfiles()
    })
    unsubscribeNetcafeUpdated = onWailsEvent('netcafe:updated', () => {
      void loadNetcafeStatus()
    })
    await loadSteamPath()
    await loadBackupPath()
    await loadBackedUpAccounts()
    await loadUsers()
    await loadGameCFGVersions()
    await checkRollbackStatus()
    await loadNetcafeStatus()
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
    unsubscribeProfilesUpdated?.()
    unsubscribeNetcafeUpdated?.()
    if (identityTimer) window.clearTimeout(identityTimer)
  })

  return {
    actionLoading,
    // Toast
    errorMsg,
    successMsg,
    infoTitle,
    infoMsg,
    clearNotice,
    // Confirm
    confirmState,
    onConfirmModalConfirm,
    onConfirmModalSecondary,
    onConfirmModalCancel,
    // Crosshair
    crosshairModalVisible,
    crosshairSummary,
    crosshairShareCode,
    currentCrosshair,
    openCrosshairModal,
    closeCrosshairModal,
    handleCrosshairSaved,
    // Viewmodel
    viewmodelModalVisible,
    openViewmodelModal,
    closeViewmodelModal,
    handleViewmodelSaved,
    // Config overview
    configOverviewVisible,
    configOverviewInitialTab,
    configOverviewProfile,
    configOverviewDoctorReport,
    openConfigOverview,
    closeConfigOverview,
    handleOpenCfgFromDoctor,
    handleFocusLaunchOptionsFromDoctor,
    handleKeybindsChanged,
    // Paths
    steamPathInput,
    backupPathInput,
    cs2CfgPath,
    handleAutoDetect,
    handleOpenSteamInExplorer,
    handleOpenBackupInExplorer,
    openUnifiedSettings,
    openCfgDir,
    // Steam
    isSteamActive,
    steamCheckLoading,
    steamActionLoading,
    switchModalVisible,
    switchTargetUser,
    switchActionLoading,
    checkSteamStatus,
    handleManualShutdownSteam,
    handleStartSteam,
    handleSwitchAccount,
    confirmSwitchAccount,
    closeSwitchModal,
    // Video
    videoResolutionText,
    videoRefreshRateText,
    currentRawVideoSettings,
    handleToggleReadOnlyLock,
    handleApplyDefaultVideoPresetQuick,
    // Game CFG
    cfgFiles,
    cfgSelected,
    cfgScanning,
    quickCfgFiles,
    loadCfgFiles,
    selectAllCfgFiles,
    selectOnlyCustomCfg,
    toggleCfgFile,
    handleBackupAllCFG,
    handleBackupCustomCFG,
    handleBackupCheckedCFG,
    handleRollbackCFG,
    cfgVersions,
    cfgVersionPickerVisible,
    handleRestoreCFG,
    confirmRestoreCFG,
    // Modals
    videoModalVisible,
    videoTargetAccountId,
    videoTargetUsername,
    isTextEditorOpen,
    textEditorInitialFile,
    textEditorInitialScope,
    openVideoModal,
    closeVideoModal,
    handleVideoSettingsSaved,
    openTextEditor,
    handleOpenEditorFromDiff,
    closeTextEditorModal,
    handleTextEditorSaved,
    // Launch options
    currentLaunchOptions,
    editLaunchOptionsVisible,
    editLaunchOptionsInput,
    launchOptionsSteamPromptVisible,
    copyOptionsSuccess,
    accountLaunchOptionsMap,
    syncLaunchOptionsLoading,
    loadOtherAccountLaunchOptions,
    handleCopyLaunchOptions,
    openLaunchOptionsModal,
    togglePresetInModal,
    handleSaveLaunchOptions,
    confirmSaveLaunchOptions,
    // Backup / Restore
    backedUpAccounts,
    backupLaunchOptions,
    remoteBackups,
    canRollbackUser,
    canRollbackGameCFG,
    restoreSourceModalVisible,
    restoreSourceInitialType,
    restoreSourceInitialSnapshotId,
    handleBackupSelectedUser,
    openRestoreSourceModal,
    handleCloseRestoreSourceModal,
    handleConfirmRestoreSource,
    handleRollbackUser,
    // Portable ZIP
    portableExportVisible,
    portableBusy,
    openPortableExportModal,
    closePortableExportModal,
    handleSubmitPortableExport,
    handleImportPortable,
    // Scene Profiles / Smurf Clone / Netcafe Temp Mode
    sceneModalVisible,
    scenePresets,
    sceneProfiles,
    scenesLoading,
    profilesBusy,
    sceneError,
    sceneSaveSeq,
    sceneLastApplyResult,
    loadSceneProfiles,
    openSceneModal,
    closeSceneModal,
    clearSceneResult,
    handleSaveSceneProfile,
    handleApplySceneProfile,
    handleDeleteSceneProfile,
    smurfModalVisible,
    smurfBusy,
    smurfError,
    smurfLastCloneResult,
    openSmurfModal,
    closeSmurfModal,
    handleResetSmurfResult,
    handleExecuteSmurfClone,
    netcafeModalVisible,
    netcafeStatus,
    netcafeBusy,
    netcafeError,
    netcafeLastExitResult,
    openNetcafeModal,
    closeNetcafeModal,
    handleDismissNetcafeSummary,
    handlePickNetcafeZip,
    handleEnterNetcafe,
    handleRequestExitNetcafe,
    // Snapshots / Diff
    snapshots,
    snapshotsLoading,
    newSnapshotNote,
    snapshotsModalVisible,
    diffModalVisible,
    diffModalSnapshotId,
    diffModalTargetSnapshotId,
    diffItems,
    diffLoading,
    compareBaseId,
    closeSnapshotsModal,
    openSnapshotsModal,
    handleCreateSnapshot,
    handleRestoreSnapshot,
    handleSelectiveRestoreSnapshot,
    handleDeleteSnapshot,
    handleOpenDiff,
    handleToggleSnapshotPin,
    handleSaveSnapshotNote,
    handleSnapshotPairAction,
    // Accounts & summaries
    users,
    loading,
    selectedAccountId,
    searchQuery,
    accountFilterMode,
    editingAccountId,
    editingNoteText,
    copySuccessId,
    copySuccessSteam64,
    selectedUser,
    isSelectedUserBackedUp,
    backedUpCount,
    rememberedCount,
    filteredUsers,
    loadUsers,
    setAccountFilter,
    startEditNote,
    saveNote,
    cancelEditNote,
    handleTagsSaved,
    handleCopyAccountId,
    handleCopySteam64,
    accountSummary,
    resetFilters,
    selectUser,
  }
}
