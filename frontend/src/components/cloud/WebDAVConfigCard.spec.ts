import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { isHibernationBlocked, resetHibernationLocks } from '../../utils/hibernation'
import type { WebDAVConfigView, WebDAVConnectionTestResult } from '../../types'

const h = vi.hoisted(() => ({
  getWebDAVConfig: vi.fn(),
  saveWebDAVConfig: vi.fn(),
  testWebDAVConnection: vi.fn(),
}))

vi.mock('../../utils/wails', () => h)

import WebDAVConfigCard from './WebDAVConfigCard.vue'

const baseView: WebDAVConfigView = {
  enabled: true,
  endpoint_url: 'https://dav.jianguoyun.com/dav/',
  remote_path: '/cs2backup',
  username: 'player@example.com',
  has_password: true,
  allow_insecure_http: false,
  last_sync_at: '2026-12-30T10:00:00Z',
  last_sync_summary: '上传 1 个，下载 0 个，跳过 2 个，冲突保留 0 个',
}

describe('WebDAVConfigCard.vue', () => {
  beforeEach(() => {
    resetHibernationLocks()
    h.getWebDAVConfig.mockReset().mockResolvedValue({ ...baseView })
    h.saveWebDAVConfig.mockReset().mockImplementation(async (req) => ({
      ...baseView,
      enabled: req.enabled,
      endpoint_url: req.endpoint_url,
      remote_path: req.remote_path || '/cs2backup',
      username: req.username,
      has_password: req.clear_password ? false : Boolean(req.password) || baseView.has_password,
      allow_insecure_http: req.allow_insecure_http,
    }))
    h.testWebDAVConnection.mockReset().mockResolvedValue({
      success: true,
      status_code: 207,
      remote_path_exists: true,
      latency_ms: 68,
      message: 'WebDAV 连接成功，远程目录已就绪',
    } satisfies WebDAVConnectionTestResult)
  })

  it('loads WebDAVConfigView on mount, shows has_password placeholder, and shows DPAPI note', async () => {
    const wrapper = mount(WebDAVConfigCard)
    await flushPromises()

    expect(h.getWebDAVConfig).toHaveBeenCalledTimes(1)
    expect((wrapper.get('[data-testid="webdav-endpoint-input"]').element as HTMLInputElement).value).toBe(
      'https://dav.jianguoyun.com/dav/'
    )
    expect((wrapper.get('[data-testid="webdav-remote-path-input"]').element as HTMLInputElement).value).toBe(
      '/cs2backup'
    )
    expect((wrapper.get('[data-testid="webdav-username-input"]').element as HTMLInputElement).value).toBe(
      'player@example.com'
    )

    const pwdInput = wrapper.get('[data-testid="webdav-password-input"]')
    expect((pwdInput.element as HTMLInputElement).value).toBe('')
    expect(pwdInput.attributes('placeholder')).toBe('已保存，留空不修改')
    expect(wrapper.find('[data-testid="webdav-clear-password-btn"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="webdav-dpapi-note"]').text()).toContain('DPAPI')
    expect(wrapper.get('[data-testid="webdav-dpapi-note"]').text()).toContain('Windows')

    wrapper.unmount()
  })

  it('keeps stored password when password input is left blank on save', async () => {
    const wrapper = mount(WebDAVConfigCard)
    await flushPromises()

    await wrapper.get('[data-testid="webdav-remote-path-input"]').setValue('/cs2-configs')
    await wrapper.get('[data-testid="webdav-save-btn"]').trigger('click')
    await flushPromises()

    expect(h.saveWebDAVConfig).toHaveBeenCalledWith({
      enabled: true,
      endpoint_url: 'https://dav.jianguoyun.com/dav/',
      remote_path: '/cs2-configs',
      username: 'player@example.com',
      password: '',
      clear_password: false,
      allow_insecure_http: false,
    })
    expect(wrapper.find('[data-testid="webdav-save-success"]').text()).toContain('配置已保存')
    expect(wrapper.emitted('saved')?.[0]?.[0]).toMatchObject({
      remote_path: '/cs2-configs',
      has_password: true,
    })

    wrapper.unmount()
  })

  it('sends clear_password=true when clearing saved password, and cancels clear if new password typed', async () => {
    const wrapper = mount(WebDAVConfigCard)
    await flushPromises()

    await wrapper.get('[data-testid="webdav-clear-password-btn"]').trigger('click')
    expect(wrapper.get('[data-testid="webdav-password-input"]').attributes('placeholder')).toContain(
      '清除已保存的密码'
    )

    // Typing a new password cancels the clear flag and saves the new secret, then clears DOM input.
    await wrapper.get('[data-testid="webdav-password-input"]').setValue('app-secret-123')
    await wrapper.get('[data-testid="webdav-save-btn"]').trigger('click')
    await flushPromises()

    expect(h.saveWebDAVConfig).toHaveBeenLastCalledWith(
      expect.objectContaining({
        password: 'app-secret-123',
        clear_password: false,
      })
    )
    expect((wrapper.get('[data-testid="webdav-password-input"]').element as HTMLInputElement).value).toBe('')

    // Clicking clear and saving sends clear_password=true with empty password.
    await wrapper.get('[data-testid="webdav-clear-password-btn"]').trigger('click')
    await wrapper.get('[data-testid="webdav-save-btn"]').trigger('click')
    await flushPromises()

    expect(h.saveWebDAVConfig).toHaveBeenLastCalledWith(
      expect.objectContaining({
        password: '',
        clear_password: true,
      })
    )
    expect(wrapper.find('[data-testid="webdav-clear-password-btn"]').exists()).toBe(false)

    wrapper.unmount()
  })

  it('fills URL pattern only when clicking presets and shows warning for HTTP toggle', async () => {
    const wrapper = mount(WebDAVConfigCard)
    await flushPromises()

    await wrapper.get('[data-testid="webdav-preset-nas"]').trigger('click')
    expect((wrapper.get('[data-testid="webdav-endpoint-input"]').element as HTMLInputElement).value).toBe(
      'http://192.168.1.2:5005/'
    )
    // Preset must not silently enable insecure HTTP or wipe username/remote_path.
    expect((wrapper.get('[data-testid="webdav-http-toggle"]').element as HTMLInputElement).checked).toBe(false)
    expect((wrapper.get('[data-testid="webdav-username-input"]').element as HTMLInputElement).value).toBe(
      'player@example.com'
    )
    expect(wrapper.find('[data-testid="webdav-http-needed-hint"]').exists()).toBe(true)

    // Turning on HTTP toggle shows explicit LAN-only warning.
    await wrapper.get('[data-testid="webdav-http-toggle"]').setValue(true)
    expect(wrapper.find('[data-testid="webdav-http-warning"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="webdav-http-warning"]').text()).toContain('局域网')

    await wrapper.get('[data-testid="webdav-preset-jianguoyun"]').trigger('click')
    expect((wrapper.get('[data-testid="webdav-endpoint-input"]').element as HTMLInputElement).value).toBe(
      'https://dav.jianguoyun.com/dav/'
    )

    wrapper.unmount()
  })

  it('tests connection using unsaved form values, holds hibernation lock, and renders plain status/latency/folder state', async () => {
    let resolveTest!: (v: WebDAVConnectionTestResult) => void
    h.testWebDAVConnection.mockImplementation(
      () =>
        new Promise<WebDAVConnectionTestResult>((resolve) => {
          resolveTest = resolve
        })
    )

    const wrapper = mount(WebDAVConfigCard)
    await flushPromises()

    await wrapper.get('[data-testid="webdav-endpoint-input"]').setValue('https://nas.example.com/dav')
    await wrapper.get('[data-testid="webdav-password-input"]').setValue('unsaved-pass')

    const clickPromise = wrapper.get('[data-testid="webdav-test-btn"]').trigger('click')
    await wrapper.vm.$nextTick()

    expect(isHibernationBlocked.value).toBe(true)
    expect(h.testWebDAVConnection).toHaveBeenCalledWith({
      enabled: true,
      endpoint_url: 'https://nas.example.com/dav',
      remote_path: '/cs2backup',
      username: 'player@example.com',
      password: 'unsaved-pass',
      clear_password: false,
      allow_insecure_http: false,
    })

    resolveTest({
      success: true,
      status_code: 207,
      remote_path_exists: false,
      latency_ms: 124,
      message: 'WebDAV 连接成功，远程同步目录尚未创建',
    })
    await clickPromise
    await flushPromises()

    expect(isHibernationBlocked.value).toBe(false)
    const banner = wrapper.get('[data-testid="webdav-test-result"]')
    expect(banner.text()).toContain('207')
    expect(banner.text()).toContain('124 ms')
    expect(banner.text()).toContain('远程目录暂未创建')

    wrapper.unmount()
  })

  it('surfaces backend test/save errors in plain Chinese (401, 403, insecure HTTP, network)', async () => {
    const wrapper = mount(WebDAVConfigCard)
    await flushPromises()

    h.testWebDAVConnection.mockRejectedValueOnce(new Error('webdav authentication failed (HTTP 401)'))
    await wrapper.get('[data-testid="webdav-test-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="webdav-config-error"]').text()).toContain('账号或密码验证失败')

    h.testWebDAVConnection.mockRejectedValueOnce(new Error('webdav access forbidden (HTTP 403)'))
    await wrapper.get('[data-testid="webdav-test-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="webdav-config-error"]').text()).toContain('服务器拒绝访问（403）')

    h.saveWebDAVConfig.mockRejectedValueOnce(
      new Error('默认仅允许 HTTPS 连接；如确需连接局域网 HTTP NAS，请开启允许不安全 HTTP 选项')
    )
    await wrapper.get('[data-testid="webdav-save-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="webdav-config-error"]').text()).toContain('允许 HTTP（仅局域网 NAS）')

    h.testWebDAVConnection.mockRejectedValueOnce(new Error('dial tcp 10.0.0.5:443: i/o timeout'))
    await wrapper.get('[data-testid="webdav-test-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="webdav-config-error"]').text()).toContain('超时')

    wrapper.unmount()
  })
})
