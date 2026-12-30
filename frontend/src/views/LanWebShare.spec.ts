import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import LanWebShare from './LanWebShare.vue'

describe('LanWebShare streaming download', () => {
  const fetchMock = vi.fn()
  let clickSpy: ReturnType<typeof vi.spyOn>

  beforeEach(() => {
    fetchMock.mockReset()
    vi.stubGlobal('fetch', fetchMock)
    clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
  })

  afterEach(() => {
    clickSpy.mockRestore()
    vi.unstubAllGlobals()
  })

  it('uses HEAD preflight and native anchor download instead of buffering ZIP blobs in JS memory', async () => {
    fetchMock
      .mockResolvedValueOnce({
        ok: true,
        json: async () => ({
          name: 'Gaming-PC',
          pin_enabled: false,
          app_version: '2.4.0',
          port: 8765,
          shared_count: 1,
        }),
      })
      .mockResolvedValueOnce({
        ok: true,
        json: async () => ({
          backups: [
            {
              id: 'abc12345',
              filename: 'CS2Backup_Big.zip',
              size: 120 * 1024 * 1024,
              backup_name: '主力配置大包',
              created_at: '2026-12-30T10:00:00Z',
              contains_cfg: true,
              contains_userdata: true,
              is_local: false,
            },
          ],
        }),
      })
      .mockResolvedValueOnce({
        ok: true,
        status: 200,
      })

    const wrapper = mount(LanWebShare)
    await flushPromises()

    await wrapper.get('.btn-download').trigger('click')
    await flushPromises()

    expect(fetchMock).toHaveBeenLastCalledWith('/api/lan/download/abc12345', {
      method: 'HEAD',
      credentials: 'same-origin',
    })
    expect(clickSpy).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('已开始下载')
    wrapper.unmount()
  })

  it('shows friendly auth error when HEAD preflight returns 401 without triggering browser navigation', async () => {
    fetchMock
      .mockResolvedValueOnce({
        ok: true,
        json: async () => ({
          name: 'Gaming-PC',
          pin_enabled: false,
          app_version: '2.4.0',
          port: 8765,
          shared_count: 1,
        }),
      })
      .mockResolvedValueOnce({
        ok: true,
        json: async () => ({
          backups: [
            {
              id: 'abc12345',
              filename: 'CS2Backup_Big.zip',
              size: 1024,
              backup_name: '测试包',
              created_at: '2026-12-30T10:00:00Z',
              contains_cfg: true,
              contains_userdata: true,
              is_local: false,
            },
          ],
        }),
      })
      .mockResolvedValueOnce({
        ok: false,
        status: 401,
      })

    const wrapper = mount(LanWebShare)
    await flushPromises()

    await wrapper.get('.btn-download').trigger('click')
    await flushPromises()

    expect(clickSpy).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('登录已失效')
    wrapper.unmount()
  })
})
