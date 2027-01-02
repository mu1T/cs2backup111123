import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { isHibernationBlocked, resetHibernationLocks } from '../../utils/hibernation'
import type { WebDAVConfigView, WebDAVSyncPreview, WebDAVSyncResult } from '../../types'

const h = vi.hoisted(() => ({
  previewWebDAVSync: vi.fn(),
  syncWebDAV: vi.fn(),
}))

vi.mock('../../utils/wails', () => h)

import WebDAVSyncPanel from './WebDAVSyncPanel.vue'

const enabledConfig: WebDAVConfigView = {
  enabled: true,
  endpoint_url: 'https://dav.jianguoyun.com/dav/',
  remote_path: '/cs2backup',
  username: 'player@example.com',
  has_password: true,
  allow_insecure_http: false,
  last_sync_at: '2026-12-30T10:30:00Z',
  last_sync_summary: '上传 2 个，下载 1 个，跳过 3 个，冲突保留 0 个',
}

const samplePreview: WebDAVSyncPreview = {
  local_total: 4,
  remote_total: 4,
  to_upload: [
    {
      account_id: '123456',
      snapshot_id: '20261230_110000',
      note: '比赛前备份',
      total_files: 6,
      zip_size: 4096,
    },
  ],
  to_download: [
    {
      account_id: '654321',
      snapshot_id: '20261229_220000',
      note: '家里电脑',
      device_name: 'HOME-PC',
      zip_size: 8192,
    },
  ],
  skipped_count: 2,
  conflicts: [
    {
      account_id: '123456',
      snapshot_id: '20261228_180000',
      local_manifest_sha256: 'aaa',
      remote_manifest_sha256: 'bbb',
      action: 'conflict',
      reason: '本地与云端同名快照内容不同',
    },
  ],
  checked_at: '2026-12-30T11:05:00Z',
}

const makeSyncResult = (direction: 'push' | 'pull' | 'both'): WebDAVSyncResult => ({
  direction,
  started_at: '2026-12-30T11:10:00Z',
  completed_at: '2026-12-30T11:10:05Z',
  uploaded:
    direction === 'pull'
      ? []
      : [{ account_id: '123456', snapshot_id: '20261230_110000', zip_size: 4096 }],
  downloaded:
    direction === 'push'
      ? []
      : [{ account_id: '654321', snapshot_id: '20261229_220000', zip_size: 8192 }],
  skipped_count: 2,
  conflicts: [
    {
      account_id: '123456',
      snapshot_id: '20261228_180000',
      local_manifest_sha256: 'aaa',
      remote_manifest_sha256: 'bbb',
      action: 'preserved_local_saved_remote_copy',
      preserved_id: '20261228_180000_remote_20261230_111005',
      reason: '已保留双方版本',
    },
  ],
  uploaded_bytes: direction === 'pull' ? 0 : 4096,
  downloaded_bytes: direction === 'push' ? 0 : 8192,
  summary: `上传 ${direction === 'pull' ? 0 : 1} 个，下载 ${direction === 'push' ? 0 : 1} 个，跳过 2 个，冲突保留 1 个`,
})

describe('WebDAVSyncPanel.vue', () => {
  beforeEach(() => {
    resetHibernationLocks()
    h.previewWebDAVSync.mockReset().mockResolvedValue(samplePreview)
    h.syncWebDAV.mockReset().mockImplementation(async (dir) => makeSyncResult(dir))
  })

  it('disables all sync actions when unconfigured or disabled and displays repo-only safety note', () => {
    const unconfigured = mount(WebDAVSyncPanel, {
      props: {
        config: {
          ...enabledConfig,
          enabled: true,
          endpoint_url: '',
        },
      },
    })

    expect(unconfigured.get('[data-testid="webdav-disabled-notice"]').text()).toContain('服务器地址')
    expect((unconfigured.get('[data-testid="webdav-preview-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    expect((unconfigured.get('[data-testid="webdav-sync-both-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    expect((unconfigured.get('[data-testid="webdav-sync-push-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    expect((unconfigured.get('[data-testid="webdav-sync-pull-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    expect(unconfigured.get('[data-testid="webdav-repo-note"]').text()).toContain('还原仍需在本地备份页手动操作')
    unconfigured.unmount()

    const disabled = mount(WebDAVSyncPanel, {
      props: {
        config: {
          ...enabledConfig,
          enabled: false,
        },
      },
    })
    expect(disabled.get('[data-testid="webdav-disabled-notice"]').text()).toContain('未开启云同步开关')
    expect((disabled.get('[data-testid="webdav-preview-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    disabled.unmount()
  })

  it('renders last_sync_at, last_sync_summary, preview counts, expandable lists, and plain conflict copy', async () => {
    const wrapper = mount(WebDAVSyncPanel, {
      props: { config: enabledConfig },
    })

    expect(wrapper.get('[data-testid="webdav-last-sync"]').text()).toContain('上次同步')
    expect(wrapper.get('[data-testid="webdav-last-sync-summary"]').text()).toContain('上传 2 个')

    await wrapper.get('[data-testid="webdav-preview-btn"]').trigger('click')
    await flushPromises()

    expect(h.previewWebDAVSync).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-testid="preview-stat-upload"]').text()).toContain('1')
    expect(wrapper.get('[data-testid="preview-stat-download"]').text()).toContain('1')
    expect(wrapper.get('[data-testid="preview-stat-skipped"]').text()).toContain('2')
    expect(wrapper.get('[data-testid="preview-stat-conflicts"]').text()).toContain('1')

    // Small lists and conflicts are visible and can be collapsed/expanded.
    expect(wrapper.find('[data-testid="preview-upload-list"]').text()).toContain('20261230_110000')
    expect(wrapper.find('[data-testid="preview-download-list"]').text()).toContain('HOME-PC')
    expect(wrapper.find('[data-testid="preview-conflict-list"]').text()).toContain(
      '两边都改过，已分别保留，不会覆盖任何一份'
    )

    await wrapper.get('[data-testid="toggle-upload-list"]').trigger('click')
    expect(wrapper.find('[data-testid="preview-upload-list"]').exists()).toBe(false)
    await wrapper.get('[data-testid="toggle-upload-list"]').trigger('click')
    expect(wrapper.find('[data-testid="preview-upload-list"]').exists()).toBe(true)

    wrapper.unmount()
  })

  it('executes push, pull, and both sync directions, shows counts/bytes/conflict summary, and holds hibernation guard', async () => {
    let resolveBoth!: (v: WebDAVSyncResult) => void
    h.syncWebDAV.mockImplementationOnce(
      () =>
        new Promise<WebDAVSyncResult>((resolve) => {
          resolveBoth = resolve
        })
    )

    const wrapper = mount(WebDAVSyncPanel, {
      props: { config: enabledConfig },
    })

    // Bidirectional sync holds hibernation lock while in flight.
    const bothClick = wrapper.get('[data-testid="webdav-sync-both-btn"]').trigger('click')
    await wrapper.vm.$nextTick()
    expect(isHibernationBlocked.value).toBe(true)
    expect(h.syncWebDAV).toHaveBeenCalledWith('both')

    resolveBoth(makeSyncResult('both'))
    await bothClick
    await flushPromises()
    expect(isHibernationBlocked.value).toBe(false)

    expect(wrapper.get('[data-testid="result-uploaded"]').text()).toContain('1 份')
    expect(wrapper.get('[data-testid="result-uploaded"]').text()).toContain('4 KB')
    expect(wrapper.get('[data-testid="result-downloaded"]').text()).toContain('1 份')
    expect(wrapper.get('[data-testid="result-downloaded"]').text()).toContain('8 KB')
    expect(wrapper.get('[data-testid="result-skipped"]').text()).toContain('2 份')
    expect(wrapper.get('[data-testid="result-conflicts"]').text()).toContain('1 份')
    expect(wrapper.get('[data-testid="result-conflict-box"]').text()).toContain(
      '两边都改过，已分别保留，不会覆盖任何一份'
    )
    expect(wrapper.get('[data-testid="result-conflict-box"]').text()).toContain(
      '20261228_180000_remote_20261230_111005'
    )
    expect(wrapper.find('[data-testid="result-pulled-hint"]').exists()).toBe(true)
    expect(wrapper.emitted('synced')?.length).toBe(1)

    // Push only
    await wrapper.get('[data-testid="webdav-sync-push-btn"]').trigger('click')
    await flushPromises()
    expect(h.syncWebDAV).toHaveBeenLastCalledWith('push')
    expect(wrapper.get('[data-testid="webdav-sync-result"]').text()).toContain('上传到云端完成')

    // Pull only
    await wrapper.get('[data-testid="webdav-sync-pull-btn"]').trigger('click')
    await flushPromises()
    expect(h.syncWebDAV).toHaveBeenLastCalledWith('pull')
    expect(wrapper.get('[data-testid="webdav-sync-result"]').text()).toContain('从云端拉取完成')

    wrapper.unmount()
  })

  it('surfaces preview and sync errors in plain Chinese', async () => {
    const wrapper = mount(WebDAVSyncPanel, {
      props: { config: enabledConfig },
    })

    h.previewWebDAVSync.mockRejectedValueOnce(new Error('webdav authentication failed (HTTP 401)'))
    await wrapper.get('[data-testid="webdav-preview-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="webdav-sync-error"]').text()).toContain('账号或密码验证失败')

    h.syncWebDAV.mockRejectedValueOnce(new Error('connect: connection refused'))
    await wrapper.get('[data-testid="webdav-sync-push-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="webdav-sync-error"]').text()).toContain('拒绝连接')

    wrapper.unmount()
  })
})
