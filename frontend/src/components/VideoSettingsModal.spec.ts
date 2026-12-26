import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'

const h = vi.hoisted(() => ({
  getVideoSettings: vi.fn(),
  getDisplayModes: vi.fn(),
  saveVideoSettings: vi.fn(),
  selectVideoConfigFile: vi.fn(),
  importVideoPreset: vi.fn(),
  saveAsVideoPreset: vi.fn(),
  getVideoPresets: vi.fn(),
  applyVideoPreset: vi.fn(),
}))

vi.mock('../utils/wails', () => h)

import VideoSettingsModal from './VideoSettingsModal.vue'

const mountModal = () =>
  mount(VideoSettingsModal, {
    props: {
      visible: true,
      accountId: '123456',
      username: 'PlayerOne',
    },
    global: {
      stubs: {
        Teleport: true,
      },
    },
  })

describe('VideoSettingsModal 画质与预设逻辑', () => {
  beforeEach(() => {
    Object.values(h).forEach((fn) => fn.mockReset())
    h.getVideoSettings.mockResolvedValue({
      file_path: 'C:/Steam/userdata/123456/730/local/cfg/cs2_video.txt',
      read_only: false,
      settings: {
        'setting.defaultres': '1280',
        'setting.defaultresheight': '960',
        'setting.aspectratiomode': '0',
        'setting.refreshrate_numerator': '240000',
        'setting.refreshrate_denominator': '1000',
      },
    })
    h.getDisplayModes.mockResolvedValue([
      { width: 1920, height: 1080, refresh_rate: 240 },
      { width: 1920, height: 1080, refresh_rate: 144 },
    ])
    h.getVideoPresets.mockResolvedValue([
      {
        id: 'p-240',
        name: '240Hz 竞技',
        is_default: true,
        settings: {
          'setting.defaultres': '1280',
          'setting.defaultresheight': '960',
          'setting.refreshrate_numerator': '240000',
          'setting.refreshrate_denominator': '1000',
        },
      },
      {
        id: 'p-144',
        name: '144Hz 省电',
        is_default: false,
        settings: {
          'setting.defaultres': '1920',
          'setting.defaultresheight': '1080',
          'setting.refreshrate_numerator': '144000',
          'setting.refreshrate_denominator': '1000',
        },
      },
    ])
    h.saveVideoSettings.mockResolvedValue(undefined)
    h.saveAsVideoPreset.mockResolvedValue({
      id: 'p-new',
      name: '新画质预设',
      is_default: false,
      settings: {},
    })
  })

  it('刷新率从固定档切回「自动 (auto)」时应清零 refreshrate_numerator/denominator', async () => {
    const wrapper = mountModal()
    await flushPromises()

    const selects = wrapper.findAll('.winui-settings-card select.winui-select')
    // 0: 分辨率, 1: 宽高比, 2: 显示模式, 3: 刷新率
    const hzSelect = selects[3]
    expect((hzSelect.element as HTMLSelectElement).value).toBe('240')

    await hzSelect.setValue('auto')
    await flushPromises()

    // Click primary save button in footer
    await wrapper.find('.winui-dialog-footer .btn-primary').trigger('click')
    await flushPromises()

    expect(h.saveVideoSettings).toHaveBeenCalledTimes(1)
    const savedSettings = h.saveVideoSettings.mock.calls[0][1]
    expect(savedSettings['setting.refreshrate_numerator']).toBe('0')
    expect(savedSettings['setting.refreshrate_denominator']).toBe('0')

    wrapper.unmount()
  })

  it('切换已有画质预设时应同步更新刷新率下拉值', async () => {
    const wrapper = mountModal()
    await flushPromises()

    const hzSelect = wrapper.findAll('.winui-settings-card select.winui-select')[3]
    expect((hzSelect.element as HTMLSelectElement).value).toBe('240')

    const presetSelect = wrapper.find('select.winui-select-compact')
    await presetSelect.setValue('p-144')
    await flushPromises()

    expect((hzSelect.element as HTMLSelectElement).value).toBe('144')
    wrapper.unmount()
  })

  it('「存为新预设」前应先将弹窗内刚调好的参数落盘，避免读到旧磁盘配置', async () => {
    const wrapper = mountModal()
    await flushPromises()

    // Change resolution to 1920x1080 in modal without clicking footer Save first
    const resSelect = wrapper.findAll('.winui-settings-card select.winui-select')[0]
    await resSelect.setValue('1920x1080')
    await flushPromises()

    // Open inline "存为新预设" form
    const savePresetToggle = wrapper.findAll('.preset-aux-actions .btn-aux')[1]
    await savePresetToggle.trigger('click')
    await flushPromises()

    await wrapper.find('.inline-name-input').setValue('新画质预设')
    await wrapper.find('.inline-save-row .btn-primary').trigger('click')
    await flushPromises()

    // saveVideoSettings must be called BEFORE saveAsVideoPreset with the edited 1920x1080 settings
    expect(h.saveVideoSettings).toHaveBeenCalledTimes(1)
    expect(h.saveVideoSettings.mock.calls[0][1]).toMatchObject({
      'setting.defaultres': '1920',
      'setting.defaultresheight': '1080',
    })
    expect(h.saveAsVideoPreset).toHaveBeenCalledWith('123456', '新画质预设', false)
    expect(h.saveVideoSettings.mock.invocationCallOrder[0]).toBeLessThan(
      h.saveAsVideoPreset.mock.invocationCallOrder[0]
    )

    wrapper.unmount()
  })
})
