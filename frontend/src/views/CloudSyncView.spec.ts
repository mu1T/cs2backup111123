import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { resetHibernationLocks } from '../utils/hibernation'
import type { WebDAVConfigView, WebDAVSyncResult } from '../types'

const h = vi.hoisted(() => ({
  getWebDAVConfig: vi.fn(),
  saveWebDAVConfig: vi.fn(),
  testWebDAVConnection: vi.fn(),
  previewWebDAVSync: vi.fn(),
  syncWebDAV: vi.fn(),
}))

vi.mock('../utils/wails', () => h)

import CloudSyncView from './CloudSyncView.vue'

describe('CloudSyncView.vue', () => {
  beforeEach(() => {
    resetHibernationLocks()
    h.getWebDAVConfig.mockReset().mockResolvedValue({
      enabled: false,
      endpoint_url: '',
      remote_path: '/cs2backup',
      username: '',
      has_password: false,
      allow_insecure_http: false,
      last_sync_at: '',
      last_sync_summary: '',
    } satisfies WebDAVConfigView)
    h.saveWebDAVConfig.mockReset().mockImplementation(async (req) => ({
      enabled: req.enabled,
      endpoint_url: req.endpoint_url,
      remote_path: req.remote_path || '/cs2backup',
      username: req.username,
      has_password: Boolean(req.password),
      allow_insecure_http: req.allow_insecure_http,
      last_sync_at: '',
      last_sync_summary: '',
    }))
    h.testWebDAVConnection.mockReset()
    h.previewWebDAVSync.mockReset()
    h.syncWebDAV.mockReset().mockResolvedValue({
      direction: 'both',
      started_at: '2026-12-30T12:00:00Z',
      completed_at: '2026-12-30T12:00:03Z',
      uploaded: [{ account_id: '1001', snapshot_id: 'snap_1', zip_size: 2048 }],
      downloaded: [],
      skipped_count: 1,
      conflicts: [],
      uploaded_bytes: 2048,
      downloaded_bytes: 0,
      summary: '上传 1 个，下载 0 个，跳过 1 个，冲突保留 0 个',
    } satisfies WebDAVSyncResult)
  })

  it('loads config, unlocks sync panel after saving enabled config, and updates last sync status after sync', async () => {
    const wrapper = mount(CloudSyncView)
    await flushPromises()

    expect(h.getWebDAVConfig).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-testid="cloud-status-pill"]').text()).toContain('未配置')
    expect((wrapper.get('[data-testid="webdav-sync-both-btn"]').element as HTMLButtonElement).disabled).toBe(true)

    // Configure via preset + toggle enabled + save.
    await wrapper.get('[data-testid="webdav-preset-jianguoyun"]').trigger('click')
    await wrapper.get('[data-testid="webdav-enabled-toggle"]').setValue(true)
    await wrapper.get('[data-testid="webdav-username-input"]').setValue('user@example.com')
    await wrapper.get('[data-testid="webdav-password-input"]').setValue('secret-token')
    await wrapper.get('[data-testid="webdav-save-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="cloud-status-pill"]').text()).toContain('已启用')
    expect((wrapper.get('[data-testid="webdav-sync-both-btn"]').element as HTMLButtonElement).disabled).toBe(false)

    // Run bidirectional sync and verify last sync summary updates.
    await wrapper.get('[data-testid="webdav-sync-both-btn"]').trigger('click')
    await flushPromises()

    expect(h.syncWebDAV).toHaveBeenCalledWith('both')
    expect(wrapper.get('[data-testid="webdav-last-sync-summary"]').text()).toContain('上传 1 个')

    wrapper.unmount()
  })

  it('shows inline error banner when initial getWebDAVConfig fails', async () => {
    h.getWebDAVConfig.mockRejectedValueOnce(new Error('config store unavailable'))

    const wrapper = mount(CloudSyncView)
    await flushPromises()

    expect(wrapper.find('[data-testid="cloud-load-error"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="cloud-load-error"]').text()).toContain('读取 WebDAV 配置失败')

    wrapper.unmount()
  })
})
