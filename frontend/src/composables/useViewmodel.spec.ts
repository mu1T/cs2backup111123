import { describe, it, expect, vi, beforeEach } from 'vitest'
import {
  useViewmodel,
  formatViewmodelConsoleCommands,
  formatViewmodelWriteReport,
} from './useViewmodel'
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
}))

vi.mock('../utils/wails', () => wailsMocks)

const SAMPLE_LOAD_RESULT: ViewmodelLoadResult = {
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
  autoexec_found_keys: [
    'viewmodel_fov',
    'viewmodel_offset_x',
    'viewmodel_offset_y',
    'viewmodel_offset_z',
    'viewmodel_presetpos',
  ],
}

const SAMPLE_PRESETS: ViewmodelPreset[] = [
  {
    id: 'official-classic',
    name: 'Classic',
    category: 'official',
    builtin: true,
    viewmodel: { fov: 68, offset_x: 2.5, offset_y: 0, offset_z: -1.5, presetpos: 3, left_handed: false },
    note: '官方预设 3',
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
    name: '我的常用',
    category: 'user',
    builtin: false,
    viewmodel: { fov: 65, offset_x: 1.5, offset_y: 1, offset_z: -1, presetpos: 0, left_handed: true },
    note: '',
  },
]

describe('useViewmodel', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    wailsMocks.loadViewmodel.mockResolvedValue(SAMPLE_LOAD_RESULT)
    wailsMocks.listViewmodelPresets.mockResolvedValue(SAMPLE_PRESETS)
    wailsMocks.listHiddenBuiltinViewmodelPresets.mockResolvedValue([])
    wailsMocks.saveViewmodelPreset.mockResolvedValue({
      id: 'user-new',
      name: '新预设',
      category: 'user',
      builtin: false,
      viewmodel: { fov: 64, offset_x: 1, offset_y: 1, offset_z: -1, presetpos: 0, left_handed: false },
      note: '',
    })
    wailsMocks.deleteViewmodelPreset.mockResolvedValue(undefined)
    wailsMocks.hideBuiltinViewmodelPreset.mockResolvedValue(undefined)
    wailsMocks.restoreBuiltinViewmodelPresets.mockResolvedValue(undefined)
    wailsMocks.exportViewmodelCFG.mockResolvedValue('C:\\CS2\\game\\csgo\\cfg\\viewmodel.cfg')
    wailsMocks.saveViewmodelToAutoexec.mockResolvedValue({
      replaced_keys: ['viewmodel_fov', 'viewmodel_offset_x'],
      appended_keys: ['cl_prefer_lefthanded'],
      commented_keys: ['viewmodel_presetpos'],
    } satisfies ViewmodelWriteReport)
  })

  it('加载指定账号的聚合 Viewmodel 并生成摘要与来源标签', async () => {
    const vm = useViewmodel()
    const res = await vm.load('123456')

    expect(wailsMocks.loadViewmodel).toHaveBeenCalledWith('123456')
    expect(res?.viewmodel.fov).toBe(68)
    expect(vm.summaryText.value).toBe('FOV 68 · X 2.5 Y 0 Z -1.5 · 右手')
    expect(vm.sourceLabel.value).toBe('来自 autoexec.cfg')
    expect(vm.fromAutoexec.value).toBe(true)
    expect(vm.isDirty.value).toBe(false)
  })

  it('空账号或 game_cfg 时清空已加载状态', async () => {
    const vm = useViewmodel()
    await vm.load('123456')
    expect(vm.summaryText.value).not.toBe('')

    await vm.load('game_cfg')
    expect(vm.loaded.value).toBeNull()
    expect(vm.summaryText.value).toBe('')
  })

  it('根据 Video Config 分辨率自动初始化纵横比模式', () => {
    const vm = useViewmodel()
    expect(
      vm.initAspectFromVideoSettings({
        'setting.defaultres': '1280',
        'setting.defaultresheight': '960',
        'setting.aspectratiomode': '0',
      }),
    ).toBe('4:3-stretched')
    expect(vm.aspectMode.value).toBe('4:3-stretched')

    expect(
      vm.initAspectFromVideoSettings({
        'setting.defaultres': '1920',
        'setting.defaultresheight': '1080',
      }),
    ).toBe('16:9-native')
  })

  it('编辑 draft 时按实机钳位裁剪并支持 A/B 叠影锁定与重置', async () => {
    const vm = useViewmodel()
    await vm.load('123456')

    vm.updateDraft({ fov: 99, offset_x: -5, left_handed: true })
    expect(vm.draft.value.fov).toBe(68)
    expect(vm.draft.value.offset_x).toBe(-2)
    expect(vm.draft.value.left_handed).toBe(true)
    expect(vm.isDirty.value).toBe(true)

    vm.pinGhost()
    expect(vm.showGhost.value).toBe(true)
    expect(vm.ghostViewmodel.value?.offset_x).toBe(-2)

    vm.resetDraft()
    expect(vm.draft.value.offset_x).toBe(2.5)
    expect(vm.isDirty.value).toBe(false)

    vm.clearGhost()
    expect(vm.showGhost.value).toBe(false)
    expect(vm.ghostViewmodel.value).toBeNull()
  })

  it('预设分类加载、套用、保存、删除、隐藏与恢复', async () => {
    const vm = useViewmodel()
    await vm.loadPresets()

    expect(vm.officialPresets.value).toHaveLength(1)
    expect(vm.proPresets.value).toHaveLength(1)
    expect(vm.userPresets.value).toHaveLength(1)

    vm.applyPreset(SAMPLE_PRESETS[1])
    expect(vm.draft.value.offset_y).toBe(2)
    expect(vm.draft.value.offset_z).toBe(-2)

    await vm.saveUserPreset(' 新预设 ')
    expect(wailsMocks.saveViewmodelPreset).toHaveBeenCalledWith(
      '新预设',
      expect.objectContaining({ offset_y: 2, offset_z: -2 }),
      '',
    )

    await vm.deleteUserPreset('user-1')
    expect(wailsMocks.deleteViewmodelPreset).toHaveBeenCalledWith('user-1')

    await vm.hideBuiltinPreset('pro-monesy')
    expect(wailsMocks.hideBuiltinViewmodelPreset).toHaveBeenCalledWith('pro-monesy')

    await vm.restoreBuiltinPresets()
    expect(wailsMocks.restoreBuiltinViewmodelPresets).toHaveBeenCalledTimes(1)
  })

  it('左手状态下套用官方预设保留当前 left_handed: true', async () => {
    const vm = useViewmodel()
    await vm.load('123456')

    vm.updateDraft({ left_handed: true })
    expect(vm.draft.value.left_handed).toBe(true)

    vm.applyPreset(SAMPLE_PRESETS[0])
    expect(vm.draft.value.presetpos).toBe(3)
    expect(vm.draft.value.fov).toBe(68)
    expect(vm.draft.value.offset_x).toBe(2.5)
    expect(vm.draft.value.offset_y).toBe(0)
    expect(vm.draft.value.offset_z).toBe(-1.5)
    expect(vm.draft.value.left_handed).toBe(true)
  })

  it('复制控制台指令、导出 viewmodel.cfg 与写回 autoexec.cfg 并反馈报告', async () => {
    const copyText = vi.fn().mockResolvedValue(undefined)
    const showMessage = vi.fn()
    const logAction = vi.fn()
    const vm = useViewmodel({ copyText, showMessage, logAction })
    await vm.load('123456')

    const copied = await vm.copyCommands()
    expect(copyText).toHaveBeenCalledWith(copied)
    expect(copied.startsWith('viewmodel_presetpos 0\n')).toBe(true)

    const exportedPath = await vm.exportCfg()
    expect(exportedPath).toContain('viewmodel.cfg')

    vm.updateDraft({ offset_y: 1.5 })
    const report = await vm.saveToAutoexec()
    expect(wailsMocks.saveViewmodelToAutoexec).toHaveBeenCalledWith(
      expect.objectContaining({ presetpos: 0, offset_y: 1.5 }),
    )
    expect(vm.lastWriteReport.value).toEqual(report)
    expect(vm.isDirty.value).toBe(false)

    await vm.handleSaved(report, '123456')
    expect(showMessage).toHaveBeenCalledWith(expect.stringContaining('覆盖 2 项，新增 1 项，注释旧键 1 项'))
    expect(logAction).toHaveBeenCalledWith(expect.stringContaining('autoexec.cfg'))
  })

  it('纯函数格式化控制台指令与写入报告', () => {
    expect(
      formatViewmodelConsoleCommands({
        fov: 68,
        offset_x: 2.5,
        offset_y: 0,
        offset_z: -1.5,
        presetpos: 3,
        left_handed: true,
      }),
    ).toBe(
      [
        'viewmodel_presetpos 0',
        'viewmodel_fov 68',
        'viewmodel_offset_x 2.5',
        'viewmodel_offset_y 0',
        'viewmodel_offset_z -1.5',
        'cl_prefer_lefthanded 1',
      ].join('\n'),
    )

    expect(
      formatViewmodelWriteReport({
        replaced_keys: ['a', 'b'],
        appended_keys: [],
        commented_keys: ['c'],
      }),
    ).toBe('覆盖 2 项，注释旧键 1 项')
  })
})
