import { ref } from 'vue'
import {
  isSteamRunning,
  startSteam,
  shutdownSteam,
  switchSteamAccount,
  switchSteamAccountWithOptions,
} from '../utils/wails'
import type { CS2LaunchServer, UserCardInfo } from '../types'
import { shouldMirrorBackendLog } from '../utils/logMirror'
import {
  CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG,
  ensureCS2NotRunningForSteamShutdown,
  isCS2RunningError,
} from '../utils/cs2Guard'

const CS2_RUNNING_SWITCH_BLOCK_MSG = '检测到 CS2 正在运行，请先退出游戏后再切换账号'

export interface UseSteamProcessOptions {
  showMessage: (msg: string, isError?: boolean) => void
  logAction: (msg: string) => void
  /** 切换账号成功后账号列表要重读（remember_password 等状态会变）。 */
  reloadUsers: () => Promise<void>
}

/**
 * Steam 客户端进程与账号切换。
 *
 * 从 LocalBackupView 里搬出来的：六个状态标志 + 五个动作，和另外几十个 ref
 * 混在一起时，「切换账号到底刷新了哪些东西」要靠通读整个文件才能回答。
 */
export function useSteamProcess(opts: UseSteamProcessOptions) {
  const mirrorLog = (msg: string) => {
    if (shouldMirrorBackendLog()) opts.logAction(msg)
  }
  const isSteamActive = ref(false)
  const steamCheckLoading = ref(false)
  const steamActionLoading = ref(false)

  const switchModalVisible = ref(false)
  const switchTargetUser = ref<UserCardInfo | null>(null)
  const switchActionLoading = ref(false)

  /** 查一下 Steam 是否在跑。查不到就保持上一次的判断，不把界面闪成「未运行」。 */
  async function checkSteamStatus() {
    steamCheckLoading.value = true
    try {
      isSteamActive.value = await isSteamRunning()
    } catch (err) {
      console.warn('Failed to check steam status:', err)
    } finally {
      steamCheckLoading.value = false
    }
  }

  async function shutdown() {
    const allowed = await ensureCS2NotRunningForSteamShutdown({
      showMessage: opts.showMessage,
      logAction: opts.logAction,
    })
    if (!allowed) return

    steamActionLoading.value = true
    mirrorLog('正在退出 Steam 客户端...')
    try {
      await shutdownSteam()
      isSteamActive.value = false
      opts.showMessage('Steam 客户端已安全退出')
      mirrorLog('Steam 客户端已成功退出')
    } catch (err) {
      if (isCS2RunningError(err)) {
        opts.showMessage(CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG, true)
        mirrorLog(CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG)
      } else {
        const msg = (err as Error)?.message || err
        opts.showMessage(`退出 Steam 失败: ${msg}`, true)
        mirrorLog(`退出 Steam 失败: ${msg}`)
      }
    } finally {
      steamActionLoading.value = false
    }
  }

  /**
   * 启动 Steam。
   *
   * @param launchGame true 表示连 CS2 一起拉起来（-applaunch 730），
   *   false 只后台启动客户端——切换账号之后走的是后者。
   */
  async function start(launchGame = true) {
    steamActionLoading.value = true
    mirrorLog(launchGame ? '正在启动 Steam 并运行 CS2...' : '正在后台启动 Steam 客户端...')
    try {
      await startSteam(launchGame)
      isSteamActive.value = true
      opts.showMessage(launchGame ? 'Steam 已启动并拉起 CS2！' : 'Steam 客户端已启动！')
      mirrorLog(launchGame ? 'Steam 及 CS2 启动成功' : 'Steam 客户端启动成功')
    } catch (err) {
      const msg = (err as Error)?.message || err
      opts.showMessage(`启动 Steam 失败: ${msg}`, true)
      mirrorLog(`启动 Steam 失败: ${msg}`)
    } finally {
      steamActionLoading.value = false
    }
  }

  /** 点账号卡上的「切换账号」：先检查 CS2 是否在运行，未运行才开确认框。 */
  async function requestSwitch(u: UserCardInfo) {
    const allowed = await ensureCS2NotRunningForSteamShutdown({
      showMessage: opts.showMessage,
      logAction: opts.logAction,
      blockMessage: CS2_RUNNING_SWITCH_BLOCK_MSG,
    })
    if (!allowed) return
    switchTargetUser.value = u
    switchModalVisible.value = true
  }

  /** 确认框里点了确认。切换账号会让 Steam 重启，所以成功后要重查进程状态。 */
  async function confirmSwitch(switchOpts?: { launchCS2?: boolean; serverMode?: CS2LaunchServer | string }) {
    const u = switchTargetUser.value
    if (!u) return

    const targetAcc = u.account_name || u.account_id
    const launchCS2 = Boolean(switchOpts?.launchCS2)
    const serverMode = launchCS2 ? String(switchOpts?.serverMode || '') : ''
    const serverLabel =
      serverMode === 'perfectworld'
        ? '（国服）'
        : serverMode === 'worldwide'
          ? '（国际服）'
          : ''

    switchActionLoading.value = true
    try {
      mirrorLog(
        launchCS2
          ? `正在切换 Steam 账号至 [${u.username}] (${targetAcc}) 并启动 CS2${serverLabel}...`
          : `正在切换 Steam 账号至 [${u.username}] (${targetAcc})...`
      )
      if (launchCS2) {
        await switchSteamAccountWithOptions(targetAcc, true, serverMode)
      } else {
        await switchSteamAccount(targetAcc)
      }
      switchModalVisible.value = false
      opts.showMessage(
        launchCS2
          ? `切换成功，Steam 正在重启并拉起 CS2${serverLabel}...`
          : '切换成功，Steam 正在重新启动...'
      )
      mirrorLog(
        launchCS2
          ? `已成功切换 Steam 账号至 [${u.username}] (${targetAcc})，正在启动 CS2${serverLabel}`
          : `已成功切换 Steam 账号至 [${u.username}] (${targetAcc})，Steam 正在重新启动`
      )
      await opts.reloadUsers()
      await checkSteamStatus()
    } catch (err) {
      if (isCS2RunningError(err)) {
        opts.showMessage(CS2_RUNNING_SWITCH_BLOCK_MSG, true)
        mirrorLog(CS2_RUNNING_SWITCH_BLOCK_MSG)
      } else {
        const msg = (err as Error)?.message || err
        opts.showMessage(`切换 Steam 账号失败: ${msg}`, true)
        mirrorLog(`切换 Steam 账号失败: ${msg}`)
      }
    } finally {
      switchActionLoading.value = false
    }
  }

  function closeSwitchModal() {
    switchModalVisible.value = false
  }

  return {
    isSteamActive,
    steamCheckLoading,
    steamActionLoading,
    switchModalVisible,
    switchTargetUser,
    switchActionLoading,
    checkSteamStatus,
    shutdown,
    start,
    requestSwitch,
    confirmSwitch,
    closeSwitchModal,
  }
}
