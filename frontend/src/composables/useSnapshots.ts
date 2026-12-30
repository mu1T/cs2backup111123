import { ref } from 'vue'
import {
  getSnapshots,
  createSnapshot,
  restoreVersion,
  restoreVersionSelective,
  deleteSnapshot,
  compareSnapshot,
  updateSnapshotNote,
  toggleSnapshotPin,
  compareSnapshots,
  isSteamRunning,
  shutdownSteam,
} from '../utils/wails'
import { USERDATA_FILE_RESTORE_CATEGORIES, type SnapshotInfo, type FileDiffItem } from '../types'
import { shouldMirrorBackendLog } from '../utils/logMirror'
import type { ConfirmOptions } from './useConfirm'
import {
  CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG,
  confirmIfCS2Running,
  ensureCS2NotRunningForSteamShutdown,
  isCS2RunningError,
} from '../utils/cs2Guard'
import { formatSteamCloudRestoreReminder, STEAM_CLOUD_REMINDER_TITLE } from '../utils/steamCloud'

export interface UseSnapshotsOptions {
  showMessage: (msg: string, isError?: boolean) => void
  /** 还原完成后的非阻塞提醒（如 Steam 云冲突处理指引）。 */
  showNotice?: (title: string, msg: string) => void
  logAction: (msg: string) => void
  setBusy: (busy: boolean) => void
  confirm: (opts: ConfirmOptions) => void
  /** 新建快照后账号「有备份」状态会变。 */
  reloadBackedUpAccounts: () => Promise<void>
  /** 还原后要重查撤销状态并重读该账号的画质 / 启动项摘要。 */
  reloadAccountDetail: (accountID: string) => Promise<void>
  /** 关闭 Steam 后同步更新进程状态标记。 */
  markSteamStopped?: () => void
}

/**
 * 配置快照：列表、新建、还原、删除、与本地实时配置比对。
 *
 * 从 LocalBackupView 里搬出来的。快照这块有九份状态（列表、加载中、备注、
 * 差异弹窗、差异项……）全散在顶层，而它只服务「快照」这一个职责。
 */
export function useSnapshots(opts: UseSnapshotsOptions) {
  const list = ref<SnapshotInfo[]>([])
  const loading = ref(false)
  const note = ref('')
  const modalVisible = ref(false)

  const diffVisible = ref(false)
  const diffSnapshotId = ref('')
  const diffTargetSnapshotId = ref('')
  const diffItems = ref<FileDiffItem[]>([])
  const diffLoading = ref(false)
  const compareBaseId = ref('')

  async function load(accountID: string) {
    if (!accountID || accountID === 'game_cfg') {
      list.value = []
      return
    }
    loading.value = true
    try {
      list.value = await getSnapshots(accountID)
    } catch (err) {
      // 读不到就保留原列表，不要把用户眼前的快照清空成「一个都没有」。
      console.warn(`Failed to load snapshots for ${accountID}:`, err)
    } finally {
      loading.value = false
    }
  }

  /** 打开快照面板前先刷一次列表，避免显示上一次的。 */
  async function open(accountID: string) {
    if (!accountID || accountID === 'game_cfg') {
      opts.showMessage('请先选择一个 Steam 账号', true)
      return
    }
    compareBaseId.value = ''
    await load(accountID)
    modalVisible.value = true
  }

  function close() {
    modalVisible.value = false
    compareBaseId.value = ''
  }

  async function create(accountID: string) {
    if (!accountID || accountID === 'game_cfg') {
      opts.showMessage('请先选择要创建快照的账号', true)
      return
    }

    opts.setBusy(true)
    try {
      const text = note.value.trim()
      if (shouldMirrorBackendLog()) {
        opts.logAction(`正在为账号 [${accountID}] 创建配置备份 (备注: ${text || '无'})...`)
      }
      const snap = await createSnapshot(accountID, text)
      note.value = ''
      await load(accountID)
      await opts.reloadBackedUpAccounts()
      opts.showMessage(`已为账号 [${accountID}] 创建快照 [${snap.id}]`)
      if (shouldMirrorBackendLog()) {
        opts.logAction(`快照 [${snap.id}] 已创建`)
      }
    } catch (err) {
      opts.showMessage(`创建快照失败: ${(err as Error)?.message || err}`, true)
    } finally {
      opts.setBusy(false)
    }
  }

  /** 还原某个快照。不可逆（虽然系统会自动留一份 restore_originals），先问。 */
  function restore(accountID: string, snap: SnapshotInfo) {
    if (!accountID || accountID === 'game_cfg') return

    opts.confirm({
      title: '还原快照版本',
      message: `确认将快照 [${snap.id}] (${snap.note || '无备注'}) 还原至本地账号 [${accountID}] 吗？`,
      detail: '还原前会自动备份当前配置，随时可以撤销。',
      icon: 'restore',
      confirmText: '确认还原',
      onConfirm: async () => {
        let skipLaunchOptions = false
        let shouldShutdownSteam = false

        if (snap.launch_options_captured) {
          let steamRunning = false
          try {
            steamRunning = Boolean(await isSteamRunning())
          } catch {
            steamRunning = false
          }

          if (steamRunning) {
            const choice = await new Promise<'close_steam' | 'skip_launch_options' | 'cancel'>((resolve) => {
              let settled = false
              const settle = (val: 'close_steam' | 'skip_launch_options' | 'cancel') => {
                if (settled) return
                settled = true
                resolve(val)
              }
              opts.confirm({
                title: 'Steam 正在运行',
                message: '该快照包含 CS2 启动项，检测到 Steam 正在运行，直接还原可能被 Steam 退出时覆盖。',
                detail: '你可以跳过启动项仅还原其余配置，或关闭 Steam 后完整还原。',
                icon: 'warning',
                confirmText: '关闭 Steam 后完整还原',
                secondaryText: '跳过启动项，仅还原其余配置',
                cancelText: '取消',
                onConfirm: () => settle('close_steam'),
                onSecondary: () => settle('skip_launch_options'),
                onCancel: () => settle('cancel'),
              })
            })
            if (choice === 'cancel') return
            if (choice === 'skip_launch_options') {
              skipLaunchOptions = true
            } else if (choice === 'close_steam') {
              const allowed = await ensureCS2NotRunningForSteamShutdown({
                showMessage: opts.showMessage,
                logAction: opts.logAction,
              })
              if (!allowed) return
              shouldShutdownSteam = true
            }
          }
        }

        if (!shouldShutdownSteam) {
          const ok = await confirmIfCS2Running({
            confirm: opts.confirm,
            actionLabel: `还原快照 [${snap.id}]`,
          })
          if (!ok) return
        }

        opts.setBusy(true)
        try {
          if (shouldShutdownSteam) {
            if (shouldMirrorBackendLog()) {
              opts.logAction('正在退出 Steam 以便安全写入 CS2 启动项...')
            }
            await shutdownSteam()
            opts.markSteamStopped?.()
          }

          if (shouldMirrorBackendLog()) {
            opts.logAction(`正在还原账号 [${accountID}] 的备份 [${snap.id}]...`)
          }
          const res = skipLaunchOptions
            ? await restoreVersionSelective(accountID, snap.id, [...USERDATA_FILE_RESTORE_CATEGORIES])
            : await restoreVersion(accountID, snap.id)
          const successText = skipLaunchOptions
            ? `已跳过启动项，快照 [${snap.id}] 其余配置已恢复至本地账号 [${accountID}]！`
            : `快照 [${snap.id}] 已安全恢复至本地账号 [${accountID}]！`
          const cloudReminder = formatSteamCloudRestoreReminder(res?.steam_cloud_status)
          if (cloudReminder && opts.showNotice) {
            opts.showMessage(successText)
            opts.showNotice(STEAM_CLOUD_REMINDER_TITLE, cloudReminder)
          } else if (cloudReminder) {
            opts.showMessage(`${successText} ${cloudReminder}`)
          } else {
            opts.showMessage(successText)
          }
          if (shouldMirrorBackendLog()) {
            opts.logAction(`账号 [${accountID}] 快照版本 [${snap.id}] 恢复成功`)
          }
          await opts.reloadAccountDetail(accountID)
        } catch (err) {
          if (isCS2RunningError(err)) {
            opts.showMessage(CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG, true)
          } else {
            opts.showMessage(`恢复快照失败: ${(err as Error)?.message || err}`, true)
          }
        } finally {
          opts.setBusy(false)
        }
      },
    })
  }

  function remove(accountID: string, snap: SnapshotInfo) {
    if (!accountID || accountID === 'game_cfg') return

    opts.confirm({
      title: '删除快照',
      message: `确认删除快照 [${snap.id}] 吗？`,
      detail: '删除后无法恢复。',
      icon: 'danger',
      confirmText: '确认删除',
      isDanger: true,
      onConfirm: async () => {
        opts.setBusy(true)
        try {
          if (shouldMirrorBackendLog()) {
            opts.logAction(`正在删除账号 [${accountID}] 的快照 [${snap.id}]...`)
          }
          await deleteSnapshot(accountID, snap.id)
          if (compareBaseId.value === snap.id) {
            compareBaseId.value = ''
          }
          await load(accountID)
          opts.showMessage(`快照 [${snap.id}] 已成功删除`)
          if (shouldMirrorBackendLog()) {
            opts.logAction(`账号 [${accountID}] 的快照 [${snap.id}] 已删除`)
          }
        } catch (err) {
          opts.showMessage(`删除快照失败: ${(err as Error)?.message || err}`, true)
        } finally {
          opts.setBusy(false)
        }
      },
    })
  }

  /** 更新指定快照的备注，并原地同步列表。 */
  async function updateNote(accountID: string, snapshotID: string, newNote: string): Promise<boolean> {
    if (!accountID || accountID === 'game_cfg' || !snapshotID) return false
    opts.setBusy(true)
    try {
      const trimmed = newNote.trim()
      const updated = await updateSnapshotNote(accountID, snapshotID, trimmed)
      list.value = list.value.map((item) => (item.id === snapshotID ? { ...item, ...updated } : item))
      opts.showMessage(`快照 [${snapshotID}] 备注已更新`)
      if (shouldMirrorBackendLog()) {
        opts.logAction(`账号 [${accountID}] 快照 [${snapshotID}] 备注已更新`)
      }
      return true
    } catch (err) {
      opts.showMessage(`修改快照备注失败: ${(err as Error)?.message || err}`, true)
      return false
    } finally {
      opts.setBusy(false)
    }
  }

  /** 切换快照置顶状态（置顶快照在自动清理时额外豁免保留）。 */
  async function togglePin(accountID: string, snap: SnapshotInfo): Promise<boolean> {
    if (!accountID || accountID === 'game_cfg') return false
    opts.setBusy(true)
    try {
      const updated = await toggleSnapshotPin(accountID, snap.id)
      list.value = list.value.map((item) => (item.id === snap.id ? { ...item, ...updated } : item))
      if (updated.pinned) {
        opts.showMessage(`已置顶快照 [${snap.id}]（自动清理时跳过）`)
        if (shouldMirrorBackendLog()) {
          opts.logAction(`账号 [${accountID}] 快照 [${snap.id}] 已置顶`)
        }
      } else {
        opts.showMessage(`已取消快照 [${snap.id}] 的置顶`)
        if (shouldMirrorBackendLog()) {
          opts.logAction(`账号 [${accountID}] 快照 [${snap.id}] 已取消置顶`)
        }
      }
      return true
    } catch (err) {
      opts.showMessage(`切换置顶状态失败: ${(err as Error)?.message || err}`, true)
      return false
    } finally {
      opts.setBusy(false)
    }
  }

  /** 比对快照与本地实时配置。差异弹窗自己管理开关，失败时不开。 */
  async function openDiff(accountID: string, snap: SnapshotInfo) {
    diffLoading.value = true
    try {
      if (shouldMirrorBackendLog()) {
        opts.logAction(`正在对比账号 [${accountID}] 快照 [${snap.id}] 和当前本地配置...`)
      }
      const items = await compareSnapshot(accountID, snap.id)
      diffItems.value = items
      diffSnapshotId.value = snap.id
      diffTargetSnapshotId.value = ''
      diffVisible.value = true
      const changed = items.filter((i) => i.status !== 'identical').length
      if (shouldMirrorBackendLog()) {
        opts.logAction(`比对完成，发现 ${changed} 处配置文件变动`)
      }
    } catch (err) {
      opts.showMessage(`比对失败: ${(err as Error)?.message || err}`, true)
    } finally {
      diffLoading.value = false
    }
  }

  /** 比对同一账号下任意两份快照的差异，并在 DiffModal 中展示「快照 A vs 快照 B」。 */
  async function comparePair(accountID: string, baseId: string, targetId: string) {
    if (!accountID || accountID === 'game_cfg' || !baseId || !targetId) return
    if (baseId === targetId) {
      opts.showMessage('请选择两份不同的快照进行对比', true)
      return
    }
    diffLoading.value = true
    try {
      if (shouldMirrorBackendLog()) {
        opts.logAction(`正在比对账号 [${accountID}] 快照 [${baseId}] vs [${targetId}]...`)
      }
      const items = await compareSnapshots(accountID, baseId, targetId)
      diffItems.value = items
      diffSnapshotId.value = baseId
      diffTargetSnapshotId.value = targetId
      diffVisible.value = true
      const changed = items.filter((i) => i.status !== 'identical').length
      if (shouldMirrorBackendLog()) {
        opts.logAction(`双快照比对完成 [${baseId} vs ${targetId}]，发现 ${changed} 处配置文件变动`)
      }
    } catch (err) {
      opts.showMessage(`双快照比对失败: ${(err as Error)?.message || err}`, true)
    } finally {
      diffLoading.value = false
    }
  }

  function closeDiff() {
    diffVisible.value = false
  }

  return {
    list,
    loading,
    note,
    modalVisible,
    diffVisible,
    diffSnapshotId,
    diffTargetSnapshotId,
    diffItems,
    diffLoading,
    compareBaseId,
    load,
    open,
    close,
    create,
    restore,
    remove,
    updateNote,
    togglePin,
    openDiff,
    comparePair,
    closeDiff,
  }
}
