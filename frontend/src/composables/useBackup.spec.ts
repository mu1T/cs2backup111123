import { describe, it, expect, vi, beforeEach } from 'vitest'

const h = vi.hoisted(() => ({
  getBackedUpAccounts: vi.fn(),
  getBackedUpLaunchOptions: vi.fn(),
  previewBackupPrune: vi.fn(),
  applyBackupPrune: vi.fn(),
  getRemoteBackups: vi.fn(),
  backupUser: vi.fn(),
  restoreUser: vi.fn(),
  restoreUserSelective: vi.fn(),
  restoreSnapshot: vi.fn(),
  restoreVersionSelective: vi.fn(),
  rollbackUserRestore: vi.fn(),
  rollbackUserRestoreSkipLaunchOptions: vi.fn(),
  getUserRollbackInfo: vi.fn(),
  hasUserRollback: vi.fn(),
  hasGameCFGRollback: vi.fn(),
  isCS2Running: vi.fn(),
  isSteamRunning: vi.fn(),
  shutdownSteam: vi.fn(),
}))

vi.mock('../utils/wails', () => h)

import { useBackup, type UseBackupOptions } from './useBackup'
import type { SnapshotInfo } from '../types'

function setup(extra?: Partial<UseBackupOptions>) {
  const showMessage = vi.fn()
  const showNotice = vi.fn()
  const logAction = vi.fn()
  const setBusy = vi.fn()
  const confirm = vi.fn()
  const reloadSnapshots = vi.fn(async () => undefined)
  const reloadAccountDetail = vi.fn(async () => undefined)
  const reloadUsers = vi.fn(async () => undefined)
  const markSteamStopped = vi.fn()
  const api = useBackup({
    showMessage,
    showNotice,
    logAction,
    setBusy,
    confirm,
    reloadSnapshots,
    reloadAccountDetail,
    reloadUsers,
    markSteamStopped,
    ...extra,
  })
  return { api, showMessage, showNotice, logAction, setBusy, confirm, reloadSnapshots, reloadAccountDetail, reloadUsers, markSteamStopped }
}

describe('useBackup', () => {
  beforeEach(() => {
    Object.values(h).forEach((fn) => fn.mockReset())
  })

  describe('加载备份清单', () => {
    it('同时读本地备份账号与远程备份', async () => {
      h.getBackedUpAccounts.mockResolvedValue(['1', '2'])
      h.getRemoteBackups.mockResolvedValue([{ account_id: 'r1' }])
      const { api } = setup()

      await api.loadBackedUpAccounts()

      expect(api.backedUpAccounts.value).toEqual(['1', '2'])
      expect(api.remoteBackups.value).toHaveLength(1)
    })

    it('本地清单读取失败时保持原值，不清成 undefined', async () => {
      h.getBackedUpAccounts.mockResolvedValueOnce(['1'])
      h.getRemoteBackups.mockResolvedValue([])
      const { api } = setup()
      await api.loadBackedUpAccounts()

      h.getBackedUpAccounts.mockRejectedValueOnce(new Error('boom'))
      await api.loadBackedUpAccounts()

      expect(api.backedUpAccounts.value).toEqual(['1'])
    })

    it('远程备份读取失败时退回空数组', async () => {
      h.getBackedUpAccounts.mockResolvedValue([])
      h.getRemoteBackups.mockRejectedValue(new Error('boom'))
      const { api } = setup()

      await api.loadBackedUpAccounts()

      expect(api.remoteBackups.value).toEqual([])
    })
  })

  describe('撤销状态', () => {
    it('选了真实账号时查两条；选了 game_cfg 只查通用 CFG', async () => {
      h.hasUserRollback.mockResolvedValue(true)
      h.hasGameCFGRollback.mockResolvedValue(false)
      const { api } = setup()

      await api.checkRollbackStatus('123')
      expect(api.canRollbackUser.value).toBe(true)
      expect(api.canRollbackGameCFG.value).toBe(false)

      h.hasUserRollback.mockClear()
      await api.checkRollbackStatus('game_cfg')
      expect(h.hasUserRollback).not.toHaveBeenCalled()
      expect(api.canRollbackUser.value).toBe(false)
    })

    it('查询失败时置为 false，不把按钮留在可点状态', async () => {
      h.hasUserRollback.mockResolvedValueOnce(true)
      h.hasGameCFGRollback.mockResolvedValueOnce(true)
      const { api } = setup()
      await api.checkRollbackStatus('123')

      h.hasUserRollback.mockRejectedValueOnce(new Error('boom'))
      h.hasGameCFGRollback.mockRejectedValueOnce(new Error('boom'))
      await api.checkRollbackStatus('123')

      expect(api.canRollbackUser.value).toBe(false)
      expect(api.canRollbackGameCFG.value).toBe(false)
    })
  })

  describe('备份', () => {
    it('成功后重读备份清单、快照与账号列表，并提示', async () => {
      h.backupUser.mockResolvedValue(undefined)
      h.getBackedUpAccounts.mockResolvedValue(['123'])
      h.getRemoteBackups.mockResolvedValue([])
      const { api, showMessage, reloadSnapshots, reloadUsers, setBusy } = setup()

      await api.backup('123')

      expect(h.backupUser).toHaveBeenCalledWith('123')
      expect(api.backedUpAccounts.value).toEqual(['123'])
      expect(reloadSnapshots).toHaveBeenCalledWith('123')
      expect(reloadUsers).toHaveBeenCalledTimes(1)
      expect(showMessage).toHaveBeenCalledWith('账号 [123] 备份完成！')
      expect(setBusy).toHaveBeenLastCalledWith(false)
    })

    it('没选账号时提示，不调后端', async () => {
      const { api, showMessage } = setup()
      await api.backup('game_cfg')
      expect(showMessage).toHaveBeenCalledWith('请先选择要备份的账号', true)
      expect(h.backupUser).not.toHaveBeenCalled()
    })

    it('失败时报错文案带原因', async () => {
      h.backupUser.mockRejectedValue(new Error('disk full'))
      const { api, showMessage } = setup()

      await api.backup('123')

      expect(showMessage).toHaveBeenCalledWith('备份用户失败: disk full', true)
    })
  })

  describe('还原', () => {
    it('没选账号时不开还原弹窗', () => {
      const { api, showMessage } = setup()
      api.openRestoreSource('game_cfg')
      expect(showMessage).toHaveBeenCalledWith('请先选择要恢复的目标账号', true)
      expect(api.restoreSourceModalVisible.value).toBe(false)
    })

    it('选了账号才开弹窗，并主动刷新备份清单与启动项预览元数据', async () => {
      h.getBackedUpAccounts.mockResolvedValue(['123'])
      h.getBackedUpLaunchOptions.mockResolvedValue([
        { account_id: '123', launch_options: '-freq 240', launch_options_captured: true },
      ])
      h.getRemoteBackups.mockResolvedValue([])
      const { api } = setup()
      api.openRestoreSource('123')
      expect(api.restoreSourceModalVisible.value).toBe(true)
      await vi.waitFor(() => {
        expect(api.backupLaunchOptions.value['123']?.launch_options).toBe('-freq 240')
      })
      expect(h.getBackedUpAccounts).toHaveBeenCalledTimes(1)
      expect(h.getBackedUpLaunchOptions).toHaveBeenCalledTimes(1)
    })

    it('旧版未采集启动项备份选满 5 类还原时，按后端 selective=false 报告完整还原而非选择性还原', async () => {
      const fiveFileCategories = ['keys', 'convars', 'video', 'machine', 'other']
      h.isCS2Running.mockResolvedValue(false)
      h.restoreUserSelective.mockResolvedValue({
        dropped_versions: [],
        selective: false,
        categories: fiveFileCategories,
      })
      h.restoreVersionSelective.mockResolvedValue({
        dropped_versions: [],
        selective: false,
        categories: fiveFileCategories,
      })
      h.getBackedUpAccounts.mockResolvedValue(['123', '456'])
      h.getBackedUpLaunchOptions.mockResolvedValue([])
      h.getRemoteBackups.mockResolvedValue([])
      h.hasUserRollback.mockResolvedValue(true)
      h.hasGameCFGRollback.mockResolvedValue(false)
      const { api, showMessage } = setup()

      await api.confirmRestore('123', { type: 'self', sourceId: '123', categories: fiveFileCategories })
      expect(showMessage).toHaveBeenLastCalledWith('账号 [123] 配置已还原，原配置已留底备份。')

      await api.confirmRestore('123', { type: 'other', sourceId: '456', categories: fiveFileCategories })
      expect(showMessage).toHaveBeenLastCalledWith('已成功将账号 [456] 的配置克隆还原至账号 [123]！')

      await api.confirmRestore('123', { type: 'snapshot', sourceId: 'snap1', categories: fiveFileCategories })
      expect(showMessage).toHaveBeenLastCalledWith('快照 [snap1] 已成功还原至账号 [123]！')
    })

    it('confirmRestore 与 rollbackUser 成功后都会刷新 backupLaunchOptions 避免预览过期', async () => {
      h.isCS2Running.mockResolvedValue(false)
      h.restoreUser.mockResolvedValue({ dropped_versions: [], selective: false, categories: [] })
      h.rollbackUserRestore.mockResolvedValue(undefined)
      h.getUserRollbackInfo.mockResolvedValue({ has_rollback: true, has_files_rollback: true, has_launch_options: false, previous_launch_options: '' })
      h.hasUserRollback.mockResolvedValue(true)
      h.hasGameCFGRollback.mockResolvedValue(false)
      h.getBackedUpAccounts.mockResolvedValue(['123'])
      h.getRemoteBackups.mockResolvedValue([])
      h.getBackedUpLaunchOptions
        .mockResolvedValueOnce([
          { account_id: '123', launch_options: '-after-restore', launch_options_captured: true },
        ])
        .mockResolvedValueOnce([
          { account_id: '123', launch_options: '-after-rollback', launch_options_captured: true },
        ])

      const { api, confirm } = setup()

      await api.confirmRestore('123', { type: 'self', sourceId: '123' })
      expect(api.backupLaunchOptions.value['123']?.launch_options).toBe('-after-restore')

      api.rollbackUser('123')
      await confirm.mock.calls[0][0].onConfirm()
      expect(api.backupLaunchOptions.value['123']?.launch_options).toBe('-after-rollback')
    })

    it('来源是快照时调 restoreSnapshot', async () => {
      h.restoreSnapshot.mockResolvedValue(undefined)
      h.hasUserRollback.mockResolvedValue(true)
      h.hasGameCFGRollback.mockResolvedValue(false)
      const { api, reloadAccountDetail } = setup()

      await api.confirmRestore('123', { type: 'snapshot', sourceId: 'snap1' })

      expect(h.restoreSnapshot).toHaveBeenCalledWith('123', 'snap1')
      expect(reloadAccountDetail).toHaveBeenCalledWith('123')
      expect(api.restoreSourceModalVisible.value).toBe(false)
    })

    it('来源是其它账号时 RestoreUser(目标, 来源) 顺序不能反', async () => {
      h.restoreUser.mockResolvedValue(undefined)
      h.hasUserRollback.mockResolvedValue(true)
      h.hasGameCFGRollback.mockResolvedValue(false)
      const { api } = setup()

      await api.confirmRestore('target', { type: 'other', sourceId: 'source' })

      expect(h.restoreUser).toHaveBeenCalledWith('target', 'source')
    })

    it('来源是自己时目标与来源都是自己', async () => {
      h.restoreUser.mockResolvedValue(undefined)
      h.hasUserRollback.mockResolvedValue(true)
      h.hasGameCFGRollback.mockResolvedValue(false)
      const { api } = setup()

      await api.confirmRestore('123', { type: 'self', sourceId: '123' })

      expect(h.restoreUser).toHaveBeenCalledWith('123', '123')
    })

    it('选择性还原快照时调 restoreVersionSelective 并提示选择性还原', async () => {
      h.restoreVersionSelective.mockResolvedValue({
        dropped_versions: [],
        selective: true,
        categories: ['keys', 'convars'],
      })
      h.hasUserRollback.mockResolvedValue(true)
      h.hasGameCFGRollback.mockResolvedValue(false)
      const { api, showMessage, reloadSnapshots, reloadAccountDetail } = setup()

      await api.confirmRestore('123', {
        type: 'snapshot',
        sourceId: 'snap1',
        categories: ['keys', 'convars'],
      })

      expect(h.restoreVersionSelective).toHaveBeenCalledWith('123', 'snap1', ['keys', 'convars'])
      expect(h.restoreSnapshot).not.toHaveBeenCalled()
      expect(reloadSnapshots).toHaveBeenCalledWith('123')
      expect(reloadAccountDetail).toHaveBeenCalledWith('123')
      expect(showMessage).toHaveBeenCalledWith(expect.stringContaining('选择性还原'))
    })

    it('选择性跨号还原时调 restoreUserSelective', async () => {
      h.restoreUserSelective.mockResolvedValue(undefined)
      h.hasUserRollback.mockResolvedValue(true)
      h.hasGameCFGRollback.mockResolvedValue(false)
      const { api, showMessage } = setup()

      await api.confirmRestore('target', {
        type: 'other',
        sourceId: 'source',
        categories: ['keys', 'convars', 'machine', 'other'],
      })

      expect(h.restoreUserSelective).toHaveBeenCalledWith('target', 'source', [
        'keys',
        'convars',
        'machine',
        'other',
      ])
      expect(h.restoreUser).not.toHaveBeenCalled()
      expect(showMessage).toHaveBeenCalledWith(expect.stringContaining('选择性还原'))
    })

    it('还原失败时报错，弹窗已经关了（避免用户以为没点上）', async () => {
      h.restoreSnapshot.mockRejectedValue(new Error('archive corrupt'))
      const { api, showMessage } = setup()

      await api.confirmRestore('123', { type: 'snapshot', sourceId: 'snap1' })

      expect(showMessage).toHaveBeenCalledWith('还原配置失败: archive corrupt', true)
      expect(api.restoreSourceModalVisible.value).toBe(false)
    })

    it('CS2 正在运行时 confirmRestore 弹出警告确认，取消则中止还原', async () => {
      h.isCS2Running.mockResolvedValue(true)
      const { api, confirm } = setup()
      confirm.mockImplementation((opts) => opts.onCancel?.())

      await api.confirmRestore('123', { type: 'snapshot', sourceId: 'snap1' })

      expect(confirm).toHaveBeenCalledTimes(1)
      expect(confirm.mock.calls[0][0].icon).toBe('warning')
      expect(h.restoreSnapshot).not.toHaveBeenCalled()
    })

    it('CS2 正在运行时 confirmRestore 确认后继续执行还原', async () => {
      h.isCS2Running.mockResolvedValue(true)
      h.restoreSnapshot.mockResolvedValue(undefined)
      h.hasUserRollback.mockResolvedValue(true)
      h.hasGameCFGRollback.mockResolvedValue(false)
      const { api, confirm } = setup()
      confirm.mockImplementation((opts) => opts.onConfirm?.())

      await api.confirmRestore('123', { type: 'snapshot', sourceId: 'snap1' })

      expect(confirm).toHaveBeenCalledTimes(1)
      expect(h.restoreSnapshot).toHaveBeenCalledWith('123', 'snap1')
    })

    it('isCS2Running 抛错时 confirmRestore 按 fail-open 继续执行', async () => {
      h.isCS2Running.mockRejectedValue(new Error('probe failed'))
      h.restoreSnapshot.mockResolvedValue(undefined)
      h.hasUserRollback.mockResolvedValue(false)
      h.hasGameCFGRollback.mockResolvedValue(false)
      const { api, confirm } = setup()

      await api.confirmRestore('123', { type: 'snapshot', sourceId: 'snap1' })

      expect(confirm).not.toHaveBeenCalled()
      expect(h.restoreSnapshot).toHaveBeenCalledWith('123', 'snap1')
    })

    it('云同步开启账号还原后展示非阻塞提醒（不增加还原前弹窗）', async () => {
      const activeCloud = {
        state: 'active',
        cloud_tracked: true,
        cloud_enabled: true,
        cloud_flag_present: false,
        remote_cache_exists: true,
        tracked_file_count: 2,
        tracked_files: ['cfg/cs2_user_convars_0_slot0.vcfg', 'cfg/cs2_user_keys_0_slot0.vcfg'],
        has_sync_record: true,
        summary: '已开启 Steam 云同步，正在同步 2 个 CS2 配置文件',
        guidance: '请选择「上传本地文件」',
      }
      h.isCS2Running.mockResolvedValue(false)
      h.restoreUser.mockResolvedValue({ dropped_versions: [], selective: false, categories: [], steam_cloud_status: activeCloud })
      h.restoreUserSelective.mockResolvedValue({ dropped_versions: [], selective: true, categories: ['keys'], steam_cloud_status: activeCloud })
      h.restoreSnapshot.mockResolvedValue({ dropped_versions: [], selective: false, categories: [], steam_cloud_status: activeCloud })
      h.restoreVersionSelective.mockResolvedValue({ dropped_versions: [], selective: true, categories: ['keys'], steam_cloud_status: activeCloud })
      h.hasUserRollback.mockResolvedValue(true)
      h.hasGameCFGRollback.mockResolvedValue(false)

      const { api, showNotice, confirm } = setup()

      await api.confirmRestore('123', { type: 'self', sourceId: '123' })
      expect(confirm).not.toHaveBeenCalled()
      expect(showNotice).toHaveBeenCalledWith('Steam 云同步提醒', expect.stringContaining('上传本地文件'))

      showNotice.mockClear()
      await api.confirmRestore('123', { type: 'other', sourceId: '456', categories: ['keys'] })
      expect(showNotice).toHaveBeenCalledWith('Steam 云同步提醒', expect.stringContaining('上传本地文件'))

      showNotice.mockClear()
      await api.confirmRestore('123', { type: 'snapshot', sourceId: 'snap1' })
      expect(showNotice).toHaveBeenCalledWith('Steam 云同步提醒', expect.stringContaining('上传本地文件'))

      showNotice.mockClear()
      await api.confirmRestore('123', { type: 'snapshot', sourceId: 'snap1', categories: ['keys'] })
      expect(showNotice).toHaveBeenCalledWith('Steam 云同步提醒', expect.stringContaining('上传本地文件'))
    })

    it('云同步已关闭或未检测到记录时不弹云冲突提醒', async () => {
      h.isCS2Running.mockResolvedValue(false)
      h.restoreUser.mockResolvedValue({
        dropped_versions: [],
        selective: false,
        categories: [],
        steam_cloud_status: {
          state: 'disabled',
          cloud_tracked: false,
          cloud_enabled: false,
          cloud_flag_present: true,
          remote_cache_exists: true,
          tracked_file_count: 1,
          tracked_files: ['cfg/cs2_user_keys_0_slot0.vcfg'],
          has_sync_record: true,
          summary: '已关闭',
          guidance: '无冲突',
        },
      })
      h.restoreSnapshot.mockResolvedValue({
        dropped_versions: [],
        selective: false,
        categories: [],
        steam_cloud_status: {
          state: 'not_tracked',
          cloud_tracked: false,
          cloud_enabled: false,
          cloud_flag_present: false,
          remote_cache_exists: false,
          tracked_file_count: 0,
          tracked_files: [],
          has_sync_record: false,
          summary: '未检测到',
          guidance: '',
        },
      })
      h.hasUserRollback.mockResolvedValue(false)
      h.hasGameCFGRollback.mockResolvedValue(false)

      const { api, showNotice } = setup()
      await api.confirmRestore('123', { type: 'self', sourceId: '123' })
      await api.confirmRestore('123', { type: 'snapshot', sourceId: 'snap1' })
      expect(showNotice).not.toHaveBeenCalled()
    })
  })

  describe('撤销还原', () => {
    it('先弹确认框，不直接调后端', () => {
      const { api, confirm } = setup()
      api.rollbackUser('123')

      expect(confirm).toHaveBeenCalledTimes(1)
      expect(confirm.mock.calls[0][0]).toMatchObject({ isDanger: true, icon: 'restore' })
      expect(h.rollbackUserRestore).not.toHaveBeenCalled()
    })

    it('确认后才调后端，并重查撤销状态与账号摘要', async () => {
      h.rollbackUserRestore.mockResolvedValue(undefined)
      h.hasUserRollback.mockResolvedValue(false)
      h.hasGameCFGRollback.mockResolvedValue(false)
      const { api, confirm, reloadAccountDetail, showMessage } = setup()

      api.rollbackUser('123')
      await confirm.mock.calls[0][0].onConfirm()

      expect(h.rollbackUserRestore).toHaveBeenCalledWith('123')
      expect(reloadAccountDetail).toHaveBeenCalledWith('123')
      expect(showMessage).toHaveBeenCalledWith('账号 [123] 已恢复到还原前的配置！')
      expect(api.canRollbackUser.value).toBe(false)
    })

    it('CS2 正在运行时 rollbackUser 二次确认取消则中止回退，确认则执行', async () => {
      h.isCS2Running.mockResolvedValue(true)
      h.rollbackUserRestore.mockResolvedValue(undefined)
      h.hasUserRollback.mockResolvedValue(false)
      h.hasGameCFGRollback.mockResolvedValue(false)
      const { api, confirm } = setup()

      // 第一次：用户取消 CS2 警告
      api.rollbackUser('123')
      confirm.mockImplementationOnce((opts) => opts.onCancel?.())
      await confirm.mock.calls[0][0].onConfirm()
      expect(confirm).toHaveBeenCalledTimes(2)
      expect(h.rollbackUserRestore).not.toHaveBeenCalled()

      // 第二次：用户确认继续
      api.rollbackUser('123')
      confirm.mockImplementationOnce((opts) => opts.onConfirm?.())
      await confirm.mock.calls[2][0].onConfirm()
      expect(h.rollbackUserRestore).toHaveBeenCalledWith('123')
    })

    it('撤销失败时报错', async () => {
      h.rollbackUserRestore.mockRejectedValue(new Error('no backup'))
      const { api, confirm, showMessage } = setup()

      api.rollbackUser('123')
      await confirm.mock.calls[0][0].onConfirm()

      expect(showMessage).toHaveBeenCalledWith('撤销还原失败: no backup', true)
    })

    it('没选账号时什么都不做', () => {
      const { api, confirm } = setup()
      api.rollbackUser('game_cfg')
      expect(confirm).not.toHaveBeenCalled()
    })
  })
})

describe('useBackup 存量收敛', () => {
  beforeEach(() => {
    Object.values(h).forEach((fn) => fn.mockReset())
  })

  it('没超限时不弹任何东西', async () => {
    h.previewBackupPrune.mockResolvedValue([])
    const { api, confirm } = setup()

    await api.offerPrune('123', 10)

    expect(confirm).not.toHaveBeenCalled()
    expect(h.applyBackupPrune).not.toHaveBeenCalled()
  })

  it('超限时弹确认，文案里有保留数、删除数、以及会删哪些', async () => {
    h.previewBackupPrune.mockResolvedValue(['v1', 'v2', 'v3'])
    const { api, confirm } = setup()

    await api.offerPrune('123', 10)

    expect(confirm).toHaveBeenCalledTimes(1)
    const opts = confirm.mock.calls[0][0]
    expect(opts.message).toContain('13')  // 3 + 10
    expect(opts.message).toContain('10')
    expect(opts.detail).toContain('v1')
    expect(opts.isDanger).toBe(true)
  })

  it('确认后才真删，并重读备份清单与账号列表', async () => {
    h.previewBackupPrune.mockResolvedValue(['v1', 'v2'])
    h.applyBackupPrune.mockResolvedValue(['v1', 'v2'])
    h.getBackedUpAccounts.mockResolvedValue([])
    h.getRemoteBackups.mockResolvedValue([])
    const { api, confirm, showMessage, reloadUsers } = setup()

    await api.offerPrune('123', 10)
    await confirm.mock.calls[0][0].onConfirm()

    expect(h.applyBackupPrune).toHaveBeenCalledWith('123')
    expect(reloadUsers).toHaveBeenCalledTimes(1)
    expect(showMessage).toHaveBeenCalledWith('已清理 2 个旧版本')
  })

  it('同一个账号在一个会话里只问一次（点了取消就不再烦）', async () => {
    h.previewBackupPrune.mockResolvedValue(['v1'])
    const { api, confirm } = setup()

    await api.offerPrune('123', 10)
    await api.offerPrune('123', 10)

    expect(confirm).toHaveBeenCalledTimes(1)
  })

  it('game_cfg 和上限 0 都不检查', async () => {
    const { api, confirm } = setup()
    await api.offerPrune('game_cfg', 10)
    await api.offerPrune('123', 0)
    expect(h.previewBackupPrune).not.toHaveBeenCalled()
    expect(confirm).not.toHaveBeenCalled()
  })

  it('预览接口报错时静默返回，不打断用户', async () => {
    h.previewBackupPrune.mockRejectedValue(new Error('boom'))
    const { api, confirm } = setup()
    await expect(api.offerPrune('123', 10)).resolves.toBeUndefined()
    expect(confirm).not.toHaveBeenCalled()
  })
})

describe('useBackup 启动项还原与撤销 Steam 运行保护', () => {
  beforeEach(() => {
    Object.values(h).forEach((fn) => fn.mockReset())
  })

  it('勾选启动项且 Steam 运行中时，选择「跳过启动项，仅还原其余配置」不关 Steam 且移除 launch_options', async () => {
    h.isSteamRunning.mockResolvedValue(true)
    h.isCS2Running.mockResolvedValue(false)
    h.restoreVersionSelective.mockResolvedValue({
      dropped_versions: [],
      selective: true,
      categories: ['keys', 'convars', 'video', 'machine', 'other'],
      launch_options_restored: false,
      launch_options_skipped: true,
    })
    h.hasUserRollback.mockResolvedValue(true)
    h.hasGameCFGRollback.mockResolvedValue(false)
    const { api, confirm, showMessage } = setup()

    confirm.mockImplementationOnce((opts) => {
      expect(opts.secondaryText).toBe('跳过启动项，仅还原其余配置')
      expect(opts.confirmText).toBe('关闭 Steam 后完整还原')
      opts.onSecondary?.()
    })

    await api.confirmRestore('123', {
      type: 'snapshot',
      sourceId: 'snap1',
      categories: ['keys', 'convars', 'video', 'machine', 'other', 'launch_options'],
    })

    expect(h.shutdownSteam).not.toHaveBeenCalled()
    expect(h.restoreVersionSelective).toHaveBeenCalledWith('123', 'snap1', [
      'keys',
      'convars',
      'video',
      'machine',
      'other',
    ])
    expect(showMessage).toHaveBeenCalledWith(expect.stringContaining('已跳过启动项'))
  })

  it('勾选启动项且 Steam 运行中时，选择「关闭 Steam 后完整还原」先关 Steam 再完整还原', async () => {
    h.isSteamRunning.mockResolvedValue(true)
    h.isCS2Running.mockResolvedValue(false)
    h.shutdownSteam.mockResolvedValue(undefined)
    h.restoreVersionSelective.mockResolvedValue({
      dropped_versions: [],
      selective: false,
      categories: ['keys', 'convars', 'video', 'machine', 'other', 'launch_options'],
      launch_options_restored: true,
    })
    h.hasUserRollback.mockResolvedValue(true)
    h.hasGameCFGRollback.mockResolvedValue(false)
    const { api, confirm, markSteamStopped } = setup()

    confirm.mockImplementationOnce((opts) => opts.onConfirm?.())

    await api.confirmRestore('123', {
      type: 'snapshot',
      sourceId: 'snap1',
      categories: ['keys', 'convars', 'video', 'machine', 'other', 'launch_options'],
    })

    expect(h.shutdownSteam).toHaveBeenCalledTimes(1)
    expect(markSteamStopped).toHaveBeenCalledTimes(1)
    expect(h.restoreVersionSelective).toHaveBeenCalledWith('123', 'snap1', [
      'keys',
      'convars',
      'video',
      'machine',
      'other',
      'launch_options',
    ])
  })

  it('勾选启动项且 Steam 与 CS2 同时运行，选择「关闭 Steam 后完整还原」被 CS2 硬阻断', async () => {
    h.isSteamRunning.mockResolvedValue(true)
    h.isCS2Running.mockResolvedValue(true)
    const { api, confirm, showMessage } = setup()

    confirm.mockImplementationOnce((opts) => opts.onConfirm?.())

    await api.confirmRestore('123', {
      type: 'snapshot',
      sourceId: 'snap1',
      categories: ['keys', 'launch_options'],
    })

    expect(h.shutdownSteam).not.toHaveBeenCalled()
    expect(h.restoreVersionSelective).not.toHaveBeenCalled()
    expect(showMessage).toHaveBeenCalledWith(expect.stringContaining('CS2 正在运行'), true)
  })

  it('撤销还原涉及启动项且 Steam 运行中时，支持跳过启动项或关闭 Steam 后完整撤销', async () => {
    h.getUserRollbackInfo.mockResolvedValue({
      has_rollback: true,
      has_files_rollback: true,
      has_launch_options: true,
      previous_launch_options: '-novid',
    })
    h.isSteamRunning.mockResolvedValue(true)
    h.isCS2Running.mockResolvedValue(false)
    h.rollbackUserRestoreSkipLaunchOptions.mockResolvedValue(undefined)
    h.rollbackUserRestore.mockResolvedValue(undefined)
    h.shutdownSteam.mockResolvedValue(undefined)
    h.hasUserRollback.mockResolvedValue(false)
    h.hasGameCFGRollback.mockResolvedValue(false)
    const { api, confirm, markSteamStopped } = setup()

    // 1. 选择跳过启动项，仅撤销其余配置
    api.rollbackUser('123')
    confirm.mockImplementationOnce((opts) => {
      expect(opts.secondaryText).toContain('跳过启动项')
      expect(opts.confirmText).toContain('关闭 Steam')
      opts.onSecondary?.()
    })
    await confirm.mock.calls[0][0].onConfirm()
    expect(h.shutdownSteam).not.toHaveBeenCalled()
    expect(h.rollbackUserRestoreSkipLaunchOptions).toHaveBeenCalledWith('123')
    expect(h.rollbackUserRestore).not.toHaveBeenCalled()

    // 2. 选择关闭 Steam 后完整撤销
    api.rollbackUser('123')
    confirm.mockImplementationOnce((opts) => opts.onConfirm?.())
    await confirm.mock.calls[2][0].onConfirm()
    expect(h.shutdownSteam).toHaveBeenCalledTimes(1)
    expect(markSteamStopped).toHaveBeenCalledTimes(1)
    expect(h.rollbackUserRestore).toHaveBeenCalledWith('123')
  })

  it('省略 categories 还原已采集启动项的快照时，Steam 运行中保护不能被绕过（ADR-0017）', async () => {
    const capturedSnap = {
      id: 'snap_lo',
      account_id: '123',
      created_at: '',
      note: 'with-lo',
      total_files: 2,
      total_bytes: 100,
      file_hashes: {},
      launch_options: '-freq 240',
      launch_options_captured: true,
    } as SnapshotInfo

    h.isSteamRunning.mockResolvedValue(true)
    h.isCS2Running.mockResolvedValue(false)
    h.restoreVersionSelective.mockResolvedValue({
      dropped_versions: [],
      selective: true,
      categories: ['keys', 'convars', 'video', 'machine', 'other'],
    })
    h.restoreSnapshot.mockResolvedValue({
      dropped_versions: [],
      selective: false,
      categories: ['keys', 'convars', 'video', 'machine', 'other', 'launch_options'],
    })
    h.shutdownSteam.mockResolvedValue(undefined)
    h.hasUserRollback.mockResolvedValue(true)
    h.hasGameCFGRollback.mockResolvedValue(false)

    const { api, confirm, markSteamStopped } = setup({
      getSnapshots: () => [capturedSnap],
    })

    // 1. 选择「跳过启动项，仅还原其余配置」
    confirm.mockImplementationOnce((opts) => {
      expect(opts.secondaryText).toBe('跳过启动项，仅还原其余配置')
      opts.onSecondary?.()
    })
    await api.confirmRestore('123', { type: 'snapshot', sourceId: 'snap_lo' })
    expect(h.shutdownSteam).not.toHaveBeenCalled()
    expect(h.restoreSnapshot).not.toHaveBeenCalled()
    expect(h.restoreVersionSelective).toHaveBeenCalledWith('123', 'snap_lo', [
      'keys',
      'convars',
      'video',
      'machine',
      'other',
    ])

    // 2. 选择「关闭 Steam 后完整还原」
    confirm.mockImplementationOnce((opts) => opts.onConfirm?.())
    await api.confirmRestore('123', { type: 'snapshot', sourceId: 'snap_lo' })
    expect(h.shutdownSteam).toHaveBeenCalledTimes(1)
    expect(markSteamStopped).toHaveBeenCalledTimes(1)
    expect(h.restoreSnapshot).toHaveBeenCalledWith('123', 'snap_lo')
  })
})
