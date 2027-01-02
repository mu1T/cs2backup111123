import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import ConfigOverviewTab from './ConfigOverviewTab.vue'
import type {
  ConfigProfile,
  ManagedConvarsState,
  ManagedKeybindsState,
} from '../types'
import { MOUSE_DPI_STORAGE_KEY } from '../utils/configOverview'

function createFixtureProfile(overrides: Partial<ConfigProfile> = {}): ConfigProfile {
  return {
    convars: {
      sensitivity: {
        name: 'sensitivity',
        value: '2.0',
        raw_key: 'sensitivity$2',
        version: 2,
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        overridden_value: '1.5',
        overridden_source: 'user_convars',
        overridden_by_cfg: true,
        vcfg_value: '1.5',
        vcfg_source: 'user_convars',
      },
      zoom_sensitivity_ratio: {
        name: 'zoom_sensitivity_ratio',
        value: '0.82',
        version: -1,
        source: 'user_convars',
        overridden_by_cfg: false,
      },
      m_yaw: {
        name: 'm_yaw',
        value: '0.0165',
        version: -1,
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        overridden_by_cfg: true,
        vcfg_value: '0.022',
        vcfg_source: 'default',
      },
      sensitivity_y_scale: {
        name: 'sensitivity_y_scale',
        value: '1',
        version: -1,
        source: 'default',
        overridden_by_cfg: false,
      },
      cl_hud_radar_scale: {
        name: 'cl_hud_radar_scale',
        value: '1.15',
        version: -1,
        source: 'user_convars',
        overridden_by_cfg: false,
      },
      cl_radar_scale: {
        name: 'cl_radar_scale',
        value: '0.4',
        version: 2,
        raw_key: 'cl_radar_scale$2',
        source: 'user_convars',
        overridden_by_cfg: false,
      },
      cl_radar_always_centered: {
        name: 'cl_radar_always_centered',
        value: 'false',
        version: -1,
        source: 'user_convars',
        overridden_by_cfg: false,
      },
      cl_radar_rotate: {
        name: 'cl_radar_rotate',
        value: 'true',
        version: -1,
        source: 'default',
        overridden_by_cfg: false,
      },
      cl_hud_color: {
        name: 'cl_hud_color',
        value: '4',
        version: -1,
        source: 'user_convars',
        overridden_by_cfg: false,
      },
      cl_net_buffer_ticks: {
        name: 'cl_net_buffer_ticks',
        value: '1',
        version: -1,
        source: 'launch_cvar',
        overridden_by_cfg: false,
      },
      rate: {
        name: 'rate',
        value: '786432',
        version: -1,
        source: 'default',
        overridden_by_cfg: false,
      },
      mm_dedicated_search_maxping: {
        name: 'mm_dedicated_search_maxping',
        value: '80',
        version: -1,
        source: 'user_convars',
        overridden_by_cfg: false,
      },
      volume: {
        name: 'volume',
        value: '0.45',
        version: -1,
        source: 'machine_convars',
        overridden_by_cfg: false,
      },
      snd_headphone_eq: {
        name: 'snd_headphone_eq',
        value: '1',
        version: -1,
        source: 'machine_convars',
        overridden_by_cfg: false,
      },
      sound_device_override: {
        name: 'sound_device_override',
        value: '',
        version: -1,
        source: 'default',
        overridden_by_cfg: false,
      },
      fps_max: {
        name: 'fps_max',
        value: '0',
        version: -1,
        source: 'launch_exec',
        source_file: 'perf.cfg',
        overridden_by_cfg: true,
        vcfg_value: '400',
        vcfg_source: 'machine_convars',
      },
      viewmodel_fov: {
        name: 'viewmodel_fov',
        value: '68',
        version: -1,
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        overridden_by_cfg: false,
      },
      viewmodel_offset_x: {
        name: 'viewmodel_offset_x',
        value: '2.5',
        version: -1,
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        overridden_by_cfg: false,
      },
      viewmodel_offset_y: {
        name: 'viewmodel_offset_y',
        value: '0',
        version: -1,
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        overridden_by_cfg: false,
      },
      viewmodel_offset_z: {
        name: 'viewmodel_offset_z',
        value: '-1.5',
        version: -1,
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        overridden_by_cfg: false,
      },
      viewmodel_presetpos: {
        name: 'viewmodel_presetpos',
        value: '0',
        version: -1,
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        overridden_by_cfg: false,
      },
      cl_prefer_lefthanded: {
        name: 'cl_prefer_lefthanded',
        value: 'true',
        version: -1,
        source: 'user_convars',
        overridden_by_cfg: false,
      },
      cl_crosshairstyle: {
        name: 'cl_crosshairstyle',
        value: '4',
        version: -1,
        source: 'user_convars',
        overridden_by_cfg: false,
      },
      cl_crosshairsize: {
        name: 'cl_crosshairsize',
        value: '2',
        version: -1,
        source: 'user_convars',
        overridden_by_cfg: false,
      },
      cl_crosshairthickness: {
        name: 'cl_crosshairthickness',
        value: '1',
        version: -1,
        source: 'user_convars',
        overridden_by_cfg: false,
      },
      cl_crosshairgap: {
        name: 'cl_crosshairgap',
        value: '-3',
        version: -1,
        source: 'user_convars',
        overridden_by_cfg: false,
      },
    },
    bindings: {
      w: {
        key: 'w',
        raw_key: 'w',
        action: '+forward',
        is_unbound: false,
        source: 'user_keys',
        overridden_by_cfg: false,
      },
      v: {
        key: 'v',
        raw_key: 'v',
        action: 'toggle cl_radar_scale 0.4 0.8',
        is_unbound: false,
        source: 'autoexec',
        overridden_by_cfg: false,
        logic: {
          kind: 'toggle',
          summary: '切换雷达缩放',
          is_cyclic: true,
          steps: [],
        },
      },
      j: {
        key: 'j',
        raw_key: 'j',
        action: '<unbound>',
        is_unbound: true,
        source: 'user_keys',
        overridden_by_cfg: false,
      },
    },
    analog_bindings: {},
    aliases: {
      my_alias: {
        name: 'my_alias',
        body: '+lookatweapon',
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        line: 3,
      },
    },
    launch_options: {
      raw: '-freq 240',
      flags: [{ name: 'freq', raw: '-freq', value: '240' }],
      execs: [],
      convars: [],
      has_autoexec: false,
    },
    files_loaded: ['cs2_user_convars_0_slot0.vcfg', 'autoexec.cfg'],
    scanned_cfg_files: [],
    exec_issues: [
      {
        kind: 'missing',
        target: 'missing_sub.cfg',
        source_file: 'autoexec.cfg',
        line: 2,
        message: '',
      },
    ],
    autoexec_exists: true,
    autoexec_in_launch_options: false,
    autoexec_missing_launch: true,
    autoexec_has_bom: false,
    extra_slot_files: ['cs2_user_convars_0_slot1.vcfg'],
    ignored_files: [],
    unbind_all_seen: false,
    ...overrides,
  }
}

function createManagedConvarsState(
  overrides: Partial<ManagedConvarsState> = {},
): ManagedConvarsState {
  return {
    autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
    autoexec_exists: true,
    has_managed_block: true,
    malformed_block: false,
    autoexec_in_launch_options: true,
    entries: [
      { name: 'volume', value: '0.45', line: 12 },
    ],
    ...overrides,
  }
}

function createManagedKeybindsState(
  overrides: Partial<ManagedKeybindsState> = {},
): ManagedKeybindsState {
  return {
    autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
    autoexec_exists: true,
    has_managed_block: true,
    malformed_block: false,
    autoexec_in_launch_options: true,
    entries: [
      { key: 'f', raw_key: 'f', action: '+lookatweapon', is_unbound: false, line: 5 },
    ],
    conflicts: [],
    handwritten_binds: [],
    ...overrides,
  }
}

describe('ConfigOverviewTab.vue', () => {
  const writeTextMock = vi.fn().mockResolvedValue(undefined)

  beforeEach(() => {
    localStorage.removeItem(MOUSE_DPI_STORAGE_KEY)
    writeTextMock.mockReset().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: writeTextMock },
      configurable: true,
    })
  })

  afterEach(() => {
    localStorage.removeItem(MOUSE_DPI_STORAGE_KEY)
  })

  it('renders loading, error, and minimal empty profile fallback states cleanly', () => {
    const loadingWrapper = mount(ConfigOverviewTab, {
      props: { profile: null, loading: true, error: '' },
    })
    expect(loadingWrapper.text()).toContain('正在读取配置')
    loadingWrapper.unmount()

    const errorWrapper = mount(ConfigOverviewTab, {
      props: { profile: null, loading: false, error: '配置目录不可读' },
    })
    expect(errorWrapper.text()).toContain('读取配置总览失败：配置目录不可读')
    errorWrapper.unmount()

    const minimalProfile = createFixtureProfile({
      convars: {},
      bindings: {},
      aliases: {},
      autoexec_missing_launch: false,
      exec_issues: [],
      extra_slot_files: [],
    })
    const emptyWrapper = mount(ConfigOverviewTab, {
      props: { profile: minimalProfile, loading: false, error: '' },
    })
    expect(emptyWrapper.get('[data-testid="section-mouse"]').text()).toContain('游戏默认')
    expect(emptyWrapper.get('[data-testid="section-vm-ch"]').text()).toContain('使用 CS2 默认或游戏内准星')
    expect(emptyWrapper.get('[data-testid="section-vm-ch"]').text()).toContain('已绑 0 键')
    expect(emptyWrapper.find('.autoexec-missing-banner').exists()).toBe(false)
    expect(emptyWrapper.find('[data-testid="extra-slot-files-banner"]').exists()).toBe(false)
    emptyWrapper.unmount()
  })

  it('renders all config sections, source badges, contextual banners, DPI calculator, and navigation emits', async () => {
    const wrapper = mount(ConfigOverviewTab, {
      props: {
        profile: createFixtureProfile(),
        loading: false,
        error: '',
        managedState: createManagedKeybindsState(),
        managedConvarsState: createManagedConvarsState(),
      },
    })

    // Core sections all present
    expect(wrapper.find('[data-testid="section-mouse"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="section-radar-hud"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="section-network"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="section-audio-visual"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="section-vm-ch"]').exists()).toBe(true)

    // Mouse metrics with default 800 DPI * sensitivity 2.0, custom m_yaw 0.0165
    expect(wrapper.get('[data-testid="edpi-value"]').text()).toBe('1600')
    expect(wrapper.get('[data-testid="cm360-value"]').text()).toBe('34.64 cm')
    expect(wrapper.find('.myaw-alert').exists()).toBe(true)

    // Source badges across autoexec / user_convars / machine_convars / launch_cvar / launch_exec / default / managed
    const sensRow = wrapper.get('[data-testid="convar-row-sensitivity"]')
    expect(sensRow.text()).toContain('autoexec.cfg')
    expect(sensRow.text()).toContain('原账号: 1.5')

    expect(wrapper.get('[data-testid="convar-row-zoom_sensitivity_ratio"]').text()).toContain('账号配置')
    expect(wrapper.get('[data-testid="convar-row-sensitivity_y_scale"]').text()).toContain('游戏默认')
    expect(wrapper.get('[data-testid="convar-row-cl_net_buffer_ticks"]').text()).toContain('启动项')
    expect(wrapper.get('[data-testid="convar-row-fps_max"]').text()).toContain('+exec perf.cfg')
    expect(wrapper.get('[data-testid="convar-row-fps_max"]').text()).toContain('0 (不限制)')

    const volRow = wrapper.get('[data-testid="convar-row-volume"]')
    expect(volRow.text()).toContain('本机配置')
    expect(volRow.text()).toContain('工具已写')

    // Viewmodel, crosshair, and keybind quick-jump summaries
    const vmChText = wrapper.get('[data-testid="section-vm-ch"]').text()
    expect(vmChText).toContain('FOV 68 · X 2.5 Y 0 Z -1.5 · 左手')
    expect(vmChText).toContain('样式 4 · 长 2 · 粗 1 · 距 -3')
    expect(vmChText).toContain('已绑 2 键 · 切换/按住脚本 1 项 · 别名 1 项')
    expect(vmChText).toContain('已改键 1 项')

    // Custom crosshairSummaryText prop overrides auto-computed summary
    await wrapper.setProps({ crosshairSummaryText: 'CSGO-ABCDE-12345' })
    expect(wrapper.get('[data-testid="section-vm-ch"]').text()).toContain('CSGO-ABCDE-12345')

    // Contextual banners: missing launch option, exec issues, extra slot files
    const launchBanner = wrapper.get('.autoexec-missing-banner')
    await launchBanner.get('button').trigger('click')
    expect(wrapper.emitted('focus-launch-options')).toHaveLength(1)

    expect(wrapper.text()).toContain('missing_sub.cfg（找不到文件）')
    expect(wrapper.get('[data-testid="extra-slot-files-banner"]').text()).toContain(
      'cs2_user_convars_0_slot1.vcfg',
    )

    // DPI preset & custom DPI update live metrics and persist to localStorage
    await wrapper.get('[data-testid="dpi-preset-400"]').trigger('click')
    expect(wrapper.get('[data-testid="edpi-value"]').text()).toBe('800')
    expect(localStorage.getItem(MOUSE_DPI_STORAGE_KEY)).toBe('400')

    await wrapper.get('[data-testid="dpi-custom-input"]').setValue('1000')
    expect(wrapper.get('[data-testid="edpi-value"]').text()).toBe('2000')
    expect(localStorage.getItem(MOUSE_DPI_STORAGE_KEY)).toBe('1000')

    // Out-of-range DPI (<50) does not corrupt mouseDpi
    await wrapper.get('[data-testid="dpi-custom-input"]').setValue('10')
    expect(wrapper.get('[data-testid="edpi-value"]').text()).toBe('2000')

    // Action & jump emits
    await wrapper.get('[data-testid="btn-open-config-card"]').trigger('click')
    expect(wrapper.emitted('open-config-card')?.[0]).toEqual([1000])

    await wrapper.get('[data-testid="jump-viewmodel"]').trigger('click')
    expect(wrapper.emitted('open-viewmodel')).toHaveLength(1)

    await wrapper.get('[data-testid="jump-crosshair"]').trigger('click')
    expect(wrapper.emitted('open-crosshair')).toHaveLength(1)

    await wrapper.get('[data-testid="jump-keybinds-tab"]').trigger('click')
    expect(wrapper.emitted('open-keybinds')).toHaveLength(1)

    // Copy command from ConVar row
    await wrapper.get('[data-testid="copy-convar-sensitivity"]').trigger('click')
    expect(writeTextMock).toHaveBeenCalledWith('sensitivity 2.0')

    wrapper.unmount()
  })

  it('supports inline visual ConVar editing (range, bool, enum, readonly, undo, remove, save, clear)', async () => {
    const wrapper = mount(ConfigOverviewTab, {
      props: {
        profile: createFixtureProfile(),
        loading: false,
        error: '',
        managedConvarsState: createManagedConvarsState(),
        convarSaveSeq: 0,
      },
    })

    // Enter edit mode
    await wrapper.get('[data-testid="toggle-edit-convars"]').trigger('click')
    const editBar = wrapper.get('[data-testid="convar-edit-bar"]')
    expect(editBar.text()).toContain('当前已由工具写入 1 项')
    expect(wrapper.get('[data-testid="btn-save-managed-convars"]').attributes('disabled')).toBeDefined()

    // Range slider & numeric edit update eDPI preview live, and formatting-equivalent baseline is not dirty
    await wrapper.get('[data-testid="slider-convar-sensitivity"]').setValue('2')
    expect(wrapper.get('[data-testid="convar-row-sensitivity"]').classes()).not.toContain('is-dirty')
    expect(wrapper.get('[data-testid="btn-save-managed-convars"]').attributes('disabled')).toBeDefined()

    await wrapper.get('[data-testid="input-convar-sensitivity"]').setValue('1.25')
    expect(wrapper.get('[data-testid="edpi-value"]').text()).toBe('1000')
    expect(wrapper.get('[data-testid="convar-row-sensitivity"]').classes()).toContain('is-dirty')

    // Boolean toggle switch (`cl_radar_always_centered` false -> 1)
    const radarSwitch = wrapper.get('[data-testid="switch-convar-cl_radar_always_centered"]')
    expect(radarSwitch.attributes('aria-checked')).toBe('false')
    await radarSwitch.trigger('click')
    expect(radarSwitch.attributes('aria-checked')).toBe('true')

    // Enum select (`cl_hud_color` 4 -> 8)
    await wrapper.get('[data-testid="select-convar-cl_hud_color"]').setValue('8')
    expect(wrapper.get('[data-testid="convar-edit-bar"]').text()).toContain('已调整 3 项')

    // Undo `cl_hud_color` draft -> drops pending count to 2
    await wrapper.get('[data-testid="undo-convar-cl_hud_color"]').trigger('click')
    expect(wrapper.get('[data-testid="convar-edit-bar"]').text()).toContain('已调整 2 项')

    // Mark managed `volume` for removal, test undo-remove ("取消移出"), then mark again
    await wrapper.get('[data-testid="remove-managed-convar-volume"]').trigger('click')
    expect(wrapper.get('[data-testid="convar-row-volume"]').classes()).toContain('is-removing')
    expect(wrapper.get('[data-testid="undo-convar-volume"]').text()).toContain('取消移出')
    await wrapper.get('[data-testid="undo-convar-volume"]').trigger('click')
    expect(wrapper.get('[data-testid="convar-row-volume"]').classes()).not.toContain('is-removing')
    await wrapper.get('[data-testid="remove-managed-convar-volume"]').trigger('click')
    expect(wrapper.get('[data-testid="convar-row-volume"]').classes()).toContain('is-removing')
    expect(wrapper.get('[data-testid="convar-edit-bar"]').text()).toContain('已调整 3 项')

    // Readonly ConVar (`sound_device_override`) renders readonly reason instead of input
    const readonlyRow = wrapper.get('[data-testid="convar-row-sound_device_override"]')
    expect(readonlyRow.classes()).toContain('is-readonly')
    expect(readonlyRow.text()).toContain('不写入通用 autoexec.cfg')

    // Save emits normalized updates + remove_keys
    const saveBtn = wrapper.get('[data-testid="btn-save-managed-convars"]')
    expect(saveBtn.attributes('disabled')).toBeUndefined()
    await saveBtn.trigger('click')
    expect(wrapper.emitted('save-managed-convars')?.[0]).toEqual([
      {
        updates: {
          sensitivity: '1.25',
          cl_radar_always_centered: '1',
        },
        remove_keys: ['volume'],
      },
    ])

    // Clear all managed button emits clear-managed-convars
    await wrapper.get('[data-testid="btn-clear-managed-convars"]').trigger('click')
    expect(wrapper.emitted('clear-managed-convars')).toHaveLength(1)

    // Incrementing convarSaveSeq exits edit mode & clears drafts
    await wrapper.setProps({ convarSaveSeq: 1 })
    expect(wrapper.find('[data-testid="convar-edit-bar"]').exists()).toBe(false)

    // Re-enter edit mode, edit, then cancel discards draft
    await wrapper.get('[data-testid="toggle-edit-convars"]').trigger('click')
    await wrapper.get('[data-testid="input-convar-sensitivity"]').setValue('3.0')
    expect(wrapper.get('[data-testid="edpi-value"]').text()).toBe('2400')
    await wrapper.get('[data-testid="btn-cancel-convar-edit"]').trigger('click')
    expect(wrapper.find('[data-testid="convar-edit-bar"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="edpi-value"]').text()).toBe('1600')

    wrapper.unmount()
  })

  it('blocks saving and offers autoexec.cfg shortcut when managed convars block is malformed', async () => {
    const wrapper = mount(ConfigOverviewTab, {
      props: {
        profile: createFixtureProfile(),
        loading: false,
        error: '',
        managedConvarsState: createManagedConvarsState({ malformed_block: true }),
      },
    })

    await wrapper.get('[data-testid="toggle-edit-convars"]').trigger('click')
    const editBar = wrapper.get('[data-testid="convar-edit-bar"]')
    expect(editBar.text()).toContain('常用参数标记不完整')
    expect(wrapper.find('[data-testid="btn-clear-managed-convars"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="btn-save-managed-convars"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="slider-convar-sensitivity"]').attributes('disabled')).toBeDefined()

    const openCfgBtn = editBar.findAll('button').find((b) => b.text().includes('打开 autoexec.cfg'))
    expect(openCfgBtn).toBeDefined()
    await openCfgBtn!.trigger('click')
    expect(wrapper.emitted('open-cfg-file')?.[0]).toEqual(['autoexec.cfg'])

    wrapper.unmount()
  })

  it('toggles all-parameters searchable table with source filters and copy action', async () => {
    const wrapper = mount(ConfigOverviewTab, {
      props: {
        profile: createFixtureProfile(),
        loading: false,
        error: '',
      },
    })

    // Enter edit mode first; switching to all-parameters exits edit mode cleanly
    await wrapper.get('[data-testid="toggle-edit-convars"]').trigger('click')
    expect(wrapper.find('[data-testid="convar-edit-bar"]').exists()).toBe(true)

    await wrapper.get('[data-testid="toggle-all-convars"]').trigger('click')
    expect(wrapper.find('[data-testid="convar-edit-bar"]').exists()).toBe(false)
    const tablePanel = wrapper.get('[data-testid="all-convars-table"]')
    const allCount = tablePanel.findAll('tbody tr').length
    expect(allCount).toBe(Object.keys(createFixtureProfile().convars).length)

    // Filter: 改过的 (non_default) hides default rows like `rate`
    const nonDefaultBtn = tablePanel.findAll('.seg-btn').find((b) => b.text().includes('改过的'))
    await nonDefaultBtn!.trigger('click')
    expect(tablePanel.text()).not.toContain('786432')
    expect(tablePanel.findAll('tbody tr').length).toBeLessThan(allCount)

    // Filter: 被 CFG 覆盖 (cfg_override) keeps only overridden_by_cfg rows
    const cfgOverrideBtn = tablePanel.findAll('.seg-btn').find((b) => b.text().includes('被 CFG 覆盖'))
    await cfgOverrideBtn!.trigger('click')
    const overrideRows = tablePanel.findAll('tbody tr')
    expect(overrideRows).toHaveLength(3) // sensitivity, m_yaw, fps_max
    expect(tablePanel.text()).toContain('(原账号: 1.5)')

    // Search narrows down to `fps_max` and copies command
    await wrapper.get('[data-testid="all-convars-search"]').setValue('fps_max')
    const filteredRows = tablePanel.findAll('tbody tr')
    expect(filteredRows).toHaveLength(1)
    await filteredRows[0].get('.btn-copy-cmd').trigger('click')
    expect(writeTextMock).toHaveBeenCalledWith('fps_max 0')

    // Toggle back to overview
    await wrapper.get('[data-testid="toggle-all-convars"]').trigger('click')
    expect(wrapper.find('[data-testid="all-convars-table"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="section-mouse"]').exists()).toBe(true)

    wrapper.unmount()
  })
})
