import { ref } from 'vue'
import {
  getLaunchOptions,
  setLaunchOptions,
  syncLaunchOptions,
  isSteamRunning,
  shutdownSteam,
} from '../utils/wails'
import { shouldMirrorBackendLog } from '../utils/logMirror'
import { hasFlag, addFlag, toggleFlag } from '../utils/launchOptions'
import {
  CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG,
  ensureCS2NotRunningForSteamShutdown,
  isCS2RunningError,
} from '../utils/cs2Guard'

export interface UseLaunchOptionsOptions {
  showMessage: (msg: string, isError?: boolean) => void
  logAction: (msg: string) => void
  setBusy: (busy: boolean) => void
  /** 复制到剪贴板，成功后回调。视图那边有一层权限失败降级。 */
  copy: (text: string, onSuccess: () => void) => void
  /** 为了写启动项而退出 Steam 之后，把进程状态标记成未运行。 */
  markSteamStopped: () => void
}

/**
 * CS2 启动项：读取、快捷开关、编辑保存及跨账号同步。
 *
 * 纯文本处理（词边界匹配、`-freq` 互斥替换、差异比对）在 utils/launchOptions.ts，
 * 这里只管状态与 IO。
 *
 * 保存流程有一个分支：Steam 正在跑的时候写启动项可能不生效（它会在退出时
 * 把 localconfig 写回去），所以要问用户「要不要先退出 Steam」。
 */
export function useLaunchOptions(opts: UseLaunchOptionsOptions) {
  const current = ref('')
  const loading = ref(false)
  const editVisible = ref(false)
  const editInput = ref('')
  /** 保存时发现 Steam 在跑，弹「需要先退出」的确认框。 */
  const steamPromptVisible = ref(false)
  const copySuccess = ref(false)
  /** 其他账号当前的启动项缓存，用于跨账号同步的差异预览。 */
  const accountOptionsMap = ref<Record<string, string>>({})
  const syncOptionsLoading = ref(false)
  /** 摘要条快捷切换被 Steam 运行检查拦截时暂存的待写入变更。 */
  let pendingToggle: { next: string; wasActive: boolean; preset: string } | null = null
  /** 跨账号同步保存被 Steam 运行检查拦截时暂存的附加目标账号列表。 */
  let pendingSyncTargetIds: string[] = []

  async function checkSteamRunning(): Promise<boolean> {
    try {
      return Boolean(await isSteamRunning())
    } catch (err) {
      // 查不到就按「没在跑」处理：多问一句比写不进去强。
      console.warn('Steam running check failed:', err)
      return false
    }
  }

  async function load(accountID: string) {
    if (!accountID || accountID === 'game_cfg') {
      current.value = ''
      return
    }
    loading.value = true
    try {
      current.value = await getLaunchOptions(accountID)
    } catch (err) {
      console.warn(`Failed to load launch options for ${accountID}:`, err)
      current.value = ''
    } finally {
      loading.value = false
    }
  }

  async function loadAccountOptions(accountIDs: string[]) {
    const unique = [...new Set(accountIDs.filter((id) => id && id !== 'game_cfg'))]
    if (unique.length === 0) return

    syncOptionsLoading.value = true
    try {
      const pairs = await Promise.all(
        unique.map(async (id) => {
          try {
            const val = await getLaunchOptions(id)
            return [id, val || ''] as const
          } catch {
            return [id, ''] as const
          }
        })
      )
      const nextMap: Record<string, string> = { ...accountOptionsMap.value }
      for (const [id, val] of pairs) {
        nextMap[id] = val
      }
      accountOptionsMap.value = nextMap
    } finally {
      syncOptionsLoading.value = false
    }
  }

  function copyCurrent() {
    if (!current.value) return
    opts.copy(current.value, () => {
      copySuccess.value = true
      setTimeout(() => {
        copySuccess.value = false
      }, 2000)
      opts.logAction(`已复制 CS2 启动项: ${current.value}`)
      opts.showMessage('CS2 启动项已成功复制至剪贴板')
    })
  }

  function openEdit() {
    editInput.value = current.value
    editVisible.value = true
  }

  function closeEdit() {
    editVisible.value = false
  }

  function isActive(preset: string) {
    return hasFlag(current.value, preset)
  }

  function isActiveInModal(preset: string) {
    return hasFlag(editInput.value, preset)
  }

  /** 编辑弹窗里的「追加」按钮。 */
  function addPreset(preset: string) {
    editInput.value = addFlag(editInput.value, preset)
  }

  /** 编辑弹窗里点某个快捷参数：有就去掉，没有就加上。 */
  function toggleInModal(preset: string) {
    editInput.value = toggleFlag(editInput.value, preset).next
  }

  /** 摘要条上直接点某个快捷参数：先检查 Steam 运行状态，未运行时立刻写回后端。 */
  async function toggle(accountID: string, preset: string) {
    if (!accountID || accountID === 'game_cfg') return

    const { next, wasActive } = toggleFlag(current.value, preset)
    if (await checkSteamRunning()) {
      pendingToggle = { next, wasActive, preset }
      pendingSyncTargetIds = []
      steamPromptVisible.value = true
      return
    }

    await executeToggle(accountID, next, wasActive, preset, false)
  }

  async function executeToggle(
    accountID: string,
    next: string,
    wasActive: boolean,
    preset: string,
    exitSteam: boolean,
  ) {
    if (!accountID || accountID === 'game_cfg') return

    if (exitSteam) {
      const allowed = await ensureCS2NotRunningForSteamShutdown({
        showMessage: opts.showMessage,
        logAction: opts.logAction,
      })
      if (!allowed) return
    }

    opts.setBusy(true)
    try {
      if (exitSteam) {
        if (shouldMirrorBackendLog()) {
          opts.logAction('正在退出 Steam 以便使启动项写入生效...')
        }
        await shutdownSteam()
        opts.markSteamStopped()
      }

      if (shouldMirrorBackendLog()) {
        opts.logAction(
          wasActive
            ? `正在从账号 [${accountID}] 启动项中移除 [${preset}]...`
            : `正在向账号 [${accountID}] 启动项中追加 [${preset}]...`,
        )
      }
      await setLaunchOptions(accountID, next)
      current.value = next
      opts.showMessage(wasActive ? `已从启动项移除: ${preset}` : `已追加至启动项: ${preset}`)
      if (shouldMirrorBackendLog()) {
        opts.logAction(`账号 [${accountID}] CS2 启动项已更新为: ${next || '(空)'}`)
      }
    } catch (err) {
      if (isCS2RunningError(err)) {
        opts.showMessage(CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG, true)
        if (shouldMirrorBackendLog()) {
          opts.logAction(CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG)
        }
      } else {
        const detail = (err as Error)?.message || err
        opts.showMessage(`更新启动项失败: ${detail}`, true)
        if (shouldMirrorBackendLog()) {
          opts.logAction(`更新启动项失败: ${detail}`)
        }
      }
    } finally {
      opts.setBusy(false)
    }
  }

  /** 编辑弹窗点保存（可附带要同步的其他账号 ID）：先看 Steam 在不在跑，在跑就问一句。 */
  async function save(accountID: string, syncTargetIds: string[] = []) {
    if (!accountID || accountID === 'game_cfg') return

    const extraTargets = [...new Set(syncTargetIds.filter((id) => id && id !== 'game_cfg' && id !== accountID))]
    pendingToggle = null
    if (await checkSteamRunning()) {
      pendingSyncTargetIds = extraTargets
      steamPromptVisible.value = true
      return
    }

    pendingSyncTargetIds = []
    await executeSave(accountID, false, extraTargets)
  }

  /** 用户在「需要先退出 Steam」的确认框里做了选择。 */
  async function confirmSave(accountID: string, shouldExitSteam: boolean) {
    const pending = pendingToggle
    const syncTargets = [...pendingSyncTargetIds]
    pendingToggle = null
    pendingSyncTargetIds = []
    steamPromptVisible.value = false
    if (!shouldExitSteam) return

    if (pending) {
      await executeToggle(accountID, pending.next, pending.wasActive, pending.preset, true)
    } else {
      await executeSave(accountID, true, syncTargets)
    }
  }

  async function executeSave(accountID: string, exitSteam: boolean, syncTargetIds: string[] = []) {
    if (!accountID || accountID === 'game_cfg') return

    if (exitSteam) {
      const allowed = await ensureCS2NotRunningForSteamShutdown({
        showMessage: opts.showMessage,
        logAction: opts.logAction,
      })
      if (!allowed) return
    }

    opts.setBusy(true)
    try {
      if (exitSteam) {
        if (shouldMirrorBackendLog()) {
          opts.logAction('正在退出 Steam 以便使启动项写入生效...')
        }
        await shutdownSteam()
        opts.markSteamStopped()
      }

      const value = editInput.value.trim()
      const extraTargets = [...new Set(syncTargetIds.filter((id) => id && id !== 'game_cfg' && id !== accountID))]

      if (extraTargets.length > 0) {
        const allTargets = [accountID, ...extraTargets]
        if (shouldMirrorBackendLog()) {
          opts.logAction(`正在将 CS2 启动项同步至 ${allTargets.length} 个账号...`)
        }
        const res = await syncLaunchOptions(allTargets, value)
        const nextMap: Record<string, string> = { ...accountOptionsMap.value }
        let currentSucceeded = false
        for (const item of res.results || []) {
          if (item.success) {
            nextMap[item.account_id] = item.new_options
            if (item.account_id === accountID) {
              currentSucceeded = true
            }
          }
        }
        accountOptionsMap.value = nextMap
        if (currentSucceeded || res.failed_count === 0) {
          current.value = res.options ?? value
        }
        editVisible.value = false
        if (res.failed_count > 0) {
          opts.showMessage(
            `已同步启动项：成功 ${res.success_count + res.skipped_count} 个账号，失败 ${res.failed_count} 个（详情见日志）`,
            true
          )
        } else {
          opts.showMessage(`已同步启动项至 ${res.total_count} 个账号！`)
        }
        if (shouldMirrorBackendLog()) {
          opts.logAction(
            `CS2 启动项跨账号同步完成（更新 ${res.success_count} 个，已一致 ${res.skipped_count} 个，失败 ${res.failed_count} 个）`
          )
        }
        return
      }

      if (shouldMirrorBackendLog()) {
        opts.logAction(`正在更新账号 [${accountID}] 的 CS2 启动项...`)
      }
      await setLaunchOptions(accountID, value)
      current.value = value
      editVisible.value = false
      opts.showMessage('CS2 启动项保存成功！')
      if (shouldMirrorBackendLog()) {
        opts.logAction(`账号 [${accountID}] CS2 启动项更新成功: ${value}`)
      }
    } catch (err) {
      if (isCS2RunningError(err)) {
        opts.showMessage(CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG, true)
        if (shouldMirrorBackendLog()) {
          opts.logAction(CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG)
        }
      } else {
        const detail = (err as Error)?.message || err
        opts.showMessage(`保存启动项失败: ${detail}`, true)
        if (shouldMirrorBackendLog()) {
          opts.logAction(`保存启动项失败: ${detail}`)
        }
      }
    } finally {
      opts.setBusy(false)
    }
  }

  return {
    current,
    loading,
    editVisible,
    editInput,
    steamPromptVisible,
    copySuccess,
    accountOptionsMap,
    syncOptionsLoading,
    load,
    loadAccountOptions,
    copyCurrent,
    openEdit,
    closeEdit,
    isActive,
    isActiveInModal,
    addPreset,
    toggleInModal,
    toggle,
    save,
    confirmSave,
    executeSave,
  }
}
