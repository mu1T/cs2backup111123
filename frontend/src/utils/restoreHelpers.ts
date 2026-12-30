import { isSteamRunning } from './wails'
import { ensureCS2NotRunningForSteamShutdown } from './cs2Guard'
import { formatSteamCloudRestoreReminder, STEAM_CLOUD_REMINDER_TITLE } from './steamCloud'
import type { ConfirmOptions } from '../composables/useConfirm'
import type { SteamCloudStatus } from '../types'

export type SteamLaunchOptionsAction =
  | 'proceed'
  | 'skip_launch_options'
  | 'close_steam'
  | 'cancel'

export interface SteamLaunchOptionsGuardOptions {
  confirm: (opts: ConfirmOptions) => void
  showMessage: (msg: string, isError?: boolean) => void
  logAction?: (msg: string) => void
  message: string
  detail: string
  confirmText: string
  secondaryText?: string
}

/**
 * 写入或撤销 CS2 启动项（localconfig.vdf）前的 Steam 运行中守卫（ADR-0017）：
 * - Steam 未运行时直接返回 `'proceed'`；
 * - Steam 运行中时弹出选择框，让用户选择「跳过启动项」或「关闭 Steam 后继续」；
 * - 若选择关闭 Steam，先走 `ensureCS2NotRunningForSteamShutdown`（fail-closed）校验 CS2 未运行。
 */
export async function resolveSteamLaunchOptionsAction(
  opts: SteamLaunchOptionsGuardOptions,
): Promise<SteamLaunchOptionsAction> {
  let steamRunning = false
  try {
    steamRunning = Boolean(await isSteamRunning())
  } catch {
    steamRunning = false
  }
  if (!steamRunning) {
    return 'proceed'
  }

  const choice = await new Promise<SteamLaunchOptionsAction>((resolve) => {
    let settled = false
    const settle = (value: SteamLaunchOptionsAction) => {
      if (settled) return
      settled = true
      resolve(value)
    }
    opts.confirm({
      title: 'Steam 正在运行',
      message: opts.message,
      detail: opts.detail,
      icon: 'warning',
      confirmText: opts.confirmText,
      secondaryText: opts.secondaryText || '',
      cancelText: '取消',
      onConfirm: () => settle('close_steam'),
      onSecondary: () => settle('skip_launch_options'),
      onCancel: () => settle('cancel'),
    })
  })

  if (choice === 'close_steam') {
    const allowed = await ensureCS2NotRunningForSteamShutdown({
      showMessage: opts.showMessage,
      logAction: opts.logAction,
    })
    if (!allowed) {
      return 'cancel'
    }
  }

  return choice
}

export interface PostRestoreNotifyHandlers {
  showMessage: (msg: string, isError?: boolean) => void
  showNotice?: (title: string, msg: string) => void
}

/**
 * 还原完成后统一派发成功提示与非阻塞 Steam 云同步提醒。
 */
export function notifyPostRestore(
  successText: string,
  cloudStatus: SteamCloudStatus | null | undefined,
  handlers: PostRestoreNotifyHandlers,
): void {
  const cloudReminder = formatSteamCloudRestoreReminder(cloudStatus)
  if (cloudReminder && handlers.showNotice) {
    handlers.showMessage(successText)
    handlers.showNotice(STEAM_CLOUD_REMINDER_TITLE, cloudReminder)
  } else if (cloudReminder) {
    handlers.showMessage(`${successText} ${cloudReminder}`)
  } else {
    handlers.showMessage(successText)
  }
}
