import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import type { DemoDeleteResult, DemoFileInfo, DemoScanReport } from '../types'
import { resetEscapeStackForTesting } from '../utils/modalStack'
import { resetFocusTrapStackForTesting } from '../utils/a11y'
import { isHibernationBlocked, resetHibernationLocks } from '../utils/hibernation'

const wailsMocks = vi.hoisted(() => ({
  scanDemoFiles: vi.fn<() => Promise<DemoScanReport>>(),
  deleteDemoFiles: vi.fn<(relPaths: string[]) => Promise<DemoDeleteResult>>(),
  openDemoFolder: vi.fn<() => Promise<void>>(),
  isCS2Running: vi.fn<() => Promise<boolean>>(),
}))

vi.mock('../utils/wails', () => wailsMocks)

import DemoInspectorModal from './DemoInspectorModal.vue'

function demo(over: Partial<DemoFileInfo> = {}): DemoFileInfo {
  return {
    name: 'match01.dem',
    rel_path: 'replays/match01.dem',
    folder: 'replays',
    size_bytes: 100 * 1024 * 1024,
    has_info_sidecar: false,
    info_size_bytes: 0,
    mod_time: '2026-10-01T10:00:00Z',
    age_days: 10,
    ...over,
  }
}

function makeReport(items: DemoFileInfo[], over: Partial<DemoScanReport> = {}): DemoScanReport {
  const totalBytes = items.reduce(
    (sum, item) => sum + item.size_bytes + (item.has_info_sidecar ? item.info_size_bytes : 0),
    0,
  )
  return {
    items,
    total_count: items.length,
    total_bytes: totalBytes,
    replays_dir: 'C:\\Steam\\game\\csgo\\replays',
    csgo_dir: 'C:\\Steam\\game\\csgo',
    skipped_symlinks: 0,
    ...over,
  }
}

function pressEscape() {
  window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
}

function queryBody(selector: string): HTMLElement | null {
  return document.body.querySelector(selector)
}

function queryBodyAll(selector: string): HTMLElement[] {
  return Array.from(document.body.querySelectorAll(selector))
}

describe('DemoInspectorModal', () => {
  beforeEach(() => {
    document.body.innerHTML = ''
    resetEscapeStackForTesting()
    resetFocusTrapStackForTesting()
    resetHibernationLocks()
    wailsMocks.scanDemoFiles.mockReset()
    wailsMocks.deleteDemoFiles.mockReset()
    wailsMocks.openDemoFolder.mockReset()
    wailsMocks.isCS2Running.mockReset()
    wailsMocks.isCS2Running.mockResolvedValue(false)
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('打开时扫描录像并展示汇总、目录路径、列表项与跳过符号链接提示', async () => {
    const items = [
      demo({
        name: 'big_old.dem',
        rel_path: 'replays/big_old.dem',
        folder: 'replays',
        size_bytes: 500 * 1024 * 1024,
        has_info_sidecar: true,
        info_size_bytes: 1024 * 1024,
        mod_time: '2026-06-01T12:00:00Z',
        age_days: 120,
      }),
      demo({
        name: 'manual_pov.dem',
        rel_path: 'csgo/manual_pov.dem',
        folder: 'csgo',
        size_bytes: 120 * 1024 * 1024,
        mod_time: '2026-10-15T12:00:00Z',
        age_days: 5,
      }),
    ]
    wailsMocks.scanDemoFiles.mockResolvedValue(makeReport(items, { skipped_symlinks: 2 }))

    const wrapper = mount(DemoInspectorModal, { props: { visible: true } })
    await flushPromises()

    expect(wailsMocks.scanDemoFiles).toHaveBeenCalledTimes(1)
    const summary = queryBody('[data-testid="demo-summary-bar"]')?.textContent || ''
    expect(summary).toContain('2')
    expect(summary).toContain('621 MB')
    expect(summary).toContain('C:\\Steam\\game\\csgo\\replays')
    expect(queryBody('[data-testid="demo-skipped-symlinks"]')?.textContent).toContain('已跳过 2 个符号链接')

    const rows = queryBodyAll('[data-testid="demo-item-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0].textContent).toContain('big_old.dem')
    expect(rows[0].textContent).toContain('+.info')
    expect(rows[0].textContent).toContain('replays')
    expect(rows[0].textContent).toContain('120 天前')
    expect(rows[1].textContent).toContain('manual_pov.dem')
    expect(rows[1].textContent).toContain('csgo')
    expect(rows[1].textContent).toContain('5 天前')

    wrapper.unmount()
  })

  it('支持按大小与按时间排序及升降序切换', async () => {
    const items = [
      demo({
        name: 'medium_newest.dem',
        rel_path: 'replays/medium_newest.dem',
        size_bytes: 200 * 1024 * 1024,
        mod_time: '2026-11-01T12:00:00Z',
        age_days: 2,
      }),
      demo({
        name: 'largest_oldest.dem',
        rel_path: 'replays/largest_oldest.dem',
        size_bytes: 600 * 1024 * 1024,
        mod_time: '2026-07-01T12:00:00Z',
        age_days: 100,
      }),
      demo({
        name: 'smallest_mid.dem',
        rel_path: 'csgo/smallest_mid.dem',
        size_bytes: 50 * 1024 * 1024,
        mod_time: '2026-09-01T12:00:00Z',
        age_days: 40,
      }),
    ]
    wailsMocks.scanDemoFiles.mockResolvedValue(makeReport(items))

    const wrapper = mount(DemoInspectorModal, { props: { visible: true } })
    await flushPromises()

    const names = () =>
      queryBodyAll('[data-testid="demo-item-row"] .demo-name').map((el) => el.textContent?.trim())

    // 默认按大小降序
    expect(names()).toEqual(['largest_oldest.dem', 'medium_newest.dem', 'smallest_mid.dem'])

    // 再点按大小 → 升序
    queryBody('[data-testid="sort-by-size"]')?.click()
    await wrapper.vm.$nextTick()
    expect(names()).toEqual(['smallest_mid.dem', 'medium_newest.dem', 'largest_oldest.dem'])

    // 切换按时间 → 降序（最新在前）
    queryBody('[data-testid="sort-by-date"]')?.click()
    await wrapper.vm.$nextTick()
    expect(names()).toEqual(['medium_newest.dem', 'smallest_mid.dem', 'largest_oldest.dem'])

    // 再点按时间 → 升序（最旧在前）
    queryBody('[data-testid="sort-by-date"]')?.click()
    await wrapper.vm.$nextTick()
    expect(names()).toEqual(['largest_oldest.dem', 'smallest_mid.dem', 'medium_newest.dem'])

    wrapper.unmount()
  })

  it('快捷勾选：超过 30 天 / 超过 90 天 / 最大的 5 个 / 全选', async () => {
    const items = [
      demo({ name: 'd1.dem', rel_path: 'replays/d1.dem', size_bytes: 600 * 1024 * 1024, age_days: 5 }),
      demo({ name: 'd2.dem', rel_path: 'replays/d2.dem', size_bytes: 500 * 1024 * 1024, age_days: 35 }),
      demo({ name: 'd3.dem', rel_path: 'replays/d3.dem', size_bytes: 400 * 1024 * 1024, age_days: 95 }),
      demo({ name: 'd4.dem', rel_path: 'replays/d4.dem', size_bytes: 300 * 1024 * 1024, age_days: 120 }),
      demo({ name: 'd5.dem', rel_path: 'replays/d5.dem', size_bytes: 200 * 1024 * 1024, age_days: 15 }),
      demo({ name: 'd6.dem', rel_path: 'csgo/d6.dem', size_bytes: 100 * 1024 * 1024, age_days: 45 }),
    ]
    wailsMocks.scanDemoFiles.mockResolvedValue(makeReport(items))

    const wrapper = mount(DemoInspectorModal, { props: { visible: true } })
    await flushPromises()

    const checkedNames = () =>
      queryBodyAll('[data-testid="demo-item-row"]')
        .filter((row) => (row.querySelector('input[type="checkbox"]') as HTMLInputElement)?.checked)
        .map((row) => row.querySelector('.demo-name')?.textContent?.trim())

    queryBody('[data-testid="quick-select-30d"]')?.click()
    await wrapper.vm.$nextTick()
    expect(checkedNames()).toEqual(['d2.dem', 'd3.dem', 'd4.dem', 'd6.dem'])

    queryBody('[data-testid="quick-select-90d"]')?.click()
    await wrapper.vm.$nextTick()
    expect(checkedNames()).toEqual(['d3.dem', 'd4.dem'])

    queryBody('[data-testid="quick-select-top5"]')?.click()
    await wrapper.vm.$nextTick()
    expect(checkedNames()).toEqual(['d1.dem', 'd2.dem', 'd3.dem', 'd4.dem', 'd5.dem'])

    queryBody('[data-testid="quick-select-all"]')?.click()
    await wrapper.vm.$nextTick()
    expect(checkedNames()).toHaveLength(6)

    // 再次点击取消全选
    queryBody('[data-testid="quick-select-all"]')?.click()
    await wrapper.vm.$nextTick()
    expect(checkedNames()).toHaveLength(0)

    wrapper.unmount()
  })

  it('删除选中先弹明确确认框（含数量与体积），确认后删除、展示结果并重新扫描', async () => {
    const items = [
      demo({
        name: 'old_match.dem',
        rel_path: 'replays/old_match.dem',
        size_bytes: 400 * 1024 * 1024,
        has_info_sidecar: true,
        info_size_bytes: 2 * 1024 * 1024,
        age_days: 95,
      }),
      demo({
        name: 'keep_match.dem',
        rel_path: 'replays/keep_match.dem',
        size_bytes: 100 * 1024 * 1024,
        age_days: 3,
      }),
    ]
    wailsMocks.scanDemoFiles
      .mockResolvedValueOnce(makeReport(items))
      .mockResolvedValueOnce(makeReport([items[1]]))
    wailsMocks.deleteDemoFiles.mockResolvedValue({
      deleted_count: 1,
      sidecars_deleted: 1,
      freed_bytes: 402 * 1024 * 1024,
      skipped_symlinks: 0,
      deleted_rel_paths: ['replays/old_match.dem'],
      skipped_rel_paths: [],
      failed_rel_paths: [],
    })

    const wrapper = mount(DemoInspectorModal, { props: { visible: true } })
    await flushPromises()

    // 勾选 90 天以上录像并点删除
    queryBody('[data-testid="quick-select-90d"]')?.click()
    await wrapper.vm.$nextTick()
    queryBody('[data-testid="btn-delete-selected-demos"]')?.click()
    await wrapper.vm.$nextTick()

    // 确认框必须明确写出数量和体积
    const confirmBox = queryBody('.confirm-modal-box')
    expect(confirmBox).not.toBeNull()
    expect(confirmBox?.textContent).toContain('1 个录像')
    expect(confirmBox?.textContent).toContain('402 MB')

    // 按一次 Esc 只关闭确认框，不关闭录像弹窗，也不触发删除
    pressEscape()
    await wrapper.vm.$nextTick()
    expect(queryBody('.confirm-modal-box')).toBeNull()
    expect(wrapper.emitted('close')).toBeUndefined()
    expect(wailsMocks.deleteDemoFiles).not.toHaveBeenCalled()

    // 重新打开确认框并点击确认删除
    queryBody('[data-testid="btn-delete-selected-demos"]')?.click()
    await wrapper.vm.$nextTick()
    queryBody('.confirm-modal-box .btn-danger')?.click()
    await flushPromises()

    expect(wailsMocks.deleteDemoFiles).toHaveBeenCalledWith(['replays/old_match.dem'])
    expect(wailsMocks.scanDemoFiles).toHaveBeenCalledTimes(2)

    const resultBanner = queryBody('[data-testid="demo-delete-result"]')
    expect(resultBanner?.textContent).toContain('已删除 1 个录像')
    expect(resultBanner?.textContent).toContain('1 个 .info')
    expect(resultBanner?.textContent).toContain('402 MB')

    // 重扫后仅剩 keep_match.dem
    expect(queryBodyAll('[data-testid="demo-item-row"]')).toHaveLength(1)

    // 再次按 Esc 关闭录像弹窗
    pressEscape()
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('close')).toHaveLength(1)

    wrapper.unmount()
  })

  it('部分删除失败时在结果横幅展示失败数与失败项', async () => {
    const items = [demo({ name: 'locked.dem', rel_path: 'replays/locked.dem', age_days: 40 })]
    wailsMocks.scanDemoFiles.mockResolvedValue(makeReport(items))
    wailsMocks.deleteDemoFiles.mockResolvedValue({
      deleted_count: 0,
      sidecars_deleted: 0,
      freed_bytes: 0,
      skipped_symlinks: 0,
      deleted_rel_paths: [],
      skipped_rel_paths: [],
      failed_rel_paths: ['replays/locked.dem: file in use'],
    })

    const wrapper = mount(DemoInspectorModal, { props: { visible: true } })
    await flushPromises()

    queryBody('[data-testid="quick-select-all"]')?.click()
    await wrapper.vm.$nextTick()
    queryBody('[data-testid="btn-delete-selected-demos"]')?.click()
    await wrapper.vm.$nextTick()
    queryBody('.confirm-modal-box .btn-danger')?.click()
    await flushPromises()

    const banner = queryBody('[data-testid="demo-delete-result"]')
    expect(banner?.textContent).toContain('1 个删除失败')
    expect(banner?.textContent).toContain('replays/locked.dem: file in use')

    wrapper.unmount()
  })

  it('打开录像文件夹调用 openDemoFolder，失败时展示错误提示', async () => {
    wailsMocks.scanDemoFiles.mockResolvedValue(makeReport([]))
    wailsMocks.openDemoFolder.mockResolvedValueOnce(undefined).mockRejectedValueOnce(new Error('目录不存在'))

    const wrapper = mount(DemoInspectorModal, { props: { visible: true } })
    await flushPromises()

    queryBody('[data-testid="btn-open-demo-folder"]')?.click()
    await flushPromises()
    expect(wailsMocks.openDemoFolder).toHaveBeenCalledTimes(1)
    expect(queryBody('[data-testid="demo-error-banner"]')).toBeNull()

    queryBody('[data-testid="btn-open-demo-folder"]')?.click()
    await flushPromises()
    expect(queryBody('[data-testid="demo-error-banner"]')?.textContent).toContain('目录不存在')

    wrapper.unmount()
  })

  it('无录像时显示空状态，扫描失败（未配置 CS2 路径）显示错误引导状态', async () => {
    wailsMocks.scanDemoFiles.mockResolvedValueOnce(makeReport([]))

    const wrapper = mount(DemoInspectorModal, { props: { visible: true } })
    await flushPromises()

    expect(queryBody('[data-testid="demo-empty-state"]')?.textContent).toContain('没有找到 .dem 录像文件')
    expect(queryBody('[data-testid="btn-delete-selected-demos"]')?.hasAttribute('disabled')).toBe(true)

    // 模拟未配置 CS2 路径导致扫描失败
    wailsMocks.scanDemoFiles.mockRejectedValueOnce(new Error('CS2 CFG 目录未配置'))
    queryBody('[data-testid="btn-rescan-demos"]')?.click()
    await flushPromises()

    const errBox = queryBody('[data-testid="demo-error-state"]')
    expect(errBox?.textContent).toContain('未找到 CS2 录像目录')
    expect(errBox?.textContent).toContain('CS2 CFG 目录未配置')

    wrapper.unmount()
  })

  it('扫描进行中持有休眠保护锁，结束后自动释放', async () => {
    let resolveScan!: (report: DemoScanReport) => void
    wailsMocks.scanDemoFiles.mockImplementation(
      () =>
        new Promise<DemoScanReport>((resolve) => {
          resolveScan = resolve
        }),
    )

    const wrapper = mount(DemoInspectorModal, { props: { visible: true } })
    await flushPromises()
    expect(isHibernationBlocked.value).toBe(true)

    resolveScan(makeReport([]))
    await flushPromises()
    expect(isHibernationBlocked.value).toBe(false)

    wrapper.unmount()
  })

  it('CS2 正在运行时删除录像弹出二次警告确认：取消则中止删除，确认则继续执行', async () => {
    const items = [
      demo({
        name: 'live_match.dem',
        rel_path: 'replays/live_match.dem',
        size_bytes: 250 * 1024 * 1024,
        age_days: 40,
      }),
    ]
    wailsMocks.scanDemoFiles
      .mockResolvedValueOnce(makeReport(items))
      .mockResolvedValueOnce(makeReport([]))
    wailsMocks.isCS2Running.mockResolvedValue(true)
    wailsMocks.deleteDemoFiles.mockResolvedValue({
      deleted_count: 1,
      sidecars_deleted: 0,
      freed_bytes: 250 * 1024 * 1024,
      skipped_symlinks: 0,
      deleted_rel_paths: ['replays/live_match.dem'],
      skipped_rel_paths: [],
      failed_rel_paths: [],
    })

    const wrapper = mount(DemoInspectorModal, { props: { visible: true } })
    await flushPromises()

    // 勾选录像并点击删除 → 第一层删除确认框
    queryBody('[data-testid="quick-select-all"]')?.click()
    await wrapper.vm.$nextTick()
    queryBody('[data-testid="btn-delete-selected-demos"]')?.click()
    await wrapper.vm.$nextTick()
    expect(queryBody('.confirm-modal-box')?.textContent).toContain('确认删除选中的录像')

    // 确认删除后触发 CS2 运行守卫二次警告框
    queryBody('.confirm-modal-box .btn-danger')?.click()
    await flushPromises()
    expect(wailsMocks.isCS2Running).toHaveBeenCalledTimes(1)
    expect(wailsMocks.deleteDemoFiles).not.toHaveBeenCalled()
    expect(queryBody('.confirm-modal-box')?.textContent).toContain('检测到 CS2 正在运行')

    // 点击取消 → 中止删除，保留勾选
    queryBody('.confirm-modal-box .btn-cancel')?.click()
    await flushPromises()
    expect(wailsMocks.deleteDemoFiles).not.toHaveBeenCalled()
    expect(queryBody('.confirm-modal-box')).toBeNull()

    // 再次发起删除并确认两层弹窗 → 执行删除并重新扫描
    queryBody('[data-testid="btn-delete-selected-demos"]')?.click()
    await wrapper.vm.$nextTick()
    queryBody('.confirm-modal-box .btn-danger')?.click()
    await flushPromises()
    expect(queryBody('.confirm-modal-box')?.textContent).toContain('检测到 CS2 正在运行')

    queryBody('.confirm-modal-box .btn-danger')?.click()
    await flushPromises()
    expect(wailsMocks.deleteDemoFiles).toHaveBeenCalledWith(['replays/live_match.dem'])
    expect(wailsMocks.scanDemoFiles).toHaveBeenCalledTimes(2)

    wrapper.unmount()
  })
})
