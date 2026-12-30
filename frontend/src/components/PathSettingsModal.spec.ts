import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import type { AppSettings } from '../types'

/**
 * 路径设置弹窗：重点验证「CS2 安装目录」这条新增项。
 * 留空 = 自动探测，这个契约靠测试锁住，免得以后被改成「空值也写一次」。
 */
const h = vi.hoisted(() => ({
  getSteamPath: vi.fn(async () => 'C:/Steam'),
  getBackupPath: vi.fn(async () => 'D:/backup'),
  getCS2Path: vi.fn(async () => ''),
  setSteamPath: vi.fn(async () => undefined),
  setBackupPath: vi.fn(async () => undefined),
  setCS2Path: vi.fn(async () => undefined),
  selectSteamDirectory: vi.fn(async () => ''),
  selectBackupDirectory: vi.fn(async () => ''),
  selectCS2Directory: vi.fn(async () => ''),
  detectSteamPath: vi.fn(async () => ''),
  openPathInExplorer: vi.fn(async () => undefined),
  getBackupRetention: vi.fn(async () => 10),
  setBackupRetention: vi.fn(async () => undefined),
  getAppSettings: vi.fn(async (): Promise<AppSettings> => ({
    auto_start: false,
    minimize_to_tray: true,
    sniff_changes: true,
    auto_backup_on_cs2_exit: true,
    launch_cs2_after_switch: false,
    cs2_launch_server: '',
  })),
  saveAppSettings: vi.fn(async () => undefined),
  exportDiagnosticBundle: vi.fn(async () => 'C:/Exports/diag.zip'),
  checkForUpdates: vi.fn(async () => ({
    current_version: '2.3.0',
    latest_version: 'v2.4.0',
    has_update: true,
    release_url: 'https://github.com/mu1T/cs2backup111123/releases/tag/v2.4.0',
    release_name: 'v2.4.0',
    published_at: '2026-12-30T10:00:00Z',
    notes_summary: '新增功能说明',
  })),
  openReleasePage: vi.fn(async () => undefined),
}))

vi.mock('../utils/wails', () => ({
  getSteamPath: h.getSteamPath,
  getBackupPath: h.getBackupPath,
  getCS2Path: h.getCS2Path,
  setSteamPath: h.setSteamPath,
  setBackupPath: h.setBackupPath,
  setCS2Path: h.setCS2Path,
  selectSteamDirectory: h.selectSteamDirectory,
  selectBackupDirectory: h.selectBackupDirectory,
  selectCS2Directory: h.selectCS2Directory,
  detectSteamPath: h.detectSteamPath,
  openPathInExplorer: h.openPathInExplorer,
  getBackupRetention: h.getBackupRetention,
  setBackupRetention: h.setBackupRetention,
  getAppSettings: h.getAppSettings,
  saveAppSettings: h.saveAppSettings,
  exportDiagnosticBundle: h.exportDiagnosticBundle,
  checkForUpdates: h.checkForUpdates,
  openReleasePage: h.openReleasePage,
}))

import PathSettingsModal from './PathSettingsModal.vue'

const mountModal = (props: Record<string, unknown> = {}) =>
  mount(PathSettingsModal, {
    props: {
      visible: true,
      steamPath: 'C:/Steam',
      backupPath: 'D:/backup',
      cs2Path: '',
      ...props,
    },
    global: { stubs: { Teleport: true } },
  })

describe('PathSettingsModal 的 CS2 目录项', () => {
  beforeEach(() => {
    Object.values(h).forEach((fn) => fn.mockClear())
  })

  it('渲染出三行：Steam / CS2 / 备份仓库', async () => {
    const wrapper = mountModal()
    await flushPromises()
    const labels = wrapper.findAll('.setting-row .label-text').map((n) => n.text())
    expect(labels).toEqual(['Steam 安装目录', 'CS2 安装目录', '备份仓库目录'])
    wrapper.unmount()
  })

  it('说明里写清了「留空则自动查找」', async () => {
    const wrapper = mountModal()
    await flushPromises()
    const hint = wrapper.findAll('.setting-row .label-hint')[1].text()
    expect(hint).toContain('留空则自动查找')
    wrapper.unmount()
  })

  it('填了 CS2 目录就写回后端', async () => {
    const wrapper = mountModal()
    await flushPromises()
    await wrapper.findAll('.setting-row input')[1].setValue('E:/CS2')
    await wrapper.find('.dialog-footer .btn-primary').trigger('click')
    await flushPromises()
    expect(h.setCS2Path).toHaveBeenCalledWith('E:/CS2')
    wrapper.unmount()
  })

  it('点「自动」清空后保存，传的是空串（恢复自动探测）', async () => {
    const wrapper = mountModal({ cs2Path: 'E:/CS2' })
    await flushPromises()
    // 第二行的「自动」按钮
    const autoBtn = wrapper.findAll('.setting-row')[1].findAll('.control-actions button')[1]
    await autoBtn.trigger('click')
    await wrapper.find('.dialog-footer .btn-primary').trigger('click')
    await flushPromises()
    expect(h.setCS2Path).toHaveBeenCalledWith('')
    wrapper.unmount()
  })

  it('没改动就不重复写', async () => {
    const wrapper = mountModal({ cs2Path: 'E:/CS2' })
    await flushPromises()
    await wrapper.find('.dialog-footer .btn-primary').trigger('click')
    await flushPromises()
    expect(h.setCS2Path).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('浏览按钮把选中的目录填进输入框', async () => {
    h.selectCS2Directory.mockResolvedValueOnce('E:/CS2/game/csgo/cfg')
    const wrapper = mountModal()
    await flushPromises()
    const browseBtn = wrapper.findAll('.setting-row')[1].findAll('.control-actions button')[0]
    await browseBtn.trigger('click')
    await flushPromises()
    const input = wrapper.findAll('.setting-row input')[1].element as HTMLInputElement
    expect(input.value).toBe('E:/CS2/game/csgo/cfg')
    wrapper.unmount()
  })
})

describe('PathSettingsModal 的历史快照保留上限', () => {
  beforeEach(() => {
    Object.values(h).forEach((fn) => fn.mockClear())
    h.getBackupRetention.mockResolvedValue(10)
  })

  it('位于备份仓库目录设置区块下方，不在 CS2 安装目录区块内，且标注「0 表示不自动清理」', async () => {
    const wrapper = mountModal()
    await flushPromises()
    const rows = wrapper.findAll('.setting-row')
    const cs2Row = rows[1]
    const backupRow = rows[2]

    expect(cs2Row.find('input[type="number"]').exists()).toBe(false)
    const retentionInput = backupRow.find('input[type="number"]')
    expect(retentionInput.exists()).toBe(true)
    expect(retentionInput.attributes('min')).toBe('0')
    expect(backupRow.text()).toContain('0 表示不自动清理')
    wrapper.unmount()
  })

  it('后端返回 0 时正确回显 0（不重置为 10），重新打开弹窗也保持回显 0', async () => {
    h.getBackupRetention.mockResolvedValue(0)
    const wrapper = mountModal({ visible: true })
    await flushPromises()

    const retentionEl = wrapper.find('input[type="number"]').element as HTMLInputElement
    expect(retentionEl.value).toBe('0')

    await wrapper.setProps({ visible: false })
    await wrapper.setProps({ visible: true })
    await flushPromises()

    const reopenedEl = wrapper.find('input[type="number"]').element as HTMLInputElement
    expect(reopenedEl.value).toBe('0')
    wrapper.unmount()
  })

  it('输入 0 并点击保存时向后端提交 0', async () => {
    h.getBackupRetention.mockResolvedValue(10)
    const wrapper = mountModal()
    await flushPromises()

    const retentionInput = wrapper.find('input[type="number"]')
    await retentionInput.setValue('0')
    await wrapper.find('.dialog-footer .btn-primary').trigger('click')
    await flushPromises()

    expect(h.setBackupRetention).toHaveBeenCalledWith(0)
    wrapper.unmount()
  })

  it('保留上限超出 0~100 范围（如 -5 或 200）时阻止保存并展示校验错误，不写入后端', async () => {
    for (const invalidVal of ['-5', '200']) {
      h.setBackupRetention.mockClear()
      const wrapper = mountModal()
      await flushPromises()

      const retentionInput = wrapper.find('input[type="number"]')
      await retentionInput.setValue(invalidVal)
      await wrapper.find('.dialog-footer .btn-primary').trigger('click')
      await flushPromises()

      expect(h.setBackupRetention).not.toHaveBeenCalled()
      expect(wrapper.emitted('close')).toBeFalsy()
      expect(wrapper.text()).toContain('0 到 100')
      wrapper.unmount()
    }
  })

  it('部分路径保存成功但后续 CS2 路径校验失败时，更新已落盘项基线并通知父组件同步，不留脏状态', async () => {
    h.setSteamPath.mockResolvedValueOnce(undefined)
    h.setBackupPath.mockResolvedValueOnce(undefined)
    h.setCS2Path.mockRejectedValueOnce(new Error('无效的 CS2 目录'))

    const wrapper = mountModal()
    await flushPromises()

    const inputs = wrapper.findAll('.setting-row input[type="text"]')
    await inputs[0].setValue('D:/SteamNew')
    await inputs[1].setValue('Z:/BadCS2')
    await inputs[2].setValue('E:/BackupNew')

    await wrapper.find('.dialog-footer .btn-primary').trigger('click')
    await flushPromises()

    // 弹窗保持打开并提示错误
    expect(wrapper.emitted('close')).toBeFalsy()
    expect(wrapper.text()).toContain('无效的 CS2 目录')

    // 但已落盘的 Steam/Backup 必须立刻通知父组件刷新，且下次保存不再重复提交
    expect(wrapper.emitted('saved')?.[0]?.[0]).toMatchObject({
      steamPath: 'D:/SteamNew',
      backupPath: 'E:/BackupNew',
      cs2Path: '',
      pathsChanged: true,
    })

    h.setSteamPath.mockClear()
    h.setBackupPath.mockClear()
    h.setCS2Path.mockResolvedValueOnce(undefined)

    await inputs[1].setValue('E:/GoodCS2')
    await wrapper.find('.dialog-footer .btn-primary').trigger('click')
    await flushPromises()

    expect(h.setSteamPath).not.toHaveBeenCalled()
    expect(h.setBackupPath).not.toHaveBeenCalled()
    expect(h.setCS2Path).toHaveBeenCalledWith('E:/GoodCS2')
    expect(wrapper.emitted('close')).toBeTruthy()
    wrapper.unmount()
  })
})

describe('PathSettingsModal 统一应用与后台设置', () => {
  beforeEach(() => {
    Object.values(h).forEach((fn) => fn.mockClear())
    h.getSteamPath.mockResolvedValue('C:/Steam')
    h.getBackupPath.mockResolvedValue('D:/backup')
    h.getCS2Path.mockResolvedValue('')
    h.getBackupRetention.mockResolvedValue(10)
    h.getAppSettings.mockResolvedValue({
      auto_start: false,
      minimize_to_tray: true,
      sniff_changes: true,
      auto_backup_on_cs2_exit: true,
    })
    h.saveAppSettings.mockResolvedValue(undefined)
  })

  it('autoLoadPaths 为 true 时自动加载路径与四项应用开关，两个子页签独立不混排，并统一保存', async () => {
    const wrapper = mount(PathSettingsModal, {
      props: {
        visible: true,
        autoLoadPaths: true,
        initialTab: 'general',
      },
      global: { stubs: { Teleport: true } },
    })
    await flushPromises()

    expect(h.getSteamPath).toHaveBeenCalledTimes(1)
    expect(h.getBackupPath).toHaveBeenCalledTimes(1)
    expect(h.getCS2Path).toHaveBeenCalledTimes(1)
    expect(h.getAppSettings).toHaveBeenCalledTimes(1)

    // 常规设置页签下展示四项开关（含「CS2 退出时自动静默备份」默认开启），不混入路径输入框
    expect(wrapper.find('[data-testid="toggle-auto-start"]').exists()).toBe(true)
    const autoExitToggle = wrapper.find('[data-testid="toggle-auto-backup-on-cs2-exit"]')
    expect(autoExitToggle.exists()).toBe(true)
    expect((autoExitToggle.element as HTMLInputElement).checked).toBe(true)
    expect(wrapper.text()).toContain('CS2 退出时自动静默备份')
    expect(wrapper.findAll('.setting-row')).toHaveLength(0)

    await wrapper.find('[data-testid="toggle-auto-start"]').setValue(true)
    await wrapper.find('[data-testid="toggle-minimize-to-tray"]').setValue(false)
    await wrapper.find('[data-testid="toggle-sniff-changes"]').setValue(false)
    await autoExitToggle.setValue(false)

    // 切到路径设置页签后，展示三条路径且不混入常规开关
    await wrapper.find('[data-testid="tab-paths"]').trigger('click')
    expect(wrapper.find('[data-testid="toggle-auto-start"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="toggle-auto-backup-on-cs2-exit"]').exists()).toBe(false)
    expect(wrapper.findAll('.setting-row .label-text').map((n) => n.text())).toEqual([
      'Steam 安装目录',
      'CS2 安装目录',
      '备份仓库目录',
    ])

    await wrapper.find('[data-testid="save-settings"]').trigger('click')
    await flushPromises()

    expect(h.saveAppSettings).toHaveBeenCalledWith({
      auto_start: true,
      minimize_to_tray: false,
      sniff_changes: false,
      auto_backup_on_cs2_exit: false,
      launch_cs2_after_switch: false,
      cs2_launch_server: '',
    })
    expect(wrapper.emitted('saved')?.[0]?.[0]).toEqual({
      steamPath: 'C:/Steam',
      backupPath: 'D:/backup',
      cs2Path: '',
      appSettings: {
        auto_start: true,
        minimize_to_tray: false,
        sniff_changes: false,
        auto_backup_on_cs2_exit: false,
        launch_cs2_after_switch: false,
        cs2_launch_server: '',
      },
      pathsChanged: false,
    })
    wrapper.unmount()
  })

  it('未配置路径时在常规设置页签仍可直接保存应用开关，不被隐藏页签拦截', async () => {
    h.getSteamPath.mockResolvedValue('')
    h.getBackupPath.mockResolvedValue('')
    const wrapper = mount(PathSettingsModal, {
      props: {
        visible: true,
        autoLoadPaths: true,
        initialTab: 'general',
      },
      global: { stubs: { Teleport: true } },
    })
    await flushPromises()

    await wrapper.find('[data-testid="toggle-auto-start"]').setValue(true)
    await wrapper.find('[data-testid="save-settings"]').trigger('click')
    await flushPromises()

    expect(h.saveAppSettings).toHaveBeenCalledWith({
      auto_start: true,
      minimize_to_tray: true,
      sniff_changes: true,
      auto_backup_on_cs2_exit: true,
      launch_cs2_after_switch: false,
      cs2_launch_server: '',
    })
    expect(h.setBackupRetention).not.toHaveBeenCalled()
    expect(wrapper.emitted('saved')?.[0]?.[0]).toMatchObject({ pathsChanged: false })
    wrapper.unmount()
  })

  it('仅切换「CS2 退出时自动静默备份」即可持久化保存，不会误触路径或保留上限写入', async () => {
    const wrapper = mount(PathSettingsModal, {
      props: {
        visible: true,
        autoLoadPaths: true,
        initialTab: 'general',
      },
      global: { stubs: { Teleport: true } },
    })
    await flushPromises()

    await wrapper.find('[data-testid="toggle-auto-backup-on-cs2-exit"]').setValue(false)
    await wrapper.find('[data-testid="save-settings"]').trigger('click')
    await flushPromises()

    expect(h.saveAppSettings).toHaveBeenCalledWith({
      auto_start: false,
      minimize_to_tray: true,
      sniff_changes: true,
      auto_backup_on_cs2_exit: false,
      launch_cs2_after_switch: false,
      cs2_launch_server: '',
    })
    expect(h.setSteamPath).not.toHaveBeenCalled()
    expect(h.setBackupPath).not.toHaveBeenCalled()
    expect(h.setBackupRetention).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('支持配置切号默认启动 CS2（国服/国际服）、导出脱敏诊断包以及轻量检查 GitHub 新版', async () => {
    const wrapper = mount(PathSettingsModal, {
      props: {
        visible: true,
        autoLoadPaths: true,
        initialTab: 'general',
        appVersion: '2.3.0',
      },
      global: { stubs: { Teleport: true } },
    })
    await flushPromises()

    // Toggle launch CS2 after switch and choose perfectworld
    await wrapper.get('[data-testid="toggle-launch-cs2-after-switch"]').setValue(true)
    await wrapper.get('[data-testid="select-cs2-launch-server"]').setValue('perfectworld')

    // Export diagnostic bundle
    await wrapper.get('[data-testid="btn-export-diagnostics"]').trigger('click')
    await flushPromises()
    expect(h.exportDiagnosticBundle).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('C:/Exports/diag.zip')

    // Lightweight GitHub update check + open release page
    await wrapper.get('[data-testid="btn-check-updates"]').trigger('click')
    await flushPromises()
    expect(h.checkForUpdates).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-testid="update-check-result"]').text()).toContain('v2.4.0')

    await wrapper.get('[data-testid="btn-open-release"]').trigger('click')
    await flushPromises()
    expect(h.openReleasePage).toHaveBeenCalledWith('https://github.com/mu1T/cs2backup111123/releases/tag/v2.4.0')

    // Save persists launch_cs2_after_switch and cs2_launch_server
    await wrapper.get('[data-testid="save-settings"]').trigger('click')
    await flushPromises()
    expect(h.saveAppSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        launch_cs2_after_switch: true,
        cs2_launch_server: 'perfectworld',
      }),
    )
    wrapper.unmount()
  })

  it('仅修改路径而未动应用开关时，不重复调用 saveAppSettings', async () => {
    const wrapper = mountModal()
    await flushPromises()

    await wrapper.find('.dialog-footer .btn-primary').trigger('click')
    await flushPromises()

    expect(h.saveAppSettings).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})
