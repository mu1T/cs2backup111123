import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { defineComponent } from 'vue'
import App from './App.vue'

const listeners = new Map<string, (...args: any[]) => void>()
const unsubscribers = new Map<string, ReturnType<typeof vi.fn>>()
const getLANServerStatusMock = vi.fn()
const getLogsMock = vi.fn()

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
}))

const Stub = defineComponent({ template: '<div />' })
const LocalViewStub = defineComponent({ template: '<div class="local-view-stub" />' })

describe('App.vue single-instance notice & background hibernation', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    listeners.clear()
    unsubscribers.clear()
    getLANServerStatusMock.mockReset().mockResolvedValue({ running: false })
    getLogsMock.mockReset().mockResolvedValue([])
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

  it('pauses LAN polling and hibernates heavy views when hidden to tray, then restores on show', async () => {
    const wrapper = mount(App, {
      global: {
        stubs: {
          TopBar: Stub,
          LogDrawer: Stub,
          LocalBackupView: LocalViewStub,
          LanSharingView: Stub,
          LanWebShare: Stub,
        },
      },
    })

    await flushPromises()
    expect(wrapper.find('.local-view-stub').exists()).toBe(true)
    expect(getLANServerStatusMock).toHaveBeenCalledTimes(1)

    // Hide window to tray -> polling stops immediately, view hibernates after 3s.
    listeners.get('app:window-hidden')?.()
    vi.advanceTimersByTime(10000)
    await wrapper.vm.$nextTick()

    expect(wrapper.find('.local-view-stub').exists()).toBe(false)
    // Polling must NOT have fired during those 10s in background.
    expect(getLANServerStatusMock).toHaveBeenCalledTimes(1)

    // Restore window from tray -> view remounts, logs & LAN status refresh, polling resumes.
    await listeners.get('app:window-shown')?.()
    await flushPromises()

    expect(wrapper.find('.local-view-stub').exists()).toBe(true)
    expect(getLANServerStatusMock).toHaveBeenCalledTimes(2)
    expect(getLogsMock).toHaveBeenCalledTimes(2)

    vi.advanceTimersByTime(5000)
    await flushPromises()
    expect(getLANServerStatusMock).toHaveBeenCalledTimes(3)

    wrapper.unmount()
    expect(unsubscribers.get('app:window-hidden')).toHaveBeenCalledTimes(1)
    expect(unsubscribers.get('app:window-shown')).toHaveBeenCalledTimes(1)
  })
})
