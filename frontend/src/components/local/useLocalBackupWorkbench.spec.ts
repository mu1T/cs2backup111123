import { describe, it, expect, vi, beforeEach } from 'vitest'
import { defineComponent, h as renderH, reactive } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import type { SnapshotInfo, UserCardInfo } from '../../types'

type EventHandler = (...args: any[]) => void

const mocks = vi.hoisted(() => {
  const eventHandlers = new Map<string, EventHandler[]>()
  return {
    eventHandlers,
    getUsers: vi.fn<() => Promise<UserCardInfo[]>>(),
    backupUser: vi.fn<(accountID: string) => Promise<void>>(),
    createSnapshot: vi.fn<(accountID: string, note: string) => Promise<SnapshotInfo>>(),
    deleteSnapshot: vi.fn<(accountID: string, snapshotID: string) => Promise<void>>(),
    applySceneProfile: vi.fn(),
    getBackedUpAccounts: vi.fn<() => Promise<string[]>>(),
    getSnapshots: vi.fn<(accountID: string) => Promise<SnapshotInfo[]>>(),
    onWailsEvent: vi.fn((event: string, cb: EventHandler) => {
      const list = eventHandlers.get(event) || []
      list.push(cb)
      eventHandlers.set(event, list)
      return () => {
        const cur = eventHandlers.get(event) || []
        eventHandlers.set(
          event,
          cur.filter((fn) => fn !== cb)
        )
      }
    }),
    subscribeToUserUpdates: vi.fn(() => () => undefined),
  }
})

vi.mock('../../utils/wails', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../utils/wails')>()
  return {
    ...actual,
    getUsers: mocks.getUsers,
    backupUser: mocks.backupUser,
    createSnapshot: mocks.createSnapshot,
    deleteSnapshot: mocks.deleteSnapshot,
    applySceneProfile: mocks.applySceneProfile,
    getBackedUpAccounts: mocks.getBackedUpAccounts,
    getSnapshots: mocks.getSnapshots,
    onWailsEvent: mocks.onWailsEvent,
    subscribeToUserUpdates: mocks.subscribeToUserUpdates,
    isCS2Running: vi.fn(async () => false),
    isSteamRunning: vi.fn(async () => false),
  }
})

import { useLocalBackupWorkbench, type LocalBackupWorkbenchProps } from './useLocalBackupWorkbench'

function makeUser(over: Partial<UserCardInfo> = {}): UserCardInfo {
  return {
    account_id: '1001',
    steam64: '76561198000001001',
    username: 'Alpha',
    account_name: 'alpha',
    remember_password: true,
    is_recent: true,
    avatar_url: '',
    notes: '本地备注',
    tags: ['大号'],
    last_backup_at: '',
    snapshot_count: 0,
    ...over,
  }
}

function mountWorkbench(initialProps: LocalBackupWorkbenchProps = {}) {
  const reactiveProps = reactive<LocalBackupWorkbenchProps>({
    backupSyncSeq: 0,
    ...initialProps,
  })
  const logAction = vi.fn()
  const openSettings = vi.fn()
  const selectAccount = vi.fn()

  let api!: ReturnType<typeof useLocalBackupWorkbench>
  const Host = defineComponent({
    setup() {
      api = useLocalBackupWorkbench({
        props: reactiveProps,
        logAction,
        openSettings,
        selectAccount,
      })
      return () => renderH('div')
    },
  })

  const wrapper = mount(Host)
  return { wrapper, api, props: reactiveProps, logAction, openSettings, selectAccount }
}

describe('useLocalBackupWorkbench 账号备份状态即时刷新与不可变标签更新', () => {
  beforeEach(() => {
    mocks.eventHandlers.clear()
    mocks.getUsers.mockReset()
    mocks.backupUser.mockReset()
    mocks.createSnapshot.mockReset()
    mocks.deleteSnapshot.mockReset()
    mocks.applySceneProfile.mockReset()
    mocks.getBackedUpAccounts.mockReset()
    mocks.getSnapshots.mockReset()
    mocks.onWailsEvent.mockClear()
    mocks.subscribeToUserUpdates.mockClear()

    mocks.getBackedUpAccounts.mockResolvedValue([])
    mocks.getSnapshots.mockResolvedValue([])
  })

  it('手动备份后静默刷新 users，立即更新 last_backup_at 与 snapshot_count 且保持选中与备注', async () => {
    const u1 = makeUser({ account_id: '1001', last_backup_at: '', snapshot_count: 0 })
    const u2 = makeUser({ account_id: '1002', username: 'Beta', is_recent: false, notes: '小号备注' })
    const nowIso = new Date().toISOString()

    mocks.getUsers
      .mockResolvedValueOnce([u1, u2])
      .mockResolvedValueOnce([
        u1,
        makeUser({
          account_id: '1002',
          username: 'Beta',
          is_recent: false,
          notes: '',
          last_backup_at: nowIso,
          snapshot_count: 1,
        }),
      ])
    mocks.backupUser.mockResolvedValue(undefined)
    mocks.getBackedUpAccounts.mockResolvedValue(['1002'])

    const { wrapper, api } = mountWorkbench()
    await flushPromises()

    await api.selectUser(u2)
    expect(api.selectedAccountId.value).toBe('1002')
    expect(api.selectedUser.value?.last_backup_at).toBe('')

    await api.handleBackupSelectedUser()
    await flushPromises()

    expect(mocks.backupUser).toHaveBeenCalledWith('1002')
    expect(api.selectedAccountId.value).toBe('1002')
    expect(api.selectedUser.value?.last_backup_at).toBe(nowIso)
    expect(api.selectedUser.value?.snapshot_count).toBe(1)
    expect(api.selectedUser.value?.notes).toBe('小号备注')

    wrapper.unmount()
  })

  it('新建与删除快照后均静默刷新 users 的 last_backup_at 与 snapshot_count', async () => {
    const ts1 = new Date().toISOString()
    const snap = {
      id: 'snap_new',
      account_id: '1001',
      created_at: ts1,
      note: '赛前',
      total_files: 2,
      total_bytes: 128,
      file_hashes: {},
    } as SnapshotInfo

    mocks.getUsers
      .mockResolvedValueOnce([makeUser({ last_backup_at: '', snapshot_count: 0 })])
      .mockResolvedValueOnce([makeUser({ last_backup_at: ts1, snapshot_count: 1 })])
      .mockResolvedValueOnce([makeUser({ last_backup_at: '', snapshot_count: 0 })])
    mocks.createSnapshot.mockResolvedValue(snap)
    mocks.deleteSnapshot.mockResolvedValue(undefined)
    mocks.getSnapshots.mockResolvedValue([snap])

    const { wrapper, api } = mountWorkbench()
    await flushPromises()

    await api.handleCreateSnapshot()
    await flushPromises()
    expect(api.selectedUser.value?.last_backup_at).toBe(ts1)
    expect(api.selectedUser.value?.snapshot_count).toBe(1)

    api.handleDeleteSnapshot(snap)
    api.onConfirmModalConfirm()
    await flushPromises()
    expect(api.selectedUser.value?.last_backup_at).toBe('')
    expect(api.selectedUser.value?.snapshot_count).toBe(0)

    wrapper.unmount()
  })

  it('backupSyncSeq 递增（托盘快捷备份 / 退出自动备份 / WebDAV 拉取）与 backup:updated 事件静默刷新 users', async () => {
    const tsTray = '2027-01-02T10:00:00Z'
    const tsEvent = '2027-01-02T11:00:00Z'

    mocks.getUsers
      .mockResolvedValueOnce([makeUser({ last_backup_at: '', snapshot_count: 0 })])
      .mockResolvedValueOnce([makeUser({ last_backup_at: tsTray, snapshot_count: 1 })])
      .mockResolvedValueOnce([makeUser({ last_backup_at: tsEvent, snapshot_count: 2 })])

    const { wrapper, api, props } = mountWorkbench({ backupSyncSeq: 0 })
    await flushPromises()
    expect(api.selectedUser.value?.last_backup_at).toBe('')

    props.backupSyncSeq = 1
    await flushPromises()
    expect(api.selectedUser.value?.last_backup_at).toBe(tsTray)
    expect(api.selectedUser.value?.snapshot_count).toBe(1)

    const handlers = mocks.eventHandlers.get('backup:updated') || []
    expect(handlers.length).toBeGreaterThan(0)
    handlers.forEach((fn) => fn('1001'))
    await flushPromises()
    expect(api.selectedUser.value?.last_backup_at).toBe(tsEvent)
    expect(api.selectedUser.value?.snapshot_count).toBe(2)

    wrapper.unmount()
  })

  it('handleTagsSaved 以不可变方式更新 users，不就地修改原对象且同步更新 filteredUsers 与 selectedUser', async () => {
    const original = makeUser({ account_id: '1001', tags: ['大号'] })
    mocks.getUsers.mockResolvedValueOnce([original])

    const { wrapper, api } = mountWorkbench()
    await flushPromises()

    const beforeObj = api.users.value[0]
    api.handleTagsSaved('1001', ['大号', '5E'])

    expect(api.users.value[0]).not.toBe(beforeObj)
    expect(beforeObj.tags).toEqual(['大号'])
    expect(api.selectedUser.value?.tags).toEqual(['大号', '5E'])

    api.searchQuery.value = '5E'
    expect(api.filteredUsers.value.map((u) => u.account_id)).toEqual(['1001'])

    wrapper.unmount()
  })
})
