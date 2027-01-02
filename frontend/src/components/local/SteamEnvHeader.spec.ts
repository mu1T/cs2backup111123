import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import type { DemoScanReport } from '../../types'
import { resetEscapeStackForTesting } from '../../utils/modalStack'

const wailsMocks = vi.hoisted(() => ({
  scanDemoFiles: vi.fn<() => Promise<DemoScanReport>>(),
  deleteDemoFiles: vi.fn(),
  openDemoFolder: vi.fn(),
}))

vi.mock('../../utils/wails', () => wailsMocks)

import SteamEnvHeader from './SteamEnvHeader.vue'

describe('SteamEnvHeader', () => {
  beforeEach(() => {
    document.body.innerHTML = ''
    resetEscapeStackForTesting()
    wailsMocks.scanDemoFiles.mockReset()
    wailsMocks.scanDemoFiles.mockResolvedValue({
      items: [],
      total_count: 0,
      total_bytes: 0,
      replays_dir: 'C:\\Steam\\game\\csgo\\replays',
      csgo_dir: 'C:\\Steam\\game\\csgo',
      skipped_symlinks: 0,
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('点击「录像清理」入口后宿主打开 DemoInspectorModal 并扫描录像', async () => {
    const wrapper = mount(SteamEnvHeader, {
      props: {
        isSteamActive: true,
        steamCheckLoading: false,
        steamActionLoading: false,
        steamPath: 'C:\\Steam',
        backupPath: 'D:\\Backups',
      },
    })

    const btn = wrapper.get('[data-testid="btn-open-demo-inspector"]')
    expect(btn.text()).toContain('录像清理')
    expect(document.body.querySelector('[data-testid="demo-inspector-overlay"]')).toBeNull()

    await btn.trigger('click')
    await flushPromises()
    // 异步组件首次加载完成后再刷新一次微任务
    await flushPromises()

    expect(wailsMocks.scanDemoFiles).toHaveBeenCalledTimes(1)
    expect(document.body.querySelector('[data-testid="demo-inspector-overlay"]')).not.toBeNull()

    const closeBtn = document.body.querySelector(
      '[data-testid="btn-close-demo-modal"]',
    ) as HTMLButtonElement | null
    closeBtn?.click()
    await flushPromises()
    expect(document.body.querySelector('[data-testid="demo-inspector-overlay"]')).toBeNull()

    wrapper.unmount()
  })
})
