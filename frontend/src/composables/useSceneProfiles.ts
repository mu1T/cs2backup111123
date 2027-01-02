import { computed, ref } from 'vue'
import type {
  ApplySceneRequest,
  ApplySceneResult,
  EnterNetcafeRequest,
  ExitNetcafeRequest,
  ExitNetcafeResult,
  NetcafeSessionStatus,
  SaveSceneRequest,
  ScenePresetSuggestion,
  SceneProfile,
  SmurfCloneRequest,
  SmurfCloneResult,
} from '../types'
import {
  applySceneProfile,
  cloneAccountConfig,
  deleteSceneProfile,
  enterNetcafeSession,
  exitNetcafeSession,
  getNetcafeSessionStatus,
  getScenePresetSuggestions,
  listSceneProfiles,
  pickNetcafePortablePackage,
  saveSceneProfile,
} from '../utils/wails'
import { confirmIfCS2Running } from '../utils/cs2Guard'
import { useHibernationGuard } from '../utils/hibernation'
import type { ConfirmOptions } from './useConfirm'

export interface UseSceneProfilesOptions {
  showMessage: (msg: string, isError?: boolean) => void
  logAction: (msg: string) => void
  confirm: (opts: ConfirmOptions) => void
  selectedAccountId: () => string
  reloadAfterMutation: (accountIds?: string[]) => Promise<void>
}

export const SCENE_COMPONENT_LABELS: Record<string, string> = {
  autoexec: 'autoexec.cfg',
  video: '画质设置',
  launch_options: '启动项',
  userdata_730: '游戏内设置',
}

export function isSteamRunningProfileError(err: unknown): boolean {
  const msg = String((err as Error)?.message || err || '')
  return /steam is currently running/i.test(msg) || msg.includes('检测到 Steam 正在运行')
}

export function formatProfileError(err: unknown, context: 'scene' | 'smurf' | 'netcafe-enter' | 'netcafe-exit' = 'scene'): string {
  const raw = String((err as Error)?.message || err || '未知错误').trim()
  if (isSteamRunningProfileError(err)) {
    if (context === 'netcafe-exit') {
      return 'Steam 正在运行，无法还原原机启动项。请先关闭 Steam 后重试，或选择「跳过启动项并退出」。'
    }
    if (context === 'smurf') {
      return 'Steam 正在运行，修改小号启动项会被 Steam 覆盖。请先关闭 Steam，或取消勾选「启动项」后再试。'
    }
    if (context === 'netcafe-enter') {
      return 'Steam 正在运行，写入启动项会被 Steam 覆盖。请先关闭 Steam，或取消勾选「启动项」后再进入。'
    }
    return 'Steam 正在运行，应用启动项会被 Steam 覆盖。请先关闭 Steam，或取消勾选「同时应用启动项」后再试。'
  }
  return raw
    .replace(/^scene profile not found:\s*/i, '找不到该场景方案：')
    .replace(/^invalid scene profile id:\s*/i, '场景方案 ID 无效：')
    .replace(/^cannot clone account onto itself:\s*/i, '不能把账号克隆给自己：')
    .replace(/^netcafe session is already active:\s*/i, '当前已有进行中的网吧会话：')
    .replace(/^no active netcafe session$/i, '当前没有进行中的网吧临时会话')
}

function summarizeAppliedComponents(components: string[]): string {
  if (!components || components.length === 0) return '配置'
  return components.map((c) => SCENE_COMPONENT_LABELS[c] || c).join('、')
}

/**
 * Wave 2 Track B2 总控 composable：
 * 管理多场景方案（列表/创建/应用/删除）、一键克隆到小号、网吧无痕临时模式及会话状态。
 */
export function useSceneProfiles(opts: UseSceneProfilesOptions) {
  // ---- Scene Profiles ----
  const sceneModalVisible = ref(false)
  const scenePresets = ref<ScenePresetSuggestion[]>([])
  const sceneProfiles = ref<SceneProfile[]>([])
  const scenesLoading = ref(false)
  const profilesBusy = ref(false)
  const sceneError = ref('')
  const sceneSaveSeq = ref(0)
  const lastApplyResult = ref<ApplySceneResult | null>(null)

  // ---- Smurf Clone ----
  const smurfModalVisible = ref(false)
  const smurfBusy = ref(false)
  const smurfError = ref('')
  const lastCloneResult = ref<SmurfCloneResult | null>(null)

  // ---- Netcafe Temp Mode ----
  const netcafeModalVisible = ref(false)
  const netcafeStatus = ref<NetcafeSessionStatus | null>(null)
  const netcafeLoading = ref(false)
  const netcafeBusy = ref(false)
  const netcafeError = ref('')
  const lastExitResult = ref<ExitNetcafeResult | null>(null)

  const isNetcafeActive = computed(() => Boolean(netcafeStatus.value?.active))

  // 弹窗打开或长耗时 I/O（保存/切换/克隆/进出网吧模式）期间禁止托盘休眠卸载视图。
  useHibernationGuard(
    computed(
      () =>
        sceneModalVisible.value ||
        smurfModalVisible.value ||
        netcafeModalVisible.value ||
        profilesBusy.value ||
        smurfBusy.value ||
        netcafeBusy.value
    )
  )

  // ==================== Scene Profiles ====================

  const loadScenePresets = async () => {
    try {
      scenePresets.value = (await getScenePresetSuggestions()) || []
    } catch {
      // 预设建议读取失败不阻断列表展示
    }
  }

  const loadSceneProfiles = async () => {
    scenesLoading.value = true
    try {
      sceneProfiles.value = (await listSceneProfiles()) || []
    } catch (err) {
      sceneError.value = formatProfileError(err, 'scene')
    } finally {
      scenesLoading.value = false
    }
  }

  const openSceneModal = async () => {
    sceneError.value = ''
    lastApplyResult.value = null
    sceneModalVisible.value = true
    await Promise.all([
      scenePresets.value.length === 0 ? loadScenePresets() : Promise.resolve(),
      loadSceneProfiles(),
    ])
  }

  const closeSceneModal = () => {
    if (profilesBusy.value) return
    sceneModalVisible.value = false
  }

  const clearSceneResult = () => {
    lastApplyResult.value = null
  }

  const saveScene = async (req: SaveSceneRequest): Promise<SceneProfile | null> => {
    if (profilesBusy.value) return null
    sceneError.value = ''
    profilesBusy.value = true
    try {
      const saved = await saveSceneProfile(req)
      sceneSaveSeq.value += 1
      await loadSceneProfiles()
      opts.showMessage(`已保存场景方案「${saved.name}」`)
      opts.logAction(`保存场景方案: ${saved.name} [${saved.id}]`)
      return saved
    } catch (err) {
      const msg = formatProfileError(err, 'scene')
      sceneError.value = msg
      opts.showMessage(`保存场景方案失败：${msg}`, true)
      return null
    } finally {
      profilesBusy.value = false
    }
  }

  const applyScene = async (req: ApplySceneRequest): Promise<ApplySceneResult | null> => {
    if (profilesBusy.value) return null
    sceneError.value = ''

    const allowed = await confirmIfCS2Running({
      confirm: opts.confirm,
      actionLabel: '切换场景方案',
    })
    if (!allowed) return null

    profilesBusy.value = true
    try {
      const res = await applySceneProfile(req)
      lastApplyResult.value = res
      await opts.reloadAfterMutation(res.account_id ? [res.account_id] : undefined)
      const compText = summarizeAppliedComponents(res.applied_components)
      const snapSuffix = res.rollback_snapshot_id ? `（已留底快照 ${res.rollback_snapshot_id}）` : ''
      opts.showMessage(`已切换至「${res.profile_name}」：${compText}${snapSuffix}`)
      opts.logAction(`应用场景方案: ${res.profile_name} [${res.profile_id}] -> ${compText}`)
      return res
    } catch (err) {
      const msg = formatProfileError(err, 'scene')
      sceneError.value = msg
      opts.showMessage(`切换场景失败：${msg}`, true)
      return null
    } finally {
      profilesBusy.value = false
    }
  }

  const deleteScene = (profile: SceneProfile): Promise<boolean> => {
    if (profilesBusy.value) return Promise.resolve(false)
    return new Promise<boolean>((resolve) => {
      opts.confirm({
        title: '删除场景方案',
        message: `确定要删除场景方案「${profile.name}」吗？`,
        detail: '删除后无法恢复该方案，但不会影响你当前的实时配置和历史快照。',
        icon: 'danger',
        confirmText: '确认删除',
        cancelText: '取消',
        isDanger: true,
        onCancel: () => resolve(false),
        onConfirm: async () => {
          sceneError.value = ''
          profilesBusy.value = true
          try {
            await deleteSceneProfile(profile.id)
            if (lastApplyResult.value?.profile_id === profile.id) {
              lastApplyResult.value = null
            }
            await loadSceneProfiles()
            opts.showMessage(`已删除场景方案「${profile.name}」`)
            opts.logAction(`删除场景方案: ${profile.name} [${profile.id}]`)
            resolve(true)
          } catch (err) {
            const msg = formatProfileError(err, 'scene')
            sceneError.value = msg
            opts.showMessage(`删除场景方案失败：${msg}`, true)
            resolve(false)
          } finally {
            profilesBusy.value = false
          }
        },
      })
    })
  }

  // ==================== Smurf Clone ====================

  const openSmurfModal = () => {
    smurfError.value = ''
    lastCloneResult.value = null
    smurfModalVisible.value = true
  }

  const closeSmurfModal = () => {
    if (smurfBusy.value) return
    smurfModalVisible.value = false
  }

  const resetCloneResult = () => {
    smurfError.value = ''
    lastCloneResult.value = null
  }

  const executeSmurfClone = async (req: SmurfCloneRequest): Promise<SmurfCloneResult | null> => {
    if (smurfBusy.value) return null
    smurfError.value = ''

    const allowed = await confirmIfCS2Running({
      confirm: opts.confirm,
      actionLabel: '克隆配置到小号',
    })
    if (!allowed) return null

    smurfBusy.value = true
    try {
      const res = await cloneAccountConfig(req)
      lastCloneResult.value = res
      await opts.reloadAfterMutation([req.source_account_id, ...req.target_account_ids])
      if (res.failed_count > 0) {
        opts.showMessage(
          `克隆完成：成功 ${res.success_count} 个，失败 ${res.failed_count} 个，请查看明细`,
          true
        )
      } else {
        opts.showMessage(`已成功克隆配置到 ${res.success_count} 个小号`)
      }
      opts.logAction(
        `克隆账号配置: ${req.source_account_id} -> [${req.target_account_ids.join(', ')}] (成功 ${res.success_count}/${res.total_targets})`
      )
      return res
    } catch (err) {
      const msg = formatProfileError(err, 'smurf')
      smurfError.value = msg
      opts.showMessage(`克隆配置失败：${msg}`, true)
      return null
    } finally {
      smurfBusy.value = false
    }
  }

  // ==================== Netcafe Temp Mode ====================

  const loadNetcafeStatus = async () => {
    netcafeLoading.value = true
    try {
      netcafeStatus.value = await getNetcafeSessionStatus()
    } catch {
      // 启动阶段路径未就绪时保持静默，不打断工作台加载
    } finally {
      netcafeLoading.value = false
    }
  }

  const openNetcafeModal = async () => {
    netcafeError.value = ''
    netcafeModalVisible.value = true
    await loadNetcafeStatus()
  }

  const closeNetcafeModal = () => {
    if (netcafeBusy.value) return
    netcafeModalVisible.value = false
  }

  const dismissExitSummary = () => {
    lastExitResult.value = null
  }

  const pickPortableZip = async (): Promise<string> => {
    try {
      const chosen = await pickNetcafePortablePackage()
      return (chosen || '').trim()
    } catch (err) {
      const msg = formatProfileError(err, 'netcafe-enter')
      netcafeError.value = msg
      opts.showMessage(`选择便携包失败：${msg}`, true)
      return ''
    }
  }

  const enterNetcafe = async (req: EnterNetcafeRequest): Promise<NetcafeSessionStatus | null> => {
    if (netcafeBusy.value) return null
    netcafeError.value = ''
    lastExitResult.value = null

    const allowed = await confirmIfCS2Running({
      confirm: opts.confirm,
      actionLabel: '进入网吧临时模式',
    })
    if (!allowed) return null

    netcafeBusy.value = true
    try {
      const status = await enterNetcafeSession(req)
      netcafeStatus.value = status
      netcafeModalVisible.value = false
      await opts.reloadAfterMutation([req.target_account_id])
      opts.showMessage(
        `已进入网吧模式（已给原机留底，走之前点顶部条即可一键还原）`
      )
      opts.logAction(
        `进入网吧临时模式: 会话 ${status.session_id || ''} 目标账号 ${status.target_account_id || req.target_account_id}`
      )
      return status
    } catch (err) {
      const msg = formatProfileError(err, 'netcafe-enter')
      netcafeError.value = msg
      opts.showMessage(`进入网吧模式失败：${msg}`, true)
      return null
    } finally {
      netcafeBusy.value = false
    }
  }

  const executeExitNetcafe = async (req: ExitNetcafeRequest): Promise<ExitNetcafeResult | null> => {
    if (netcafeBusy.value) return null
    netcafeError.value = ''

    const allowed = await confirmIfCS2Running({
      confirm: opts.confirm,
      actionLabel: '还原原机配置并退出网吧模式',
    })
    if (!allowed) return null

    netcafeBusy.value = true
    try {
      const res = await exitNetcafeSession(req)
      lastExitResult.value = res
      netcafeModalVisible.value = false
      await loadNetcafeStatus()
      await opts.reloadAfterMutation(res.target_account_id ? [res.target_account_id] : undefined)
      const parts: string[] = []
      if (res.restored_userdata_730) parts.push('原机账号配置已还原')
      if (res.restored_cfg_files.length > 0) parts.push(`恢复 ${res.restored_cfg_files.length} 个 CFG`)
      if (res.deleted_cfg_files.length > 0) parts.push(`清理 ${res.deleted_cfg_files.length} 个新增临时文件`)
      if (res.restored_launch_options) parts.push('启动项已恢复')
      const detailText = parts.length > 0 ? `：${parts.join('、')}` : ''
      opts.showMessage(`已退出网吧模式${detailText}`)
      opts.logAction(`退出网吧临时模式: 会话 ${res.session_id}${detailText}`)
      return res
    } catch (err) {
      const msg = formatProfileError(err, 'netcafe-exit')
      netcafeError.value = msg
      opts.showMessage(`退出网吧模式失败：${msg}`, true)
      return null
    } finally {
      netcafeBusy.value = false
    }
  }

  const requestExitNetcafe = (options?: {
    deleteTempImport?: boolean
    skipLaunchOptions?: boolean
  }): Promise<ExitNetcafeResult | null> => {
    if (netcafeBusy.value) return Promise.resolve(null)
    const status = netcafeStatus.value
    const deleteTemp = options?.deleteTempImport ?? true
    const skipLO = options?.skipLaunchOptions ?? false

    const steps: string[] = []
    if (status?.applied_userdata_730) steps.push('还原原机账号 730 配置')
    if (status?.baseline_had_cfg || (status?.added_cfg_files?.length ?? 0) > 0) {
      steps.push('恢复原机 CFG 并删除本次新增的临时文件')
    }
    if (status?.launch_options_modified && !skipLO) {
      steps.push('还原原机 Steam 启动项（需关闭 Steam）')
    }
    if (deleteTemp && status?.temp_imported_source_id) {
      steps.push('删除临时导入的便携包备份')
    }

    return new Promise<ExitNetcafeResult | null>((resolve) => {
      opts.confirm({
        title: '还原这台电脑并退出网吧模式',
        message: '确定要恢复原机配置并清理你的临时痕迹吗？',
        detail: steps.length > 0 ? `本次将执行：${steps.join('；')}。` : '将清除本次网吧临时会话状态。',
        icon: 'restore',
        confirmText: '还原并退出',
        cancelText: '暂不退出',
        onCancel: () => resolve(null),
        onConfirm: async () => {
          const res = await executeExitNetcafe({
            delete_temp_import: deleteTemp,
            skip_launch_options: skipLO,
          })
          resolve(res)
        },
      })
    })
  }

  return {
    // Scene profiles
    sceneModalVisible,
    scenePresets,
    sceneProfiles,
    scenesLoading,
    profilesBusy,
    sceneError,
    sceneSaveSeq,
    lastApplyResult,
    loadScenePresets,
    loadSceneProfiles,
    openSceneModal,
    closeSceneModal,
    clearSceneResult,
    saveScene,
    applyScene,
    deleteScene,
    // Smurf clone
    smurfModalVisible,
    smurfBusy,
    smurfError,
    lastCloneResult,
    openSmurfModal,
    closeSmurfModal,
    resetCloneResult,
    executeSmurfClone,
    // Netcafe temp mode
    netcafeModalVisible,
    netcafeStatus,
    netcafeLoading,
    netcafeBusy,
    netcafeError,
    lastExitResult,
    isNetcafeActive,
    loadNetcafeStatus,
    openNetcafeModal,
    closeNetcafeModal,
    dismissExitSummary,
    pickPortableZip,
    enterNetcafe,
    executeExitNetcafe,
    requestExitNetcafe,
  }
}
