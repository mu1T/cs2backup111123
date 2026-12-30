import type { SteamCloudStatus } from '../types'

export const STEAM_CLOUD_REMINDER_TITLE = 'Steam 云同步提醒'

/**
 * Formats a concise, non-blocking Chinese post-restore reminder when the target account
 * has active Steam Cloud tracking on CS2 configuration files.
 */
export function formatSteamCloudRestoreReminder(status?: SteamCloudStatus | null): string {
  if (!status?.cloud_tracked) {
    return ''
  }
  const count = status.tracked_file_count
  const scope = count > 0 ? `（当前同步 ${count} 个配置文件）` : ''
  return `该账号已开启 Steam 云同步${scope}。下次启动 CS2 如弹出 Steam 云冲突提示，请选择「上传本地文件」，避免云端旧配置覆盖刚刚还原的设置。`
}
