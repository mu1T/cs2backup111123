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
  setDefaultVideoPreset: vi.fn(),
  deleteVideoPreset: vi.fn(),
  isCS2Running: vi.fn(),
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
    h.setDefaultVideoPreset.mockResolvedValue(undefined)
    h.deleteVideoPreset.mockResolvedValue(undefined)
    h.isCS2Running.mockResolvedValue(false)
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

  describe('预设管理：设为默认 / 删除预设', () => {
    it('选中默认预设时展示「当前默认」标识；切到非默认预设时可点击「设为默认」并触发 saved 与列表刷新', async () => {
      const wrapper = mountModal()
      await flushPromises()

      // 初始自动选中默认预设 p-240
      expect(wrapper.find('[data-testid="preset-default-badge"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="set-default-preset-btn"]').exists()).toBe(false)

      // 切到非默认预设 p-144
      const presetSelect = wrapper.find('select.winui-select-compact')
      await presetSelect.setValue('p-144')
      await flushPromises()

      const setDefBtn = wrapper.find('[data-testid="set-default-preset-btn"]')
      expect(setDefBtn.exists()).toBe(true)

      h.getVideoPresets.mockResolvedValueOnce([
        { id: 'p-240', name: '240Hz 竞技', is_default: false, settings: {} },
        { id: 'p-144', name: '144Hz 省电', is_default: true, settings: {} },
      ])

      await setDefBtn.trigger('click')
      await flushPromises()

      expect(h.setDefaultVideoPreset).toHaveBeenCalledWith('p-144')
      expect(wrapper.emitted('saved')).toBeTruthy()
      expect(wrapper.find('[data-testid="preset-default-badge"]').exists()).toBe(true)

      wrapper.unmount()
    })

    it('点击「删除」先弹确认框；取消不删，确认后调用 deleteVideoPreset 并刷新预设列表', async () => {
      const wrapper = mountModal()
      await flushPromises()

      const presetSelect = wrapper.find('select.winui-select-compact')
      await presetSelect.setValue('p-144')
      await flushPromises()

      const deleteBtn = wrapper.find('[data-testid="delete-preset-btn"]')
      expect(deleteBtn.exists()).toBe(true)

      // 第一次点删除 -> 弹确认框 -> 点取消
      await deleteBtn.trigger('click')
      await flushPromises()
      expect(h.deleteVideoPreset).not.toHaveBeenCalled()
      expect(wrapper.find('.confirm-modal-box').exists()).toBe(true)

      await wrapper.find('.confirm-modal-box .btn-cancel').trigger('click')
      await flushPromises()
      expect(h.deleteVideoPreset).not.toHaveBeenCalled()

      // 第二次点删除 -> 点确认
      h.getVideoPresets.mockResolvedValueOnce([
        { id: 'p-240', name: '240Hz 竞技', is_default: true, settings: {} },
      ])
      await deleteBtn.trigger('click')
      await flushPromises()
      await wrapper.find('.confirm-modal-box .btn-danger').trigger('click')
      await flushPromises()

      expect(h.deleteVideoPreset).toHaveBeenCalledWith('p-144')
      expect(h.getVideoPresets).toHaveBeenCalledTimes(2)
      expect((wrapper.find('select.winui-select-compact').element as HTMLSelectElement).value).toBe('p-240')

      wrapper.unmount()
    })

    it('「存为新预设」勾选「设为默认」时传 setAsDefault=true 并触发 saved', async () => {
      h.saveAsVideoPreset.mockResolvedValueOnce({
        id: 'p-def-new',
        name: '我的默认画质',
        is_default: true,
        settings: {},
      })
      const wrapper = mountModal()
      await flushPromises()

      const savePresetToggle = wrapper.findAll('.preset-aux-actions .btn-aux')[1]
      await savePresetToggle.trigger('click')
      await flushPromises()

      await wrapper.find('.inline-name-input').setValue('我的默认画质')
      await wrapper.find('[data-testid="save-preset-default-checkbox"]').setValue(true)
      await wrapper.find('.inline-save-row .btn-primary').trigger('click')
      await flushPromises()

      expect(h.saveAsVideoPreset).toHaveBeenCalledWith('123456', '我的默认画质', true)
      expect(wrapper.emitted('saved')).toBeTruthy()

      wrapper.unmount()
    })
  })

  describe('CS2 运行中非阻塞确认守卫', () => {
    it('CS2 正在运行时点击「应用设置」弹警告确认：取消中止，确认后保存', async () => {
      h.isCS2Running.mockResolvedValue(true)
      const wrapper = mountModal()
      await flushPromises()

      // 第一次：取消
      await wrapper.find('.winui-dialog-footer .btn-primary').trigger('click')
      await flushPromises()
      expect(wrapper.find('.confirm-modal-box').exists()).toBe(true)
      expect(h.saveVideoSettings).not.toHaveBeenCalled()

      await wrapper.find('.confirm-modal-box .btn-cancel').trigger('click')
      await flushPromises()
      expect(h.saveVideoSettings).not.toHaveBeenCalled()

      // 第二次：确认继续
      await wrapper.find('.winui-dialog-footer .btn-primary').trigger('click')
      await flushPromises()
      await wrapper.find('.confirm-modal-box .btn-primary').trigger('click')
      await flushPromises()
      expect(h.saveVideoSettings).toHaveBeenCalledTimes(1)

      wrapper.unmount()
    })

    it('CS2 正在运行时「存为新预设」弹警告确认：取消中止，确认后写入并另存', async () => {
      h.isCS2Running.mockResolvedValue(true)
      const wrapper = mountModal()
      await flushPromises()

      const savePresetToggle = wrapper.findAll('.preset-aux-actions .btn-aux')[1]
      await savePresetToggle.trigger('click')
      await flushPromises()
      await wrapper.find('.inline-name-input').setValue('运行中预设')

      // 取消
      await wrapper.find('.inline-save-row .btn-primary').trigger('click')
      await flushPromises()
      expect(wrapper.find('.confirm-modal-box').exists()).toBe(true)
      await wrapper.find('.confirm-modal-box .btn-cancel').trigger('click')
      await flushPromises()
      expect(h.saveVideoSettings).not.toHaveBeenCalled()
      expect(h.saveAsVideoPreset).not.toHaveBeenCalled()

      // 确认
      await wrapper.find('.inline-save-row .btn-primary').trigger('click')
      await flushPromises()
      await wrapper.find('.confirm-modal-box .btn-primary').trigger('click')
      await flushPromises()
      expect(h.saveVideoSettings).toHaveBeenCalledTimes(1)
      expect(h.saveAsVideoPreset).toHaveBeenCalledWith('123456', '运行中预设', false)

      wrapper.unmount()
    })

    it('CS2 正在运行时选择无内联 settings 的预设（需调 applyVideoPreset 写盘）弹警告确认：取消中止，确认则套用', async () => {
      h.isCS2Running.mockResolvedValue(true)
      h.applyVideoPreset.mockResolvedValue(undefined)
      h.getVideoPresets.mockResolvedValue([
        {
          id: 'p-240',
          name: '240Hz 竞技',
          is_default: true,
          settings: { 'setting.defaultres': '1280', 'setting.defaultresheight': '960' },
        },
        {
          id: 'p-disk',
          name: '磁盘模板',
          is_default: false,
          settings: {},
        },
      ])
      const wrapper = mountModal()
      await flushPromises()

      const presetSelect = wrapper.find('select.winui-select-compact')
      // 取消
      await presetSelect.setValue('p-disk')
      await flushPromises()
      expect(wrapper.find('.confirm-modal-box').exists()).toBe(true)
      await wrapper.find('.confirm-modal-box .btn-cancel').trigger('click')
      await flushPromises()
      expect(h.applyVideoPreset).not.toHaveBeenCalled()

      // 确认
      await presetSelect.setValue('p-240')
      await flushPromises()
      await presetSelect.setValue('p-disk')
      await flushPromises()
      await wrapper.find('.confirm-modal-box .btn-primary').trigger('click')
      await flushPromises()
      expect(h.applyVideoPreset).toHaveBeenCalledWith('123456', 'p-disk', false)

      wrapper.unmount()
    })
  })
})
