import { describe, it, expect, vi, beforeEach } from 'vitest'
import type { SnapshotInfo } from '../types'

const h = vi.hoisted(() => ({
  getSnapshots: vi.fn(),
  createSnapshot: vi.fn(),
  restoreVersion: vi.fn(),
  restoreVersionSelective: vi.fn(),
  deleteSnapshot: vi.fn(),
  compareSnapshot: vi.fn(),
  updateSnapshotNote: vi.fn(),
  toggleSnapshotPin: vi.fn(),
  compareSnapshots: vi.fn(),
  isCS2Running: vi.fn(),
  isSteamRunning: vi.fn(),
  shutdownSteam: vi.fn(),
}))

vi.mock('../utils/wails', () => h)

import { useSnapshots } from './useSnapshots'

const SNAP = { id: 'snap_1', note: '开黑前', created_at: '', total_files: 3, total_bytes: 100 } as unknown as SnapshotInfo

function setup() {
  const showMessage = vi.fn()
  const showNotice = vi.fn()
  const logAction = vi.fn()
  const setBusy = vi.fn()
  const confirm = vi.fn()
  const reloadBackedUpAccounts = vi.fn(async () => undefined)
  const reloadAccountDetail = vi.fn(async () => undefined)
  const reloadUsers = vi.fn(async () => undefined)
  const markSteamStopped = vi.fn()
  const api = useSnapshots({
    showMessage,
    showNotice,
    logAction,
    setBusy,
    confirm,
    reloadBackedUpAccounts,
    reloadAccountDetail,
    reloadUsers,
    markSteamStopped,
  })
  return { api, showMessage, showNotice, logAction, setBusy, confirm, reloadBackedUpAccounts, reloadAccountDetail, reloadUsers, markSteamStopped }
}

describe('useSnapshots', () => {
  beforeEach(() => {
    Object.values(h).forEach((fn) => fn.mockReset())
  })

  describe('加载与打开', () => {
    it('读到列表就写入', async () => {
      h.getSnapshots.mockResolvedValue([SNAP])
      const { api } = setup()

      await api.load('123')

      expect(api.list.value).toHaveLength(1)
      expect(api.loading.value).toBe(false)
    })

    it('game_cfg 与空 ID 清空列表，不问后端', async () => {
      const { api } = setup()
      await api.load('game_cfg')
      await api.load('')
      expect(h.getSnapshots).not.toHaveBeenCalled()
      expect(api.list.value).toEqual([])
    })

    it('读取失败时保留原列表，不清空', async () => {
      h.getSnapshots.mockResolvedValueOnce([SNAP])
      const { api } = setup()
      await api.load('123')

      h.getSnapshots.mockRejectedValueOnce(new Error('boom'))
      await api.load('123')

      expect(api.list.value).toHaveLength(1)
      expect(api.loading.value).toBe(false)
    })

    it('打开面板前会先刷一次列表', async () => {
      h.getSnapshots.mockResolvedValue([SNAP])
      const { api } = setup()

      await api.open('123')

      expect(h.getSnapshots).toHaveBeenCalledWith('123')
      expect(api.modalVisible.value).toBe(true)
    })

    it('没选账号时不打开面板', async () => {
      const { api, showMessage } = setup()
      await api.open('game_cfg')
      expect(showMessage).toHaveBeenCalledWith('请先选择一个 Steam 账号', true)
      expect(api.modalVisible.value).toBe(false)
    })
  })

  describe('新建', () => {
    it('用 trim 过的备注创建，成功后清空备注并重读列表、备份状态与账号列表', async () => {
      h.createSnapshot.mockResolvedValue(SNAP)
      h.getSnapshots.mockResolvedValue([SNAP])
      const { api, showMessage, reloadBackedUpAccounts, reloadUsers, setBusy } = setup()
      api.note.value = '  开黑前  '

      await api.create('123')

      expect(h.createSnapshot).toHaveBeenCalledWith('123', '开黑前')
      expect(api.note.value).toBe('')
      expect(reloadBackedUpAccounts).toHaveBeenCalledTimes(1)
      expect(reloadUsers).toHaveBeenCalledTimes(1)
      expect(showMessage).toHaveBeenCalledWith('已为账号 [123] 创建快照 [snap_1]')
      expect(setBusy).toHaveBeenLastCalledWith(false)
    })

    it('没填备注时传空串', async () => {
      h.createSnapshot.mockResolvedValue(SNAP)
      h.getSnapshots.mockResolvedValue([])
      const { api } = setup()

      await api.create('123')

      expect(h.createSnapshot).toHaveBeenCalledWith('123', '')
    })

    it('没选账号时提示，不调后端', async () => {
      const { api, showMessage } = setup()
      await api.create('game_cfg')
      expect(showMessage).toHaveBeenCalledWith('请先选择要创建快照的账号', true)
      expect(h.createSnapshot).not.toHaveBeenCalled()
    })

    it('失败时报错，备注保留（用户不用重打）', async () => {
      h.createSnapshot.mockRejectedValue(new Error('disk full'))
      const { api, showMessage } = setup()
      api.note.value = '开黑前'

      await api.create('123')

      expect(showMessage).toHaveBeenCalledWith('创建快照失败: disk full', true)
      expect(api.note.value).toBe('开黑前')
    })
  })

  describe('还原', () => {
    it('先弹确认框，不直接调后端', () => {
      const { api, confirm } = setup()
      api.restore('123', SNAP)

      expect(confirm).toHaveBeenCalledTimes(1)
      expect(confirm.mock.calls[0][0]).toMatchObject({ icon: 'restore', confirmText: '确认还原' })
      expect(h.restoreVersion).not.toHaveBeenCalled()
    })

    it('确认后才还原，并刷新快照列表、备份元数据、账号摘要与账号列表', async () => {
      const preRestoreSnap = { ...SNAP, id: 'snap_pre', note: '还原前自动留底' } as SnapshotInfo
      h.restoreVersion.mockResolvedValue(undefined)
      h.getSnapshots.mockResolvedValue([preRestoreSnap, SNAP])
      const { api, confirm, reloadBackedUpAccounts, reloadAccountDetail, reloadUsers, showMessage } = setup()

      api.restore('123', SNAP)
      await confirm.mock.calls[0][0].onConfirm()

      expect(h.restoreVersion).toHaveBeenCalledWith('123', 'snap_1')
      expect(h.getSnapshots).toHaveBeenCalledWith('123')
      expect(api.list.value).toEqual([preRestoreSnap, SNAP])
      expect(reloadBackedUpAccounts).toHaveBeenCalledTimes(1)
      expect(reloadAccountDetail).toHaveBeenCalledWith('123')
      expect(reloadUsers).toHaveBeenCalledTimes(1)
      expect(showMessage).toHaveBeenCalledWith('快照 [snap_1] 已安全恢复至本地账号 [123]！')
    })

    it('还原失败时报错', async () => {
      h.restoreVersion.mockRejectedValue(new Error('corrupt'))
      const { api, confirm, showMessage } = setup()

      api.restore('123', SNAP)
      await confirm.mock.calls[0][0].onConfirm()

      expect(showMessage).toHaveBeenCalledWith('恢复快照失败: corrupt', true)
    })

    it('CS2 正在运行时弹出二次警告确认，取消则中止，确认则还原', async () => {
      h.isCS2Running.mockResolvedValue(true)
      h.restoreVersion.mockResolvedValue(undefined)
      const { api, confirm } = setup()

      api.restore('123', SNAP)
      confirm.mockImplementationOnce((opts) => opts.onCancel?.())
      await confirm.mock.calls[0][0].onConfirm()
      expect(confirm).toHaveBeenCalledTimes(2)
      expect(h.restoreVersion).not.toHaveBeenCalled()

      api.restore('123', SNAP)
      confirm.mockImplementationOnce((opts) => opts.onConfirm?.())
      await confirm.mock.calls[2][0].onConfirm()
      expect(h.restoreVersion).toHaveBeenCalledWith('123', 'snap_1')
    })

    it('isCS2Running 抛错时按 fail-open 继续还原', async () => {
      h.isCS2Running.mockRejectedValue(new Error('probe err'))
      h.restoreVersion.mockResolvedValue(undefined)
      const { api, confirm } = setup()

      api.restore('123', SNAP)
      await confirm.mock.calls[0][0].onConfirm()
      expect(confirm).toHaveBeenCalledTimes(1)
      expect(h.restoreVersion).toHaveBeenCalledWith('123', 'snap_1')
    })

    it('快照还原后若账号开启 Steam 云同步则展示非阻塞提醒，关闭时不提醒', async () => {
      h.isCS2Running.mockResolvedValue(false)
      h.restoreVersion.mockResolvedValueOnce({
        dropped_versions: [],
        selective: false,
        categories: [],
        steam_cloud_status: {
          state: 'active',
          cloud_tracked: true,
          cloud_enabled: true,
          cloud_flag_present: false,
          remote_cache_exists: true,
          tracked_file_count: 2,
          tracked_files: ['cfg/cs2_user_convars_0_slot0.vcfg', 'cfg/cs2_user_keys_0_slot0.vcfg'],
          has_sync_record: true,
          summary: '已开启 Steam 云同步',
          guidance: '请选择「上传本地文件」',
        },
      })
      h.restoreVersion.mockResolvedValueOnce({
        dropped_versions: [],
        selective: false,
        categories: [],
        steam_cloud_status: {
          state: 'disabled',
          cloud_tracked: false,
          cloud_enabled: false,
          cloud_flag_present: true,
          remote_cache_exists: false,
          tracked_file_count: 0,
          tracked_files: [],
          has_sync_record: false,
          summary: '已关闭',
          guidance: '',
        },
      })

      const { api, confirm, showNotice } = setup()
      api.restore('123', SNAP)
      await confirm.mock.calls[0][0].onConfirm()
      expect(showNotice).toHaveBeenCalledWith('Steam 云同步提醒', expect.stringContaining('上传本地文件'))

      showNotice.mockClear()
      api.restore('123', SNAP)
      await confirm.mock.calls[1][0].onConfirm()
      expect(showNotice).not.toHaveBeenCalled()
    })

    it('快照已采集启动项且 Steam 运行中时，提供跳过启动项或关闭 Steam 后完整还原两项选择', async () => {
      const capturedSnap: SnapshotInfo = {
        ...SNAP,
        launch_options: '-freq 240',
        launch_options_captured: true,
      }
      h.isSteamRunning.mockResolvedValue(true)
      h.isCS2Running.mockResolvedValue(false)
      h.restoreVersionSelective.mockResolvedValue({
        dropped_versions: [],
        selective: true,
        categories: ['keys', 'convars', 'video', 'machine', 'other'],
      })
      h.restoreVersion.mockResolvedValue(undefined)
      h.shutdownSteam.mockResolvedValue(undefined)
      const { api, confirm, markSteamStopped } = setup()

      // 1. 选择「跳过启动项，仅还原其余配置」
      api.restore('123', capturedSnap)
      confirm.mockImplementationOnce((opts) => {
        expect(opts.secondaryText).toBe('跳过启动项，仅还原其余配置')
        expect(opts.confirmText).toBe('关闭 Steam 后完整还原')
        opts.onSecondary?.()
      })
      await confirm.mock.calls[0][0].onConfirm()
      expect(h.shutdownSteam).not.toHaveBeenCalled()
      expect(h.restoreVersionSelective).toHaveBeenCalledWith('123', 'snap_1', [
        'keys',
        'convars',
        'video',
        'machine',
        'other',
      ])

      // 2. 选择「关闭 Steam 后完整还原」
      api.restore('123', capturedSnap)
      confirm.mockImplementationOnce((opts) => opts.onConfirm?.())
      await confirm.mock.calls[2][0].onConfirm()
      expect(h.shutdownSteam).toHaveBeenCalledTimes(1)
      expect(markSteamStopped).toHaveBeenCalledTimes(1)
      expect(h.restoreVersion).toHaveBeenCalledWith('123', 'snap_1')
    })
  })

  describe('删除', () => {
    it('先确认，确认后才删并重读列表、备份状态与账号列表', async () => {
      h.deleteSnapshot.mockResolvedValue(undefined)
      h.getSnapshots.mockResolvedValue([])
      const { api, confirm, reloadBackedUpAccounts, reloadUsers, showMessage } = setup()

      api.remove('123', SNAP)
      expect(h.deleteSnapshot).not.toHaveBeenCalled()

      await confirm.mock.calls[0][0].onConfirm()

      expect(h.deleteSnapshot).toHaveBeenCalledWith('123', 'snap_1')
      expect(h.getSnapshots).toHaveBeenCalledWith('123')
      expect(reloadBackedUpAccounts).toHaveBeenCalledTimes(1)
      expect(reloadUsers).toHaveBeenCalledTimes(1)
      expect(showMessage).toHaveBeenCalledWith('快照 [snap_1] 已成功删除')
    })

    it('删除确认框标为危险操作', () => {
      const { api, confirm } = setup()
      api.remove('123', SNAP)
      expect(confirm.mock.calls[0][0]).toMatchObject({ isDanger: true, icon: 'danger' })
    })
  })

  describe('差异比对', () => {
    it('比对成功后开弹窗，日志里报变动数（identical 不算）', async () => {
      h.compareSnapshot.mockResolvedValue([
        { status: 'identical', path: 'a' },
        { status: 'modified', path: 'b' },
        { status: 'added', path: 'c' },
      ])
      const { api, logAction } = setup()

      await api.openDiff('123', SNAP)

      expect(api.diffVisible.value).toBe(true)
      expect(api.diffSnapshotId.value).toBe('snap_1')
      expect(api.diffItems.value).toHaveLength(3)
      expect(logAction).toHaveBeenLastCalledWith('比对完成，发现 2 处配置文件变动')
      expect(api.diffLoading.value).toBe(false)
    })

    it('比对失败时不开弹窗', async () => {
      h.compareSnapshot.mockRejectedValue(new Error('snapshot gone'))
      const { api, showMessage } = setup()

      await api.openDiff('123', SNAP)

      expect(api.diffVisible.value).toBe(false)
      expect(showMessage).toHaveBeenCalledWith('比对失败: snapshot gone', true)
      expect(api.diffLoading.value).toBe(false)
    })
  })

  describe('修改备注与置顶切换', () => {
    it('updateNote 会 trim 备注、原地更新列表并提示成功', async () => {
      h.getSnapshots.mockResolvedValue([SNAP])
      h.updateSnapshotNote.mockResolvedValue({ ...SNAP, note: '新备注' })
      const { api, showMessage } = setup()
      await api.load('123')

      const ok = await api.updateNote('123', 'snap_1', '  新备注  ')

      expect(ok).toBe(true)
      expect(h.updateSnapshotNote).toHaveBeenCalledWith('123', 'snap_1', '新备注')
      expect(api.list.value[0].note).toBe('新备注')
      expect(showMessage).toHaveBeenCalledWith('快照 [snap_1] 备注已更新')
    })

    it('updateNote 失败时返回 false 并报错', async () => {
      h.updateSnapshotNote.mockRejectedValue(new Error('write failed'))
      const { api, showMessage } = setup()

      const ok = await api.updateNote('123', 'snap_1', '备注')

      expect(ok).toBe(false)
      expect(showMessage).toHaveBeenCalledWith('修改快照备注失败: write failed', true)
    })

    it('togglePin 会更新 pinned 状态并按状态提示', async () => {
      h.getSnapshots.mockResolvedValue([SNAP])
      h.toggleSnapshotPin.mockResolvedValueOnce({ ...SNAP, pinned: true })
      h.toggleSnapshotPin.mockResolvedValueOnce({ ...SNAP, pinned: false })
      const { api, showMessage } = setup()
      await api.load('123')

      await api.togglePin('123', SNAP)
      expect(api.list.value[0].pinned).toBe(true)
      expect(showMessage).toHaveBeenLastCalledWith('已置顶快照 [snap_1]（自动清理时跳过）')

      await api.togglePin('123', api.list.value[0])
      expect(api.list.value[0].pinned).toBe(false)
      expect(showMessage).toHaveBeenLastCalledWith('已取消快照 [snap_1] 的置顶')
    })
  })

  describe('任意两快照对比', () => {
    it('comparePair 成功后以双快照模式打开 DiffModal', async () => {
      h.compareSnapshots.mockResolvedValue([
        { status: 'identical', rel_path: 'a' },
        { status: 'modified', rel_path: 'b' },
      ])
      const { api, logAction } = setup()

      await api.comparePair('123', 'snap_1', 'snap_2')

      expect(h.compareSnapshots).toHaveBeenCalledWith('123', 'snap_1', 'snap_2')
      expect(api.diffVisible.value).toBe(true)
      expect(api.diffSnapshotId.value).toBe('snap_1')
      expect(api.diffTargetSnapshotId.value).toBe('snap_2')
      expect(api.diffItems.value).toHaveLength(2)
      expect(logAction).toHaveBeenLastCalledWith('双快照比对完成 [snap_1 vs snap_2]，发现 1 处配置文件变动')
    })

    it('openDiff 会清空 diffTargetSnapshotId 以切回本地对比模式', async () => {
      h.compareSnapshots.mockResolvedValue([])
      h.compareSnapshot.mockResolvedValue([])
      const { api } = setup()

      await api.comparePair('123', 'snap_1', 'snap_2')
      expect(api.diffTargetSnapshotId.value).toBe('snap_2')

      await api.openDiff('123', SNAP)
      expect(api.diffTargetSnapshotId.value).toBe('')
    })

    it('同一快照对比时提示错误且不调后端', async () => {
      const { api, showMessage } = setup()

      await api.comparePair('123', 'snap_1', 'snap_1')

      expect(h.compareSnapshots).not.toHaveBeenCalled()
      expect(showMessage).toHaveBeenCalledWith('请选择两份不同的快照进行对比', true)
    })
  })
})
