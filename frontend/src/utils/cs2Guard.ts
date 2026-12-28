import { isCS2Running } from './wails'
import { shouldMirrorBackendLog } from './logMirror'
import type { ConfirmOptions } from '../composables/useConfirm'

export const CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG =
  '检测到 CS2 正在运行，请先退出游戏后再退出 Steam'

export const CS2_RUNNING_WRITE_TITLE = '检测到 CS2 正在运行'
export const CS2_RUNNING_WRITE_DETAIL =
  '游戏运行期间写入配置可能被 CS2 退出时覆盖或无法立即生效。建议先退出 CS2 后再操作。'

export interface CS2BlockGuardOptions {
  showMessage: (msg: string, isError?: boolean) => void
  logAction?: (msg: string) => void
  blockMessage?: string
}

export interface CS2WriteConfirmOptions {
  /** 视图层确认框回调；未提供时按 fail-open 放行。 */
  confirm?: (opts: ConfirmOptions) => void
  /** 简短动作描述，如「保存配置文件」「还原账号配置」。 */
  actionLabel?: string
  title?: string
  message?: string
  detail?: string
  confirmText?: string
  cancelText?: string
  isDanger?: boolean
}

export function isCS2RunningError(err: unknown): boolean {
  const msg = String((err as Error)?.message || err || '')
  return /cs2 is (currently )?running/i.test(msg) || msg.includes('检测到 CS2 正在运行')
}

/**
 * 退出 Steam 前的硬阻断守卫（fail-closed）：
 * - CS2 正在运行时提示中文错误并返回 false；
 * - 检测接口抛错时同样返回 false，避免在未知状态下强杀 Steam。
 */
export async function ensureCS2NotRunningForSteamShutdown(
  opts: CS2BlockGuardOptions,
): Promise<boolean> {
  const blockMsg = opts.blockMessage || CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG
  const mirrorLog = (msg: string) => {
    if (opts.logAction && shouldMirrorBackendLog()) {
      opts.logAction(msg)
    }
  }

  try {
    if (await isCS2Running()) {
      opts.showMessage(blockMsg, true)
      mirrorLog(blockMsg)
      return false
    }
    return true
  } catch (err) {
    const detail = (err as Error)?.message || String(err)
    const errMsg = `检测 CS2 运行状态失败: ${detail}`
    opts.showMessage(errMsg, true)
    mirrorLog(errMsg)
    return false
  }
}

/**
 * 写入/还原配置前的非阻塞确认守卫（fail-open）：
 * - 检测接口抛错或未传入 confirm 时直接返回 true；
 * - CS2 未运行时直接返回 true；
 * - CS2 正在运行时弹出警告确认框：确认返回 true，取消返回 false。
 */
export async function confirmIfCS2Running(
  opts: CS2WriteConfirmOptions,
): Promise<boolean> {
  if (!opts.confirm) return true

  let running = false
  try {
    running = Boolean(await isCS2Running())
  } catch (err) {
    console.warn('CS2 running check failed (fail-open):', err)
    return true
  }

  if (!running) return true

  const action = opts.actionLabel || '写入配置'
  return await new Promise<boolean>((resolve) => {
    let settled = false
    const settle = (value: boolean) => {
      if (settled) return
      settled = true
      resolve(value)
    }

    opts.confirm!({
      title: opts.title ?? CS2_RUNNING_WRITE_TITLE,
      message: opts.message ?? `检测到 CS2 正在运行，确认继续${action}吗？`,
      detail: opts.detail ?? CS2_RUNNING_WRITE_DETAIL,
      icon: 'warning',
      confirmText: opts.confirmText ?? '仍要继续',
      cancelText: opts.cancelText ?? '取消',
      isDanger: opts.isDanger ?? false,
      onConfirm: () => settle(true),
      onCancel: () => settle(false),
    })
  })
}
