import { describe, it, expect, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import ViewmodelModal from './ViewmodelModal.vue'
import type { ViewmodelLoadResult, ViewmodelPreset, ViewmodelWriteReport } from '../types'

const wailsMocks = vi.hoisted(() => ({
  loadViewmodel: vi.fn(),
  saveViewmodelToAutoexec: vi.fn(),
  exportViewmodelCFG: vi.fn(),
  listViewmodelPresets: vi.fn(),
  saveViewmodelPreset: vi.fn(),
  deleteViewmodelPreset: vi.fn(),
  hideBuiltinViewmodelPreset: vi.fn(),
  restoreBuiltinViewmodelPresets: vi.fn(),
  listHiddenBuiltinViewmodelPresets: vi.fn(),
  setWindowFullscreen: vi.fn(),
}))

vi.mock('../utils/wails', () => wailsMocks)

const ViewmodelCanvasStub = defineComponent({
  name: 'ViewmodelCanvas',
  props: ['viewmodel', 'aspectMode', 'backgroundId', 'crosshair', 'ghostViewmodel', 'showGhost', 'showCrosshair'],
  setup(props) {
    return () =>
      h('div', {
        class: 'viewmodel-canvas-stub',
        'data-fov': String(props.viewmodel?.fov ?? ''),
        'data-offset-x': String(props.viewmodel?.offset_x ?? ''),
        'data-offset-y': String(props.viewmodel?.offset_y ?? ''),
        'data-aspect': String(props.aspectMode ?? ''),
        'data-bg': String(props.backgroundId ?? ''),
        'data-ghost': String(Boolean(props.showGhost && props.ghostViewmodel)),
      })
  },
})

const mountModal = (props: Record<string, unknown>) =>
  mount(ViewmodelModal, {
    props: props as any,
    global: {
      stubs: {
        AsyncViewmodelCanvas: ViewmodelCanvasStub,
      },
    },
  })

const LOAD_RESULT: ViewmodelLoadResult = {
  viewmodel: {
    fov: 68,
    offset_x: 2.5,
    offset_y: 0,
    offset_z: -1.5,
    presetpos: 3,
    left_handed: false,
  },
  sources: {
    viewmodel_fov: 'autoexec',
    viewmodel_offset_x: 'autoexec',
    viewmodel_offset_y: 'autoexec',
    viewmodel_offset_z: 'autoexec',
    viewmodel_presetpos: 'autoexec',
    cl_prefer_lefthanded: 'user_convars',
  },
  from_autoexec: true,
  autoexec_found_keys: ['viewmodel_fov'],
}

const PRESETS: ViewmodelPreset[] = [
  {
    id: 'official-desktop',
    name: 'Desktop',
    category: 'official',
    builtin: true,
    viewmodel: { fov: 60, offset_x: 1, offset_y: 1, offset_z: -1.5, presetpos: 1, left_handed: false },
    note: '官方预设 1',
  },
  {
    id: 'pro-monesy',
    name: 'm0NESY',
    category: 'pro',
    builtin: true,
    viewmodel: { fov: 68, offset_x: 2.5, offset_y: 2, offset_z: -2, presetpos: 0, left_handed: false },
    note: 'Falcons',
  },
  {
    id: 'user-1',
    name: '自定义A',
    category: 'user',
    builtin: false,
    viewmodel: { fov: 64, offset_x: 1.5, offset_y: 1, offset_z: -1, presetpos: 0, left_handed: true },
    note: '',
  },
]

const WRITE_REPORT: ViewmodelWriteReport = {
  replaced_keys: ['viewmodel_fov', 'viewmodel_offset_x'],
  appended_keys: ['cl_prefer_lefthanded'],
  commented_keys: [],
}

describe('ViewmodelModal', () => {
  const writeTextMock = vi.fn().mockResolvedValue(undefined)

  beforeEach(() => {
    vi.clearAllMocks()
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: writeTextMock },
      configurable: true,
    })
    wailsMocks.loadViewmodel.mockResolvedValue(LOAD_RESULT)
    wailsMocks.listViewmodelPresets.mockResolvedValue(PRESETS)
    wailsMocks.listHiddenBuiltinViewmodelPresets.mockResolvedValue([])
    wailsMocks.saveViewmodelPreset.mockResolvedValue({
      id: 'user-2',
      name: '新方案',
      category: 'user',
      builtin: false,
      viewmodel: LOAD_RESULT.viewmodel,
      note: '',
    })
    wailsMocks.deleteViewmodelPreset.mockResolvedValue(undefined)
    wailsMocks.hideBuiltinViewmodelPreset.mockResolvedValue(undefined)
    wailsMocks.restoreBuiltinViewmodelPresets.mockResolvedValue(undefined)
    wailsMocks.exportViewmodelCFG.mockResolvedValue('C:\\CS2\\game\\csgo\\cfg\\viewmodel.cfg')
    wailsMocks.saveViewmodelToAutoexec.mockResolvedValue(WRITE_REPORT)
  })

  it('打开时加载当前账号 Viewmodel 并按 Video Config 自动初始化 4:3 拉伸', async () => {
    const wrapper = mountModal({
      visible: true,
      accountId: '123456',
      username: 'donk',
      videoSettings: {
        'setting.defaultres': '1280',
        'setting.defaultresheight': '960',
        'setting.aspectratiomode': '0',
      },
    })
    await flushPromises()

    expect(wailsMocks.loadViewmodel).toHaveBeenCalledWith('123456')
    const canvas = wrapper.find('.viewmodel-canvas-stub')
    expect(canvas.exists()).toBe(true)
    expect(canvas.attributes('data-fov')).toBe('68')
    expect(canvas.attributes('data-aspect')).toBe('4:3-stretched')
    expect(wrapper.find('.status-chip').text()).toContain('来自 autoexec.cfg')
  })

  it('拖动滑杆实时联动画布参数与控制台指令', async () => {
    const wrapper = mountModal({ visible: true, accountId: '123456', username: 'donk' })
    await flushPromises()

    const fovSlider = wrapper.find('input[aria-label="viewmodel_fov 滑杆"]')
    await fovSlider.setValue('62')

    expect(wrapper.find('.viewmodel-canvas-stub').attributes('data-fov')).toBe('62')
    expect(wrapper.find('.command-preview-code').text()).toContain('viewmodel_fov 62')
  })

  it('支持预设套用、保存、隐藏、恢复以及复制指令与写入 autoexec.cfg', async () => {
    wailsMocks.listHiddenBuiltinViewmodelPresets.mockResolvedValueOnce([]).mockResolvedValue([PRESETS[1]])

    const wrapper = mountModal({ visible: true, accountId: '123456', username: 'donk' })
    await flushPromises()

    // 套用 m0NESY 预设
    const monesyBtn = wrapper.findAll('.preset-apply').find((b) => b.text() === 'm0NESY')
    expect(monesyBtn).toBeDefined()
    await monesyBtn!.trigger('click')
    expect(wrapper.find('.viewmodel-canvas-stub').attributes('data-offset-y')).toBe('2')

    // 隐藏 m0NESY 预设并一键恢复
    const hideBtn = wrapper.find('button[title="隐藏 m0NESY"]')
    await hideBtn.trigger('click')
    await flushPromises()
    expect(wailsMocks.hideBuiltinViewmodelPreset).toHaveBeenCalledWith('pro-monesy')

    const restoreBtn = wrapper.findAll('.btn-link').find((b) => b.text().includes('恢复全部隐藏'))
    expect(restoreBtn).toBeDefined()
    await restoreBtn!.trigger('click')
    await flushPromises()
    expect(wailsMocks.restoreBuiltinViewmodelPresets).toHaveBeenCalledTimes(1)

    // 保存自定义预设
    const openSaveBtn = wrapper.findAll('.btn-link').find((b) => b.text() === '存为预设')
    await openSaveBtn!.trigger('click')
    await wrapper.find('input[placeholder="输入预设名称"]').setValue('新方案')
    await wrapper.find('.save-preset-row .btn-primary').trigger('click')
    await flushPromises()
    expect(wailsMocks.saveViewmodelPreset).toHaveBeenCalledWith(
      '新方案',
      expect.objectContaining({ offset_y: 2 }),
      '',
    )

    // 复制控制台指令
    const copyBtn = wrapper.findAll('.footer-left .btn').find((b) => b.text().includes('复制控制台指令'))
    await copyBtn!.trigger('click')
    await flushPromises()
    expect(writeTextMock).toHaveBeenCalledWith(expect.stringContaining('viewmodel_presetpos 0\n'))

    // 写入 autoexec.cfg 并触发 saved 事件
    const saveBtn = wrapper.find('.footer-right .btn-primary')
    await saveBtn.trigger('click')
    await flushPromises()
    expect(wailsMocks.saveViewmodelToAutoexec).toHaveBeenCalledTimes(1)
    expect(wrapper.emitted('saved')?.[0]).toEqual([WRITE_REPORT])
    expect(wrapper.find('.toast-banner').text()).toContain('覆盖 2 项，新增 1 项')
  })

  it('支持全屏预览、悬浮调参、Esc 优先退出全屏与卸载兜底还原', async () => {
    wailsMocks.setWindowFullscreen.mockResolvedValue(undefined)
    const wrapper = mountModal({
      visible: true,
      accountId: '123456',
      username: 'PlayerOne',
    })
    await flushPromises()

    // 进入全屏预览
    const fsBtn = wrapper.findAll('.preview-toolbar button').find((b) => b.text().includes('全屏预览'))
    expect(fsBtn).toBeDefined()
    await fsBtn!.trigger('click')
    await flushPromises()

    expect(wailsMocks.setWindowFullscreen).toHaveBeenCalledWith(true)
    expect(wrapper.find('.winui-dialog.is-fullscreen').exists()).toBe(true)
    expect(wrapper.find('.fullscreen-hud').exists()).toBe(true)

    // 全屏悬浮调参条可实时修改 fov 并联动 3D 画布
    const hudFovRange = wrapper.find('.fullscreen-hud input[aria-label="全屏 viewmodel_fov 滑杆"]')
    expect(hudFovRange.exists()).toBe(true)
    await hudFovRange.setValue('62')
    expect(wrapper.find('.viewmodel-canvas-stub').attributes('data-fov')).toBe('62')

    // 收起与展开悬浮调参滑杆
    const collapseBtn = wrapper.findAll('.fullscreen-hud button').find((b) => b.text().includes('收起调参'))
    expect(collapseBtn).toBeDefined()
    await collapseBtn!.trigger('click')
    expect(wrapper.find('.fullscreen-hud-sliders').exists()).toBe(false)

    // 按 Esc 优先退出全屏而不关闭弹窗
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()
    expect(wailsMocks.setWindowFullscreen).toHaveBeenLastCalledWith(false)
    expect(wrapper.find('.winui-dialog.is-fullscreen').exists()).toBe(false)
    expect(wrapper.emitted('close')).toBeUndefined()

    // 再次进入全屏后直接卸载组件，应自动兜底退出全屏
    await fsBtn!.trigger('click')
    await flushPromises()
    expect(wailsMocks.setWindowFullscreen).toHaveBeenLastCalledWith(true)
    wrapper.unmount()
    expect(wailsMocks.setWindowFullscreen).toHaveBeenLastCalledWith(false)
  })
})
