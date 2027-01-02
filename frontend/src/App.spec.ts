import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { defineComponent } from 'vue'
import App from './App.vue'
import { acquireHibernationLock, resetHibernationLocks } from './utils/hibernation'

const listeners = new Map<string, (...args: any[]) => void>()
const unsubscribers = new Map<string, ReturnType<typeof vi.fn>>()
const getLANServerStatusMock = vi.fn()
const getLogsMock = vi.fn()
const checkActiveAccountChangesMock = vi.fn()
const backupUserMock = vi.fn()
const getAppSettingsMock = vi.fn()
const saveAppSettingsMock = vi.fn()

const emptyChanges = {
  accountId: '',
  username: '',
  hasBackup: false,
  hasChanges: false,
  changedCount: 0,
  addedCount: 0,
  modifiedCount: 0,
  deletedCount: 0,
  changedFiles: [],
  fingerprint: '',
}

vi.mock('./utils/wails', () => ({
  getAppInfo: vi.fn().mockResolvedValue({
    name: 'CS2 Config Backup & Sync',
    version: '2.2.0',
    description: 'CS2 配置备份与同步',
    os: 'windows',
    arch: 'amd64',
  }),
  getLogs: (...args: any[]) => getLogsMock(...args),
  clearLogs: vi.fn().mockResolvedValue(undefined),
  subscribeToLogs: vi.fn().mockReturnValue(() => {}),
  onWailsEvent: vi.fn((name: string, cb: (...args: any[]) => void) => {
    listeners.set(name, cb)
    const unsub = vi.fn()
    unsubscribers.set(name, unsub)
    return unsub
  }),
  isWailsAvailable: vi.fn().mockReturnValue(true),
  getLANServerStatus: (...args: any[]) => getLANServerStatusMock(...args),
  checkActiveAccountChanges: (...args: any[]) => checkActiveAccountChangesMock(...args),
  backupUser: (...args: any[]) => backupUserMock(...args),
  getAppSettings: (...args: any[]) => getAppSettingsMock(...args),
  saveAppSettings: (...args: any[]) => saveAppSettingsMock(...args),
}))

const Stub = defineComponent({ template: '<div />' })
const LocalViewStub = defineComponent({
  props: {
    backupSyncSeq: { type: Number, default: 0 },
  },
  template: '<div class="local-view-stub" :data-sync-seq="backupSyncSeq" />',
})
const CloudViewStub = defineComponent({
  template: '<div class="cloud-view-stub" />',
})

describe('App.vue single-instance, hibernation, and active account change sniffer', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    resetHibernationLocks()
    listeners.clear()
    unsubscribers.clear()
    getLANServerStatusMock.mockReset().mockResolvedValue({ running: false })
    getLogsMock.mockReset().mockResolvedValue([])
    checkActiveAccountChangesMock.mockReset().mockResolvedValue(emptyChanges)
    backupUserMock.mockReset().mockResolvedValue(undefined)
    getAppSettingsMock.mockReset().mockResolvedValue({
      auto_start: false,
      minimize_to_tray: true,
      sniff_changes: true,
      auto_backup_on_cs2_exit: true,
    })
    saveAppSettingsMock.mockReset().mockResolvedValue(undefined)
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('shows and auto-hides notice when app:second-instance fires', async () => {
    const wrapper = mount(App, {
      global: {
        stubs: {
          TopBar: Stub,
          LogDrawer: Stub,
          PathSettingsModal: Stub,
          LocalBackupView: LocalViewStub,
          LanSharingView: Stub,
          LanWebShare: Stub,
        },
      },
    })

    await flushPromises()

    const handler = listeners.get('app:second-instance')
    expect(handler).toBeTypeOf('function')

    handler!({ Args: [], WorkingDirectory: '' })
    await wrapper.vm.$nextTick()

    expect(wrapper.find('.system-notice').exists()).toBe(true)
    expect(wrapper.find('.system-notice').text()).toContain('程序已在运行，已激活当前窗口')

    vi.advanceTimersByTime(3500)
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.system-notice').exists()).toBe(false)

    wrapper.unmount()
    expect(unsubscribers.get('app:second-instance')).toHaveBeenCalledTimes(1)
  })

  it('pauses LAN polling and change sniffing when hidden to tray, then restores on show', async () => {
    const wrapper = mount(App, {
      global: {
        stubs: {
          TopBar: Stub,
          LogDrawer: Stub,
          PathSettingsModal: Stub,
          LocalBackupView: LocalViewStub,
          LanSharingView: Stub,
          LanWebShare: Stub,
        },
      },
    })

    await flushPromises()
    expect(wrapper.find('.local-view-stub').exists()).toBe(true)
    expect(getLANServerStatusMock).toHaveBeenCalledTimes(1)
    expect(checkActiveAccountChangesMock).toHaveBeenCalledTimes(1)

    // Hide window to tray -> polling and change sniffing stop immediately, view hibernates after 3s.
    listeners.get('app:window-hidden')?.()
    vi.advanceTimersByTime(30000)
    await wrapper.vm.$nextTick()

    expect(wrapper.find('.local-view-stub').exists()).toBe(false)
    expect(getLANServerStatusMock).toHaveBeenCalledTimes(1)
    expect(checkActiveAccountChangesMock).toHaveBeenCalledTimes(1)

    // Restore window from tray -> view remounts, logs & LAN status & change sniffer refresh.
    await listeners.get('app:window-shown')?.()
    await flushPromises()

    expect(wrapper.find('.local-view-stub').exists()).toBe(true)
    expect(getLANServerStatusMock).toHaveBeenCalledTimes(2)
    expect(checkActiveAccountChangesMock).toHaveBeenCalledTimes(2)
    expect(getLogsMock).toHaveBeenCalledTimes(2)

    vi.advanceTimersByTime(5000)
    await flushPromises()
    expect(getLANServerStatusMock).toHaveBeenCalledTimes(3)

    wrapper.unmount()
    expect(unsubscribers.get('app:window-hidden')).toHaveBeenCalledTimes(1)
    expect(unsubscribers.get('app:window-shown')).toHaveBeenCalledTimes(1)
  })

  it('shows silent backup prompt for active account changes, supports quick backup and dismiss', async () => {
    checkActiveAccountChangesMock.mockResolvedValue({
      accountId: '123456789',
      username: 'PlayerOne',
      hasBackup: true,
      hasChanges: true,
      changedCount: 2,
      addedCount: 1,
      modifiedCount: 1,
      deletedCount: 0,
      changedFiles: ['local/cfg/cs2_video.txt', 'local/cfg/cs2_user_keys_0_slot0.vcfg'],
      fingerprint: 'fp-v1',
    })

    const wrapper = mount(App, {
      global: {
        stubs: {
          TopBar: Stub,
          LogDrawer: Stub,
          PathSettingsModal: Stub,
          LocalBackupView: LocalViewStub,
          LanSharingView: Stub,
          LanWebShare: Stub,
        },
      },
    })

    await flushPromises()

    const banner = wrapper.find('.backup-sniff-banner')
    expect(banner.exists()).toBe(true)
    expect(banner.text()).toContain('PlayerOne')
    expect(banner.text()).toContain('2 个配置文件已变更')
    expect(banner.text()).toContain('cs2_video.txt')

    // Dismissing hides the prompt for the same fingerprint even after next sniff tick.
    await wrapper.find('.sniff-btn:not(.primary)').trigger('click')
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.backup-sniff-banner').exists()).toBe(false)

    vi.advanceTimersByTime(15000)
    await flushPromises()
    expect(wrapper.find('.backup-sniff-banner').exists()).toBe(false)

    // When a NEW change produces a new fingerprint, the prompt reappears.
    checkActiveAccountChangesMock.mockResolvedValue({
      accountId: '123456789',
      username: 'PlayerOne',
      hasBackup: true,
      hasChanges: true,
      changedCount: 3,
      addedCount: 1,
      modifiedCount: 2,
      deletedCount: 0,
      changedFiles: ['local/cfg/cs2_video.txt'],
      fingerprint: 'fp-v2',
    })

    vi.advanceTimersByTime(15000)
    await flushPromises()
    expect(wrapper.find('.backup-sniff-banner').exists()).toBe(true)

    // Clicking quick backup invokes backupUser and clears the banner.
    await wrapper.find('.sniff-btn.primary').trigger('click')
    await flushPromises()
    expect(backupUserMock).toHaveBeenCalledWith('123456789')
    expect(wrapper.find('.backup-sniff-banner').exists()).toBe(false)

    wrapper.unmount()
  })

  it('skips change sniffing when sniff_changes setting is disabled', async () => {
    getAppSettingsMock.mockResolvedValue({
      auto_start: false,
      minimize_to_tray: true,
      sniff_changes: false,
      auto_backup_on_cs2_exit: true,
    })

    const wrapper = mount(App, {
      global: {
        stubs: {
          TopBar: Stub,
          LogDrawer: Stub,
          PathSettingsModal: Stub,
          LocalBackupView: LocalViewStub,
          LanSharingView: Stub,
          LanWebShare: Stub,
        },
      },
    })

    await flushPromises()
    vi.advanceTimersByTime(30000)
    await flushPromises()

    expect(checkActiveAccountChangesMock).not.toHaveBeenCalled()
    expect(wrapper.find('.backup-sniff-banner').exists()).toBe(false)

    wrapper.unmount()
  })

  it('defers hibernation unmount while an editor draft or active transfer holds a hibernation lock', async () => {
    const wrapper = mount(App, {
      global: {
        stubs: {
          TopBar: Stub,
          LogDrawer: Stub,
          PathSettingsModal: Stub,
          LocalBackupView: LocalViewStub,
          LanSharingView: Stub,
          LanWebShare: Stub,
        },
      },
    })

    await flushPromises()
    expect(wrapper.find('.local-view-stub').exists()).toBe(true)

    const release = acquireHibernationLock()
    listeners.get('app:window-hidden')?.()
    vi.advanceTimersByTime(10000)
    await wrapper.vm.$nextTick()

    // View must stay mounted while lock is held so unsaved drafts / active downloads are not destroyed.
    expect(wrapper.find('.local-view-stub').exists()).toBe(true)

    // Once the draft/transfer finishes while still hidden, hibernation proceeds after the delay.
    release()
    await wrapper.vm.$nextTick()
    vi.advanceTimersByTime(3500)
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.local-view-stub').exists()).toBe(false)

    wrapper.unmount()
  })

  it('refreshes visible LocalBackupView and clears change banner on app:auto-backup-completed without waking hidden tray views', async () => {
    checkActiveAccountChangesMock.mockResolvedValue({
      accountId: '123456789',
      username: 'PlayerOne',
      hasBackup: true,
      hasChanges: true,
      changedCount: 1,
      addedCount: 0,
      modifiedCount: 1,
      deletedCount: 0,
      changedFiles: ['local/cfg/cs2_video.txt'],
      fingerprint: 'fp-auto-1',
    })

    const wrapper = mount(App, {
      global: {
        stubs: {
          TopBar: Stub,
          LogDrawer: Stub,
          PathSettingsModal: Stub,
          LocalBackupView: LocalViewStub,
          LanSharingView: Stub,
          LanWebShare: Stub,
        },
      },
    })

    await flushPromises()
    expect(wrapper.find('.backup-sniff-banner').exists()).toBe(true)
    expect(wrapper.find('.local-view-stub').attributes('data-sync-seq')).toBe('0')

    // Visible window: auto-backup event clears change banner and increments backupSyncSeq.
    const autoHandler = listeners.get('app:auto-backup-completed')
    expect(autoHandler).toBeTypeOf('function')
    autoHandler!({ account_id: '123456789', snapshot_id: '20261230_120000', reason: 'userdata_changed' })
    await wrapper.vm.$nextTick()

    expect(wrapper.find('.backup-sniff-banner').exists()).toBe(false)
    expect(wrapper.find('.local-view-stub').attributes('data-sync-seq')).toBe('1')

    // Hidden & hibernated in tray: auto-backup event MUST keep view hibernated (never wake it).
    listeners.get('app:window-hidden')?.()
    vi.advanceTimersByTime(4000)
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.local-view-stub').exists()).toBe(false)

    autoHandler!({ account_id: '123456789', snapshot_id: '20261230_120500', reason: 'launch_options_changed' })
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.local-view-stub').exists()).toBe(false)

    // Hidden with hibernation lock held (view still mounted): defer sync until window shown.
    await listeners.get('app:window-shown')?.()
    await flushPromises()
    expect(wrapper.find('.local-view-stub').exists()).toBe(true)
    const seqBeforeHide = Number(wrapper.find('.local-view-stub').attributes('data-sync-seq'))

    const release = acquireHibernationLock()
    listeners.get('app:window-hidden')?.()
    await wrapper.vm.$nextTick()

    autoHandler!({ account_id: '123456789', snapshot_id: '20261230_121000', reason: 'userdata_changed' })
    await wrapper.vm.$nextTick()
    // While hidden, backupSyncSeq stays unchanged so hidden view stays asleep.
    expect(Number(wrapper.find('.local-view-stub').attributes('data-sync-seq'))).toBe(seqBeforeHide)

    // When user brings window back, deferred sync flushes cleanly.
    await listeners.get('app:window-shown')?.()
    await flushPromises()
    expect(Number(wrapper.find('.local-view-stub').attributes('data-sync-seq'))).toBe(seqBeforeHide + 1)

    release()
    wrapper.unmount()
    expect(unsubscribers.get('app:auto-backup-completed')).toHaveBeenCalledTimes(1)
  })

  it('renders third TopBar tab 云同步, switches to CloudSyncView, and hibernates it when hidden', async () => {
    const wrapper = mount(App, {
      global: {
        stubs: {
          LogDrawer: Stub,
          PathSettingsModal: Stub,
          LocalBackupView: LocalViewStub,
          LanSharingView: Stub,
          CloudSyncView: CloudViewStub,
          LanWebShare: Stub,
        },
      },
    })

    await flushPromises()

    const cloudTab = wrapper.find('[data-testid="tab-cloud"]')
    expect(cloudTab.exists()).toBe(true)
    expect(cloudTab.text()).toContain('云同步')
    expect(cloudTab.attributes('aria-selected')).toBe('false')
    expect(wrapper.find('.cloud-view-stub').exists()).toBe(false)

    await cloudTab.trigger('click')
    await wrapper.vm.$nextTick()

    expect(cloudTab.attributes('aria-selected')).toBe('true')
    expect(wrapper.find('.cloud-view-stub').exists()).toBe(true)
    expect(wrapper.find('.local-view-stub').exists()).toBe(false)

    // Hide to tray -> CloudSyncView unmounts after hibernation delay just like other desktop views.
    listeners.get('app:window-hidden')?.()
    vi.advanceTimersByTime(4000)
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.cloud-view-stub').exists()).toBe(false)

    // Restore from tray -> CloudSyncView remounts on the same active tab.
    await listeners.get('app:window-shown')?.()
    await flushPromises()
    expect(wrapper.find('.cloud-view-stub').exists()).toBe(true)

    wrapper.unmount()
  })

  it('shows tray:action-result notices with success/blocked/error tones and unsubscribes on unmount', async () => {
    const wrapper = mount(App, {
      global: {
        stubs: {
          TopBar: Stub,
          LogDrawer: Stub,
          PathSettingsModal: Stub,
          LocalBackupView: LocalViewStub,
          LanSharingView: Stub,
          CloudSyncView: CloudViewStub,
          LanWebShare: Stub,
        },
      },
    })

    await flushPromises()

    const trayHandler = listeners.get('tray:action-result')
    expect(trayHandler).toBeTypeOf('function')

    // Success tone
    trayHandler!({
      action: 'backup',
      success: true,
      blocked: false,
      code: 'ok',
      account_id: '123456',
      account_name: 'PlayerOne',
      message: '托盘一键备份账号 [PlayerOne] 成功',
    })
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.system-notice').exists()).toBe(true)
    expect(wrapper.find('.system-notice').attributes('data-tone')).toBe('success')
    expect(wrapper.find('.system-notice').text()).toContain('托盘一键备份账号 [PlayerOne] 成功')

    vi.advanceTimersByTime(3500)
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.system-notice').exists()).toBe(false)

    // Blocked tone (warning)
    trayHandler!({
      action: 'switch_account',
      success: false,
      blocked: true,
      code: 'cs2_running',
      account_id: '123456',
      account_name: 'PlayerOne',
      message: '已阻止托盘快捷切换账号 [PlayerOne]：检测到 CS2 正在运行',
    })
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.system-notice').attributes('data-tone')).toBe('warning')
    expect(wrapper.find('.system-notice').text()).toContain('CS2 正在运行')

    // Failed tone (error)
    trayHandler!({
      action: 'backup',
      success: false,
      blocked: false,
      code: 'backup_failed',
      account_id: '123456',
      account_name: 'PlayerOne',
      message: '托盘一键备份失败：权限不足',
    })
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.system-notice').attributes('data-tone')).toBe('error')
    expect(wrapper.find('.system-notice').text()).toContain('托盘一键备份失败')

    vi.advanceTimersByTime(5000)
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.system-notice').exists()).toBe(false)

    wrapper.unmount()
    expect(unsubscribers.get('tray:action-result')).toHaveBeenCalledTimes(1)
  })

  it('reacts to backup:updated by clearing matching active changes and syncing backupSyncSeq without waking hidden views', async () => {
    checkActiveAccountChangesMock.mockResolvedValue({
      accountId: '123456789',
      username: 'PlayerOne',
      hasBackup: true,
      hasChanges: true,
      changedCount: 1,
      addedCount: 0,
      modifiedCount: 1,
      deletedCount: 0,
      changedFiles: ['local/cfg/cs2_video.txt'],
      fingerprint: 'fp-tray-1',
    })

    const wrapper = mount(App, {
      global: {
        stubs: {
          TopBar: Stub,
          LogDrawer: Stub,
          PathSettingsModal: Stub,
          LocalBackupView: LocalViewStub,
          LanSharingView: Stub,
          CloudSyncView: CloudViewStub,
          LanWebShare: Stub,
        },
      },
    })

    await flushPromises()
    expect(wrapper.find('.backup-sniff-banner').exists()).toBe(true)
    expect(wrapper.find('.local-view-stub').attributes('data-sync-seq')).toBe('0')

    const backupUpdatedHandler = listeners.get('backup:updated')
    expect(backupUpdatedHandler).toBeTypeOf('function')

    backupUpdatedHandler!('123456789')
    await wrapper.vm.$nextTick()

    expect(wrapper.find('.backup-sniff-banner').exists()).toBe(false)
    expect(wrapper.find('.local-view-stub').attributes('data-sync-seq')).toBe('1')

    // Hidden with lock held: defers sync until window is shown again.
    const release = acquireHibernationLock()
    listeners.get('app:window-hidden')?.()
    await wrapper.vm.$nextTick()

    backupUpdatedHandler!('webdav')
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.local-view-stub').attributes('data-sync-seq')).toBe('1')

    await listeners.get('app:window-shown')?.()
    await flushPromises()
    expect(wrapper.find('.local-view-stub').attributes('data-sync-seq')).toBe('2')

    release()
    wrapper.unmount()
    expect(unsubscribers.get('backup:updated')).toHaveBeenCalledTimes(1)
  })
})
