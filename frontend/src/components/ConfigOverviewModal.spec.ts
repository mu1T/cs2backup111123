import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import ConfigOverviewModal from './ConfigOverviewModal.vue'
import type {
  ConfigProfile,
  DoctorReport,
  ManagedConvarsState,
  ManagedKeybindsState,
  ManagedScriptsState,
  SemanticDiffReport,
  UserCardInfo,
} from '../types'
import { MOUSE_DPI_STORAGE_KEY } from '../utils/configOverview'
import { resetEscapeStackForTesting } from '../utils/modalStack'
import { resetHibernationLocks } from '../utils/hibernation'

const mockGetAccountConfigProfile = vi.fn()
const mockDiagnoseAccountConfig = vi.fn()
const mockCompareAccountProfiles = vi.fn()
const mockGetManagedKeybinds = vi.fn()
const mockSaveManagedKeybind = vi.fn()
const mockClearManagedKeybinds = vi.fn()
const mockGetManagedScripts = vi.fn()
const mockSaveManagedScript = vi.fn()
const mockDeleteManagedScript = vi.fn()
const mockClearManagedScripts = vi.fn()
const mockGetManagedConvars = vi.fn()
const mockSaveManagedConvars = vi.fn()
const mockClearManagedConvars = vi.fn()
const mockSaveConfigCardFile = vi.fn()
const mockGetCrosshairState = vi.fn()
const mockApplyConfigDoctorFix = vi.fn()
const mockIsCS2Running = vi.fn()
const mockIsSteamRunning = vi.fn()
const mockShutdownSteam = vi.fn()

vi.mock('../utils/wails', () => ({
  getAccountConfigProfile: (...args: unknown[]) => mockGetAccountConfigProfile(...args),
  diagnoseAccountConfig: (...args: unknown[]) => mockDiagnoseAccountConfig(...args),
  compareAccountProfiles: (...args: unknown[]) => mockCompareAccountProfiles(...args),
  getManagedKeybinds: (...args: unknown[]) => mockGetManagedKeybinds(...args),
  saveManagedKeybind: (...args: unknown[]) => mockSaveManagedKeybind(...args),
  clearManagedKeybinds: (...args: unknown[]) => mockClearManagedKeybinds(...args),
  getManagedScripts: (...args: unknown[]) => mockGetManagedScripts(...args),
  saveManagedScript: (...args: unknown[]) => mockSaveManagedScript(...args),
  deleteManagedScript: (...args: unknown[]) => mockDeleteManagedScript(...args),
  clearManagedScripts: (...args: unknown[]) => mockClearManagedScripts(...args),
  getManagedConvars: (...args: unknown[]) => mockGetManagedConvars(...args),
  saveManagedConvars: (...args: unknown[]) => mockSaveManagedConvars(...args),
  clearManagedConvars: (...args: unknown[]) => mockClearManagedConvars(...args),
  saveConfigCardFile: (...args: unknown[]) => mockSaveConfigCardFile(...args),
  getCrosshairState: (...args: unknown[]) => mockGetCrosshairState(...args),
  applyConfigDoctorFix: (...args: unknown[]) => mockApplyConfigDoctorFix(...args),
  isCS2Running: (...args: unknown[]) => mockIsCS2Running(...args),
  isSteamRunning: (...args: unknown[]) => mockIsSteamRunning(...args),
  shutdownSteam: (...args: unknown[]) => mockShutdownSteam(...args),
}))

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
      zoom_sensitivity_ratio: { name: 'zoom_sensitivity_ratio', value: '0.82', version: -1, source: 'user_convars', overridden_by_cfg: false },
      m_yaw: { name: 'm_yaw', value: '0.0165', version: -1, source: 'autoexec', source_file: 'autoexec.cfg', overridden_by_cfg: true, vcfg_value: '0.022', vcfg_source: 'default' },
      sensitivity_y_scale: { name: 'sensitivity_y_scale', value: '1', version: -1, source: 'default', overridden_by_cfg: false },
      cl_hud_radar_scale: { name: 'cl_hud_radar_scale', value: '1.15', version: -1, source: 'user_convars', overridden_by_cfg: false },
      cl_radar_scale: { name: 'cl_radar_scale', value: '0.4', version: 2, raw_key: 'cl_radar_scale$2', source: 'user_convars', overridden_by_cfg: false },
      cl_radar_always_centered: { name: 'cl_radar_always_centered', value: 'false', version: -1, source: 'user_convars', overridden_by_cfg: false },
      cl_radar_rotate: { name: 'cl_radar_rotate', value: 'true', version: -1, source: 'default', overridden_by_cfg: false },
      cl_radar_icon_scale_min: { name: 'cl_radar_icon_scale_min', value: '0.6', version: -1, source: 'default', overridden_by_cfg: false },
      hud_scaling: { name: 'hud_scaling', value: '0.95', version: 3, raw_key: 'hud_scaling$3', source: 'user_convars', overridden_by_cfg: false },
      cl_hud_color: { name: 'cl_hud_color', value: '4', version: -1, source: 'user_convars', overridden_by_cfg: false },
      safezonex: { name: 'safezonex', value: '1', version: -1, source: 'default', overridden_by_cfg: false },
      safezoney: { name: 'safezoney', value: '1', version: -1, source: 'default', overridden_by_cfg: false },
      cl_predict_body_shot_fx: { name: 'cl_predict_body_shot_fx', value: 'true', version: -1, source: 'user_convars', overridden_by_cfg: false },
      cl_predict_head_shot_fx: { name: 'cl_predict_head_shot_fx', value: 'false', version: -1, source: 'default', overridden_by_cfg: false },
      cl_predict_kill_ragdolls: { name: 'cl_predict_kill_ragdolls', value: 'true', version: -1, source: 'default', overridden_by_cfg: false },
      cl_net_buffer_ticks: { name: 'cl_net_buffer_ticks', value: '1', version: -1, source: 'autoexec', source_file: 'autoexec.cfg', overridden_by_cfg: false },
      cl_hud_telemetry_frametime_show: { name: 'cl_hud_telemetry_frametime_show', value: '2', version: -1, source: 'user_convars', overridden_by_cfg: false },
      cl_hud_telemetry_ping_show: { name: 'cl_hud_telemetry_ping_show', value: '2', version: -1, source: 'user_convars', overridden_by_cfg: false },
      cl_hud_telemetry_net_misdelivery_show: { name: 'cl_hud_telemetry_net_misdelivery_show', value: '2', version: -1, source: 'user_convars', overridden_by_cfg: false },
      cl_hud_telemetry_net_detailed: { name: 'cl_hud_telemetry_net_detailed', value: '1', version: -1, source: 'user_convars', overridden_by_cfg: false },
      rate: { name: 'rate', value: '786432', version: -1, source: 'default', overridden_by_cfg: false },
      mm_dedicated_search_maxping: { name: 'mm_dedicated_search_maxping', value: '80', version: -1, source: 'user_convars', overridden_by_cfg: false },
      volume: { name: 'volume', value: '0.45', version: -1, source: 'machine_convars', overridden_by_cfg: false },
      snd_voipvolume: { name: 'snd_voipvolume', value: '0.6', version: -1, source: 'user_convars', overridden_by_cfg: false },
      snd_headphone_eq: { name: 'snd_headphone_eq', value: '1', version: -1, source: 'machine_convars', overridden_by_cfg: false },
      snd_spatialize_lerp: { name: 'snd_spatialize_lerp', value: '0.5', version: -1, source: 'machine_convars', overridden_by_cfg: false },
      snd_steamaudio_enable_perspective_correction: { name: 'snd_steamaudio_enable_perspective_correction', value: 'true', version: -1, source: 'default', overridden_by_cfg: false },
      snd_mvp_volume: { name: 'snd_mvp_volume', value: '0.1', version: 4, raw_key: 'snd_mvp_volume$4', source: 'user_convars', overridden_by_cfg: false },
      sound_device_override: { name: 'sound_device_override', value: '', version: -1, source: 'default', overridden_by_cfg: false },
      r_fullscreen_gamma: { name: 'r_fullscreen_gamma', value: '2.4', version: -1, source: 'machine_convars', overridden_by_cfg: false },
      fps_max: { name: 'fps_max', value: '400', version: -1, source: 'machine_convars', overridden_by_cfg: false },
      cl_spec_flashbang_opacity: { name: 'cl_spec_flashbang_opacity', value: '0.5', version: -1, source: 'user_convars', overridden_by_cfg: false },
      viewmodel_fov: { name: 'viewmodel_fov', value: '68', version: -1, source: 'autoexec', source_file: 'autoexec.cfg', overridden_by_cfg: false },
      viewmodel_offset_x: { name: 'viewmodel_offset_x', value: '2.5', version: -1, source: 'autoexec', source_file: 'autoexec.cfg', overridden_by_cfg: false },
      viewmodel_offset_y: { name: 'viewmodel_offset_y', value: '0', version: -1, source: 'autoexec', source_file: 'autoexec.cfg', overridden_by_cfg: false },
      viewmodel_offset_z: { name: 'viewmodel_offset_z', value: '-1.5', version: -1, source: 'autoexec', source_file: 'autoexec.cfg', overridden_by_cfg: false },
      viewmodel_presetpos: { name: 'viewmodel_presetpos', value: '0', version: -1, source: 'autoexec', source_file: 'autoexec.cfg', overridden_by_cfg: false },
      cl_prefer_lefthanded: { name: 'cl_prefer_lefthanded', value: 'true', version: -1, source: 'user_convars', overridden_by_cfg: false },
      cl_crosshairsize: { name: 'cl_crosshairsize', value: '2', version: -1, source: 'user_convars', overridden_by_cfg: false },
      cl_crosshairgap: { name: 'cl_crosshairgap', value: '-3', version: -1, source: 'user_convars', overridden_by_cfg: false },
      cl_crosshairthickness: { name: 'cl_crosshairthickness', value: '1', version: -1, source: 'user_convars', overridden_by_cfg: false },
      cl_crosshairstyle: { name: 'cl_crosshairstyle', value: '4', version: -1, source: 'user_convars', overridden_by_cfg: false },
    },
    bindings: {
      w: { key: 'w', raw_key: 'w', action: '+forward', is_unbound: false, source: 'user_keys', overridden_by_cfg: false },
      scancode225: {
        key: 'scancode225',
        raw_key: 'scancode225',
        action: '+sprint',
        is_unbound: false,
        source: 'user_keys',
        overridden_by_cfg: false,
      },
      f: {
        key: 'f',
        raw_key: 'f',
        action: '+my_inspect',
        is_unbound: false,
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        overridden_action: '+lookatweapon',
        overridden_source: 'user_keys',
        overridden_by_cfg: true,
        vcfg_action: '+lookatweapon',
        vcfg_source: 'user_keys',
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
    analog_bindings: {
      x_axis: { key: 'x_axis', raw_key: 'X_AXIS', action: 'rightleft', source: 'user_keys' },
    },
    aliases: {
      '+my_inspect': {
        name: '+my_inspect',
        body: '+lookatweapon; r_cleardecals',
        source: 'autoexec',
        source_file: 'autoexec.cfg',
        line: 5,
      },
    },
    launch_options: { raw: '-freq 240', flags: [{ name: 'freq', raw: '-freq', value: '240' }], execs: [], convars: [], has_autoexec: false },
    files_loaded: ['cs2_machine_convars.vcfg', 'cs2_user_convars_0_slot0.vcfg', 'cs2_user_keys_0_slot0.vcfg', 'autoexec.cfg'],
    scanned_cfg_files: [{ path: 'autoexec.cfg', has_bom: false, depth: 0, via: 'autoexec', line_count: 12 }],
    exec_issues: [],
    autoexec_exists: true,
    autoexec_in_launch_options: false,
    autoexec_missing_launch: true,
    autoexec_has_bom: false,
    extra_slot_files: [],
    ignored_files: [],
    unbind_all_seen: false,
    ...overrides,
  }
}

describe('ConfigOverviewModal', () => {
  const writeTextMock = vi.fn().mockResolvedValue(undefined)

  beforeEach(() => {
    resetEscapeStackForTesting()
    resetHibernationLocks()
    localStorage.removeItem(MOUSE_DPI_STORAGE_KEY)
    mockGetAccountConfigProfile.mockReset()
    mockGetAccountConfigProfile.mockResolvedValue(createFixtureProfile())
    mockDiagnoseAccountConfig.mockReset()
    mockDiagnoseAccountConfig.mockResolvedValue({
      warning_count: 0,
      suggestion_count: 0,
      healthy: true,
      findings: [],
    } satisfies DoctorReport)
    mockCompareAccountProfiles.mockReset()
    mockGetManagedKeybinds.mockReset()
    mockGetManagedKeybinds.mockResolvedValue({
      autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
      autoexec_exists: true,
      has_managed_block: false,
      malformed_block: false,
      autoexec_in_launch_options: false,
      entries: [],
      conflicts: [],
      handwritten_binds: [],
    } satisfies ManagedKeybindsState)
    mockSaveManagedKeybind.mockReset()
    mockSaveManagedKeybind.mockResolvedValue({
      autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
      created: false,
      entry_count: 1,
      removed_block: false,
      entries: [],
      conflicts: [],
      changes: [],
    })
    mockClearManagedKeybinds.mockReset()
    mockClearManagedKeybinds.mockResolvedValue({
      autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
      created: false,
      entry_count: 0,
      removed_block: true,
      entries: [],
      conflicts: [],
      changes: [],
    })
    mockGetManagedScripts.mockReset()
    mockGetManagedScripts.mockResolvedValue({
      autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
      autoexec_exists: true,
      has_managed_block: false,
      malformed_block: false,
      autoexec_in_launch_options: true,
      scripts: [],
      conflicts: [],
      handwritten_aliases: [],
    } satisfies ManagedScriptsState)
    mockSaveManagedScript.mockReset()
    mockSaveManagedScript.mockResolvedValue({
      autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
      created: false,
      script_count: 1,
      removed_block: false,
      scripts: [],
      conflicts: [],
      diagnostics: [],
      bound_keys_affected: ['alt'],
      changes: [],
    })
    mockDeleteManagedScript.mockReset()
    mockDeleteManagedScript.mockResolvedValue({
      autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
      created: false,
      script_count: 0,
      removed_block: true,
      scripts: [],
      conflicts: [],
      diagnostics: [],
      bound_keys_affected: [],
      changes: [],
    })
    mockClearManagedScripts.mockReset()
    mockClearManagedScripts.mockResolvedValue({
      autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
      created: false,
      script_count: 0,
      removed_block: true,
      scripts: [],
      conflicts: [],
      diagnostics: [],
      bound_keys_affected: [],
      changes: [],
    })
    mockGetManagedConvars.mockReset()
    mockGetManagedConvars.mockResolvedValue({
      autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
      autoexec_exists: true,
      has_managed_block: false,
      malformed_block: false,
      autoexec_in_launch_options: true,
      entries: [],
    } satisfies ManagedConvarsState)
    mockSaveManagedConvars.mockReset()
    mockSaveManagedConvars.mockResolvedValue({
      autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
      created: false,
      entry_count: 2,
      removed_block: false,
      entries: [],
      changes: [],
    })
    mockClearManagedConvars.mockReset()
    mockClearManagedConvars.mockResolvedValue({
      autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
      created: false,
      entry_count: 0,
      removed_block: true,
      entries: [],
      changes: [],
    })
    mockSaveConfigCardFile.mockReset()
    mockSaveConfigCardFile.mockResolvedValue('C:\\Users\\test\\card.png')
    mockGetCrosshairState.mockReset()
    mockGetCrosshairState.mockResolvedValue({ share_code: 'CSGO-TEST-12345' })
    mockApplyConfigDoctorFix.mockReset()
    mockApplyConfigDoctorFix.mockResolvedValue({
      fix_kind: 'missing_autoexec_launch',
      summary: '已向启动项补充 +exec autoexec.cfg（已留底备份）',
      fixed_items: ['+exec autoexec.cfg'],
      backup_paths: [],
      changes: [],
    })
    mockIsSteamRunning.mockReset()
    mockIsSteamRunning.mockResolvedValue(false)
    mockShutdownSteam.mockReset()
    mockShutdownSteam.mockResolvedValue(undefined)
    mockIsCS2Running.mockReset()
    mockIsCS2Running.mockResolvedValue(false)
    writeTextMock.mockClear()
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: writeTextMock },
      configurable: true,
    })
  })

  afterEach(() => {
    resetEscapeStackForTesting()
    resetHibernationLocks()
  })

  it('renders 5 parameter sections, keybind summary jump card, missing +exec autoexec alert, override highlight, and live DPI/eDPI/m_yaw', async () => {
    const wrapper = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'ZywOo_CS2' },
    })
    await flushPromises()

    expect(mockGetAccountConfigProfile).toHaveBeenCalledWith('123456789')

    const text = wrapper.text()
    // 5 clean parameter sections + keybind summary jump card
    expect(text).toContain('鼠标与灵敏度')
    expect(text).toContain('雷达与 HUD')
    expect(text).toContain('网络与帧率显示')
    expect(text).toContain('音频与视觉')
    expect(text).toContain('持枪视角、准星与按键摘要')

    // Missing +exec autoexec.cfg warning
    expect(wrapper.find('.autoexec-missing-banner').exists()).toBe(true)
    expect(wrapper.find('.autoexec-missing-banner').text()).toContain('+exec autoexec.cfg')

    // Non-default m_yaw alert
    expect(wrapper.find('.myaw-alert').exists()).toBe(true)
    expect(wrapper.find('.myaw-alert').text()).toContain('0.0165')

    // Default DPI = 800, sensitivity = 2.0 -> eDPI = 1600
    expect(wrapper.find('[data-testid="edpi-value"]').text()).toBe('1600')

    // Switch DPI preset to 400 -> eDPI updates to 800 & persists in localStorage
    await wrapper.find('[data-testid="dpi-preset-400"]').trigger('click')
    expect(wrapper.find('[data-testid="edpi-value"]').text()).toBe('800')
    expect(localStorage.getItem(MOUSE_DPI_STORAGE_KEY)).toBe('400')

    // Autoexec override highlight shows overridden .vcfg value 1.5
    expect(text).toContain('1.5')

    // Clicking keybind summary jump switches directly to Keybinds & Scripts tab
    await wrapper.get('[data-testid="jump-keybinds-tab"]').trigger('click')
    expect(wrapper.find('[data-testid="keybinds-scripts-tab"]').exists()).toBe(true)
  })

  it('decouples plain bindings, alias/toggle scripts, and <unbound>/analog lists inside the Keybinds & Scripts tab', async () => {
    const wrapper = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'ZywOo_CS2', initialTab: 'keybinds' },
    })
    await flushPromises()

    const bindingsText = wrapper.find('[data-testid="section-bindings"]').text()
    // Physical scancode readable label + raw key preserved
    expect(bindingsText).toContain('左 Shift')
    expect(bindingsText).toContain('scancode225')
    // Plain alias shown cleanly with jump pill to Scripts sub-view
    expect(bindingsText).toContain('+my_inspect')
    expect(bindingsText).toContain('alias · 查看定义')
    // <unbound> and analogbindings collapsed by default
    expect(wrapper.find('[data-testid="unbound-list"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="analog-list"]').exists()).toBe(false)

    // Toggle open <unbound> and analogbindings
    await wrapper.find('[data-testid="toggle-unbound"]').trigger('click')
    expect(wrapper.find('[data-testid="unbound-list"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="unbound-list"]').text()).toContain('已解绑')

    await wrapper.find('[data-testid="toggle-analog"]').trigger('click')
    expect(wrapper.find('[data-testid="analog-list"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="analog-list"]').text()).toContain('X_AXIS')

    // Switch to Scripts & Logic sub-view -> standalone alias definition rendered cleanly
    await wrapper.get('[data-testid="subtab-scripts"]').trigger('click')
    expect(wrapper.find('[data-testid="plain-aliases-group"]').text()).toContain('+lookatweapon; r_cleardecals')
  })

  it('supports quick-jump to Viewmodel/Crosshair, collapsible full ConVars search, copy command, and Escape dismissal', async () => {
    const wrapper = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'ZywOo_CS2' },
    })
    await flushPromises()

    // Quick-jump emits
    await wrapper.find('[data-testid="jump-viewmodel"]').trigger('click')
    await wrapper.find('[data-testid="jump-crosshair"]').trigger('click')
    expect(wrapper.emitted('open-viewmodel')).toHaveLength(1)
    expect(wrapper.emitted('open-crosshair')).toHaveLength(1)

    // Copy console command
    await wrapper.find('[data-testid="copy-convar-sensitivity"]').trigger('click')
    expect(writeTextMock).toHaveBeenCalledWith('sensitivity 2.0')

    // Collapsible full ConVars table
    expect(wrapper.find('[data-testid="all-convars-table"]').exists()).toBe(false)
    await wrapper.find('[data-testid="toggle-all-convars"]').trigger('click')
    expect(wrapper.find('[data-testid="all-convars-table"]').exists()).toBe(true)
    await wrapper.find('[data-testid="all-convars-search"]').setValue('cl_net_buffer_ticks')
    expect(wrapper.find('[data-testid="all-convars-table"]').text()).toContain('cl_net_buffer_ticks')

    // Escape closes via modalStack
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('filters bindings by search in Keybinds tab and updates custom DPI live in Overview tab', async () => {
    const wrapper = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'ZywOo_CS2' },
    })
    await flushPromises()

    // Custom DPI input updates eDPI & persists to localStorage
    await wrapper.find('[data-testid="dpi-custom-input"]').setValue('1000')
    expect(wrapper.find('[data-testid="edpi-value"]').text()).toBe('2000')
    expect(localStorage.getItem(MOUSE_DPI_STORAGE_KEY)).toBe('1000')

    // Switch to Keybinds tab and filter by search term matching scancode label
    await wrapper.get('[data-testid="tab-btn-keybinds"]').trigger('click')
    await wrapper.find('[data-testid="binding-search"]').setValue('scancode225')
    const rows = wrapper.findAll('.clean-bind-row')
    expect(rows).toHaveLength(1)
    expect(rows[0].text()).toContain('左 Shift')
  })

  it('opens Config Doctor tab via initialTab="doctor", displays structured checklist categories, and forwards read-only navigation emits', async () => {
    const doctorFixture: DoctorReport = {
      warning_count: 1,
      suggestion_count: 1,
      passed_count: 7,
      healthy: false,
      findings: [
        {
          id: 'utf8_bom:autoexec.cfg',
          severity: 'warning',
          category: 'files',
          title: '配置文件包含 UTF-8 BOM 头：autoexec.cfg',
          detail: '建议另存为无 BOM UTF-8。',
          evidence: ['autoexec.cfg'],
          action_kind: 'open_cfg',
          action_target: 'autoexec.cfg',
        },
        {
          id: 'deprecated_launch_flags',
          severity: 'suggestion',
          category: 'launch',
          title: '启动项包含过时参数（-high）',
          detail: '建议清理旧参数。',
          evidence: ['-high'],
          action_kind: 'launch_options',
          action_target: '',
        },
      ],
    }
    mockDiagnoseAccountConfig.mockResolvedValue(doctorFixture)

    const wrapper = mount(ConfigOverviewModal, {
      props: {
        visible: true,
        accountId: '123456789',
        username: 'ZywOo_CS2',
        initialTab: 'doctor',
      },
    })
    await flushPromises()

    expect(mockDiagnoseAccountConfig).toHaveBeenCalledWith('123456789')
    expect(wrapper.find('[data-testid="tab-btn-doctor"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.find('[data-testid="config-doctor-panel"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="doctor-category-files"]').text()).toContain('UTF-8 BOM')
    expect(wrapper.find('[data-testid="doctor-category-launch"]').text()).toContain('-high')

    await wrapper.find('[data-testid="doctor-action-utf8_bom:autoexec.cfg"]').trigger('click')
    expect(wrapper.emitted('open-cfg-file')?.[0]).toEqual(['autoexec.cfg'])

    await wrapper.find('[data-testid="doctor-action-deprecated_launch_flags"]').trigger('click')
    expect(wrapper.emitted('focus-launch-options')).toHaveLength(1)
  })

  it('switches from overview tab to Config Doctor tab and renders healthy state when clean', async () => {
    const wrapper = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'ZywOo_CS2' },
    })
    await flushPromises()

    await wrapper.find('[data-testid="tab-btn-doctor"]').trigger('click')
    expect(wrapper.find('[data-testid="doctor-healthy"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('配置健康')
  })

  it('switches to Cross-Account Comparison tab, selects another local Steam account, and renders semantic diff', async () => {
    const mockReport: SemanticDiffReport = {
      mode: 'cross_account',
      left_label: '123456789',
      right_label: '987654321',
      live_autoexec_exists: true,
      left_launch_options_raw: '-freq 240 +exec autoexec.cfg',
      right_launch_options_raw: '-freq 144 +exec autoexec.cfg',
      left_aliases: {},
      right_aliases: {},
      convars: [
        {
          name: 'cl_radar_scale',
          status: 'modified',
          left_value: '0.4',
          right_value: '0.6',
          left_source: 'user_convars',
          right_source: 'user_convars',
          shared_autoexec_override: false,
          underlying_vcfg_differs: false,
        },
        {
          name: 'sensitivity',
          status: 'same',
          left_value: '2.0',
          right_value: '2.0',
          left_source: 'autoexec',
          right_source: 'autoexec',
          left_vcfg_value: '1.5',
          right_vcfg_value: '2.2',
          shared_autoexec_override: true,
          underlying_vcfg_differs: true,
        },
      ],
      bindings: [
        {
          key: 'mouse4',
          raw_key: 'MOUSE4',
          status: 'modified',
          left_action: 'slot7',
          right_action: 'slot8',
          left_is_unbound: false,
          right_is_unbound: false,
          left_source: 'user_keys',
          right_source: 'user_keys',
          shared_autoexec_override: false,
          underlying_vcfg_differs: false,
        },
      ],
      launch_options: [
        {
          key: '-freq',
          kind: 'flag',
          status: 'modified',
          left_value: '240',
          right_value: '144',
        },
      ],
      summary: {
        convar_total: 2,
        convar_changed: 1,
        convar_added: 0,
        convar_removed: 0,
        convar_modified: 1,
        convar_same: 1,
        binding_total: 1,
        binding_changed: 1,
        binding_added: 0,
        binding_removed: 0,
        binding_modified: 1,
        binding_same: 0,
        launch_option_total: 1,
        launch_option_changed: 1,
        shared_autoexec_overrides: 1,
        underlying_vcfg_diff_count: 1,
      },
    }
    mockCompareAccountProfiles.mockResolvedValue(mockReport)

    const accounts: UserCardInfo[] = [
      { account_id: '123456789', steam64: '76561198000000001', username: 'MainAcc', avatar_url: '', is_recent: true, notes: '', account_name: 'main', remember_password: true },
      { account_id: '987654321', steam64: '76561198000000002', username: 'AltAcc', avatar_url: '', is_recent: false, notes: '', account_name: 'alt1', remember_password: false },
      { account_id: '555555555', steam64: '76561198000000003', username: 'SmurfAcc', avatar_url: '', is_recent: false, notes: '', account_name: 'alt2', remember_password: false },
    ]

    const wrapper = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'MainAcc', accounts },
    })
    await flushPromises()

    await wrapper.get('[data-testid="tab-compare"]').trigger('click')
    await flushPromises()

    expect(mockCompareAccountProfiles).toHaveBeenCalledWith('123456789', '987654321')
    expect(wrapper.text()).toContain('cl_radar_scale')
    expect(wrapper.text()).toContain('共用 autoexec 覆盖')
    expect(wrapper.text()).toContain('-freq')

    // Switching right-side account triggers a fresh cross-account diff
    await wrapper.get('[data-testid="compare-target-select"]').setValue('555555555')
    await flushPromises()
    expect(mockCompareAccountProfiles).toHaveBeenLastCalledWith('123456789', '555555555')
  })

  it('shows guidance when no other local Steam accounts are available to compare', async () => {
    const wrapper = mount(ConfigOverviewModal, {
      props: {
        visible: true,
        accountId: '123456789',
        username: 'OnlyAcc',
        accounts: [
          { account_id: '123456789', steam64: '76561198000000001', username: 'OnlyAcc', avatar_url: '', is_recent: true, notes: '', account_name: 'only', remember_password: true },
        ],
      },
    })
    await flushPromises()

    await wrapper.get('[data-testid="tab-compare"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('目前只有一个本地 Steam 账号')
  })

  it('applies CS2 viewmodel_presetpos=3 (Classic) in Section 5 summary instead of Desktop defaults', async () => {
    const base = createFixtureProfile()
    mockGetAccountConfigProfile.mockResolvedValue({
      ...base,
      convars: {
        ...base.convars,
        viewmodel_fov: { name: 'viewmodel_fov', value: '60', version: -1, source: 'default', overridden_by_cfg: false },
        viewmodel_offset_x: { name: 'viewmodel_offset_x', value: '1', version: -1, source: 'default', overridden_by_cfg: false },
        viewmodel_offset_y: { name: 'viewmodel_offset_y', value: '1', version: -1, source: 'default', overridden_by_cfg: false },
        viewmodel_offset_z: { name: 'viewmodel_offset_z', value: '-1.5', version: -1, source: 'default', overridden_by_cfg: false },
        viewmodel_presetpos: { name: 'viewmodel_presetpos', value: '3', version: -1, source: 'user_convars', overridden_by_cfg: false },
        cl_prefer_lefthanded: { name: 'cl_prefer_lefthanded', value: 'false', version: -1, source: 'default', overridden_by_cfg: false },
      },
    })

    const wrapper = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'ClassicPlayer' },
    })
    await flushPromises()

    const vmSectionText = wrapper.find('[data-testid="section-vm-ch"]').text()
    expect(vmSectionText).toContain('FOV 68 · X 2.5 Y 0 Z -1.5 · 右手')
    expect(vmSectionText).toContain('账号配置')
  })

  it('renders informational banner when non-empty extra_slot_files (slot1..3) are detected', async () => {
    // Empty extra_slot_files -> banner absent
    const wrapperEmpty = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'MainAcc' },
    })
    await flushPromises()
    expect(wrapperEmpty.find('[data-testid="extra-slot-files-banner"]').exists()).toBe(false)

    // Non-empty extra_slot_files -> banner shown with filenames
    mockGetAccountConfigProfile.mockResolvedValue(
      createFixtureProfile({
        extra_slot_files: ['cs2_user_convars_0_slot1.vcfg', 'cs2_user_keys_0_slot2.vcfg'],
      }),
    )
    const wrapperWithSlots = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'SplitScreenAcc' },
    })
    await flushPromises()

    const banner = wrapperWithSlots.find('[data-testid="extra-slot-files-banner"]')
    expect(banner.exists()).toBe(true)
    expect(banner.text()).toContain('cs2_user_convars_0_slot1.vcfg')
    expect(banner.text()).toContain('cs2_user_keys_0_slot2.vcfg')
  })

  it('renders structured BindingLogicCard, filters logic bindings, and executes managed autoexec keybind edit & clear flows', async () => {
    const base = createFixtureProfile()
    mockGetAccountConfigProfile.mockResolvedValue({
      ...base,
      bindings: {
        ...base.bindings,
        c: {
          key: 'c',
          raw_key: 'c',
          action: 'toggle cl_radar_scale 0.4 0.85',
          is_unbound: false,
          source: 'autoexec',
          source_file: 'autoexec.cfg',
          overridden_by_cfg: false,
          logic: {
            kind: 'toggle',
            summary: '循环切换 cl_radar_scale（0.4 → 0.85）',
            convar: 'cl_radar_scale',
            values: ['0.4', '0.85'],
            is_cyclic: true,
            steps: [
              { label: '状态 1', commands: ['cl_radar_scale 0.4'], next_target: '状态 2' },
              { label: '状态 2', commands: ['cl_radar_scale 0.85'], next_target: '状态 1' },
            ],
          },
        },
      },
    })
    mockGetManagedKeybinds.mockResolvedValue({
      autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
      autoexec_exists: true,
      has_managed_block: true,
      malformed_block: false,
      autoexec_in_launch_options: true,
      entries: [
        { key: 'c', raw_key: 'c', action: 'toggle cl_radar_scale 0.4 0.85', is_unbound: false, line: 20 },
      ],
      conflicts: [
        {
          key: 'c',
          raw_key: 'c',
          kind: 'bind',
          action: 'slot6',
          source_file: 'autoexec.cfg',
          line: 4,
          raw: 'bind "c" "slot6"',
          position: 'before_block',
          overrides: false,
        },
      ],
      handwritten_binds: [],
    } satisfies ManagedKeybindsState)

    const wrapper = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'ZywOo_CS2', initialTab: 'keybinds' },
      global: { stubs: { Teleport: true } },
    })
    await flushPromises()

    // In Keybinds sub-view: compact jump pill shown instead of giant inline card
    expect(wrapper.find('[data-testid="jump-logic-c"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="binding-logic-card-toggle"]').exists()).toBe(false)

    // Clicking jump pill switches cleanly to Scripts & Logic sub-view showing structured BindingLogicCard
    await wrapper.get('[data-testid="jump-logic-c"]').trigger('click')
    expect(wrapper.find('[data-testid="binding-logic-card-toggle"]').exists()).toBe(true)

    // Edit c via slide-over drawer -> save calls saveManagedKeybind & emits keybinds-changed
    await wrapper.get('[data-testid="tab-btn-keybinds"]').trigger('click')
    await wrapper.get('[data-testid="edit-bind-c"]').trigger('click')
    expect(wrapper.find('[data-testid="keybind-editor-panel"]').exists()).toBe(true)
    await wrapper.get('[data-testid="keybind-action-input"]').setValue('slot7')
    await wrapper.get('[data-testid="keybind-submit-btn"]').trigger('click')
    await flushPromises()

    expect(mockSaveManagedKeybind).toHaveBeenCalledWith({
      mode: 'upsert',
      key: 'c',
      action: 'slot7',
      previous_key: 'c',
      unbind_previous_key: false,
    })
    expect(wrapper.emitted('keybinds-changed')).toHaveLength(1)

    // Managed keybinds are fused directly into the Keybinds view (no separate 3rd sub-tab)
    expect(wrapper.find('[data-testid="subtab-managed"]').exists()).toBe(false)

    // Collapsible handwritten conflict pill expands conflicts details on demand
    expect(wrapper.find('[data-testid="managed-conflicts-banner"]').exists()).toBe(false)
    await wrapper.get('[data-testid="toggle-managed-conflicts"]').trigger('click')
    expect(wrapper.find('[data-testid="managed-conflicts-banner"]').text()).toContain('autoexec.cfg:4')

    // Native 「已改写」 filter chip narrows to managed entries with inline 还原 action
    await wrapper.get('[data-testid="filter-managed-bindings"]').trigger('click')
    expect(wrapper.find('[data-testid="remove-managed-c"]').exists()).toBe(true)
    await wrapper.get('[data-testid="remove-managed-c"]').trigger('click')
    await flushPromises()
    expect(mockSaveManagedKeybind).toHaveBeenLastCalledWith({
      mode: 'remove',
      key: 'c',
      action: '',
      previous_key: '',
      unbind_previous_key: false,
    })

    // Re-open editor drawer, then trigger one-click clear directly from status strip -> confirms & closes stale drawer
    await wrapper.get('[data-testid="btn-add-keybind"]').trigger('click')
    expect(wrapper.find('[data-testid="keybind-editor-panel"]').exists()).toBe(true)

    await wrapper.get('[data-testid="btn-clear-managed-keybinds"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('.confirm-modal-box').exists()).toBe(true)
    await wrapper.get('.confirm-modal-box .btn-danger').trigger('click')
    await flushPromises()

    expect(mockClearManagedKeybinds).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="keybind-editor-panel"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('guards managed keybind saves with confirmIfCS2Running and cancels stale ConfirmModal when closing modal', async () => {
    mockIsCS2Running.mockResolvedValue(true)

    const wrapper = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'ZywOo_CS2', initialTab: 'keybinds' },
      global: { stubs: { Teleport: true } },
    })
    await flushPromises()

    await wrapper.get('[data-testid="btn-add-keybind"]').trigger('click')
    await wrapper.get('[data-testid="keybind-key-input"]').setValue('mouse4')
    await wrapper.get('[data-testid="keybind-action-input"]').setValue('slot7')
    await wrapper.get('[data-testid="keybind-submit-btn"]').trigger('click')
    await flushPromises()

    // Confirm modal shown, save not yet called
    expect(wrapper.find('.confirm-modal-box').text()).toContain('检测到 CS2 正在运行')
    expect(mockSaveManagedKeybind).not.toHaveBeenCalled()

    // Closing parent modal dismisses stale confirm state cleanly
    await wrapper.setProps({ visible: false })
    await flushPromises()
    await wrapper.setProps({ visible: true })
    await flushPromises()
    expect(wrapper.find('.confirm-modal-box').exists()).toBe(false)

    // Trigger unbind while CS2 running and confirm -> executes saveManagedKeybind(mode='unbind')
    await wrapper.get('[data-testid="unbind-bind-w"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('.confirm-modal-box').text()).toContain('检测到 CS2 正在运行')
    await wrapper.get('.confirm-modal-box .btn-primary').trigger('click')
    await flushPromises()
    expect(mockSaveManagedKeybind).toHaveBeenCalledWith({
      mode: 'unbind',
      key: 'w',
      action: '',
      previous_key: '',
      unbind_previous_key: false,
    })
    wrapper.unmount()
  })

  it('supports creating, deleting, and clearing managed custom alias scripts inside Scripts & Logic sub-view', async () => {
    mockGetManagedScripts.mockResolvedValue({
      autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
      autoexec_exists: true,
      has_managed_block: true,
      malformed_block: false,
      autoexec_in_launch_options: true,
      scripts: [
        {
          id: 'cs2b_radar',
          title: '按住放大雷达',
          kind: 'hold_release',
          press_commands: ['cl_radar_scale 0.35'],
          release_commands: ['cl_radar_scale 0.7'],
          entry_action: '+cs2b_radar',
          generated_aliases: ['+cs2b_radar', '-cs2b_radar'],
          line: 10,
        },
      ],
      conflicts: [],
      handwritten_aliases: [],
    } satisfies ManagedScriptsState)

    const wrapper = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'ZywOo_CS2', initialTab: 'keybinds' },
      global: { stubs: { Teleport: true } },
    })
    await flushPromises()

    await wrapper.get('[data-testid="subtab-scripts"]').trigger('click')
    expect(wrapper.find('[data-testid="managed-script-card-cs2b_radar"]').text()).toContain('按住放大雷达')

    // Create new script via ScriptEditorDrawer
    await wrapper.get('[data-testid="btn-add-script"]').trigger('click')
    expect(wrapper.find('[data-testid="script-editor-panel"]').exists()).toBe(true)
    await wrapper.get('[data-testid="script-preset-preset-volume-cycle"]').trigger('click')
    await wrapper.get('[data-testid="script-bind-key-input"]').setValue('p')
    await wrapper.get('[data-testid="script-submit-btn"]').trigger('click')
    await flushPromises()

    expect(mockSaveManagedScript).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="script-editor-panel"]').exists()).toBe(false)

    // Delete managed script -> confirm modal -> calls deleteManagedScript
    await wrapper.get('[data-testid="delete-managed-script-cs2b_radar"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('.confirm-modal-box').exists()).toBe(true)
    await wrapper.get('.confirm-modal-box .btn-danger').trigger('click')
    await flushPromises()
    expect(mockDeleteManagedScript).toHaveBeenCalledWith({
      id: 'cs2b_radar',
      remove_bound_keybinds: false,
    })

    // Clear all managed scripts -> confirm modal -> calls clearManagedScripts(true)
    await wrapper.get('[data-testid="btn-clear-managed-scripts"]').trigger('click')
    await flushPromises()
    await wrapper.get('.confirm-modal-box .btn-danger').trigger('click')
    await flushPromises()
    expect(mockClearManagedScripts).toHaveBeenCalledWith(true)

    wrapper.unmount()
  })

  it('refreshes managed keybinds and scripts live when initialProfile updates while modal stays open underneath a child modal', async () => {
    const baseProfile = createFixtureProfile()
    const wrapper = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'ZywOo_CS2', initialProfile: baseProfile },
    })
    await flushPromises()

    const kbCallsBefore = mockGetManagedKeybinds.mock.calls.length
    const scCallsBefore = mockGetManagedScripts.mock.calls.length

    // Opening autoexec.cfg emits open-cfg-file without emitting close
    await wrapper.get('[data-testid="btn-open-autoexec-cfg"]').trigger('click')
    expect(wrapper.emitted('open-cfg-file')?.[0]).toEqual(['autoexec.cfg'])
    expect(wrapper.emitted('close')).toBeUndefined()

    // Child modal saves and parent LocalBackupView pushes refreshed initialProfile
    await wrapper.setProps({
      initialProfile: { ...baseProfile, autoexec_in_launch_options: true, autoexec_missing_launch: false },
    })
    await flushPromises()

    expect(mockGetManagedKeybinds.mock.calls.length).toBeGreaterThan(kbCallsBefore)
    expect(mockGetManagedScripts.mock.calls.length).toBeGreaterThan(scCallsBefore)
    wrapper.unmount()
  })

  it('supports inline visual editing of radar/audio/telemetry/sensitivity convars with live eDPI update, single restore, and clear-all', async () => {
    mockGetManagedConvars.mockResolvedValue({
      autoexec_path: 'C:\\cs2\\game\\csgo\\cfg\\autoexec.cfg',
      autoexec_exists: true,
      has_managed_block: true,
      malformed_block: false,
      autoexec_in_launch_options: true,
      entries: [{ name: 'sensitivity', value: '2', line: 3 }],
    } satisfies ManagedConvarsState)

    const wrapper = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'ZywOo_CS2' },
      global: { stubs: { Teleport: true } },
    })
    await flushPromises()

    // Enter visual edit mode
    await wrapper.get('[data-testid="toggle-edit-convars"]').trigger('click')
    expect(wrapper.find('[data-testid="convar-edit-bar"]').exists()).toBe(true)

    // Hardware-bound sound_device_override stays read-only (no input/slider/switch)
    expect(wrapper.find('[data-testid="input-convar-sound_device_override"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="convar-row-sound_device_override"]').text()).toContain('不写入通用 autoexec.cfg')

    // Adjust sensitivity -> live eDPI updates immediately (800 * 1.5 = 1200)
    await wrapper.get('[data-testid="input-convar-sensitivity"]').setValue('1.5')
    expect(wrapper.get('[data-testid="edpi-value"]').text()).toBe('1200')

    // Toggle radar always centered boolean switch (was false -> 1)
    await wrapper.get('[data-testid="switch-convar-cl_radar_always_centered"]').trigger('click')

    // Change telemetry frametime enum select (was 2 -> 1)
    await wrapper.get('[data-testid="select-convar-cl_hud_telemetry_frametime_show"]').setValue('1')

    // Save batch to autoexec.cfg (no CS2-running blocking dialog)
    await wrapper.get('[data-testid="btn-save-managed-convars"]').trigger('click')
    await flushPromises()
    expect(mockSaveManagedConvars).toHaveBeenCalledWith({
      updates: {
        sensitivity: '1.5',
        cl_radar_always_centered: '1',
        cl_hud_telemetry_frametime_show: '1',
      },
      remove_keys: undefined,
    })

    // Re-enter edit mode -> restore single managed key -> save with remove_keys
    await wrapper.get('[data-testid="toggle-edit-convars"]').trigger('click')
    await wrapper.get('[data-testid="remove-managed-convar-sensitivity"]').trigger('click')
    await wrapper.get('[data-testid="btn-save-managed-convars"]').trigger('click')
    await flushPromises()
    expect(mockSaveManagedConvars).toHaveBeenLastCalledWith({
      updates: undefined,
      remove_keys: ['sensitivity'],
    })

    // Clear all managed convars via confirm dialog
    await wrapper.get('[data-testid="toggle-edit-convars"]').trigger('click')
    await wrapper.get('[data-testid="btn-clear-managed-convars"]').trigger('click')
    await flushPromises()
    await wrapper.get('.confirm-modal-box .btn-danger').trigger('click')
    await flushPromises()
    expect(mockClearManagedConvars).toHaveBeenCalledTimes(1)

    wrapper.unmount()
  })

  it('opens ConfigCardModal from overview header and closes only the card modal on Escape (LIFO)', async () => {
    const wrapper = mount(ConfigOverviewModal, {
      props: {
        visible: true,
        accountId: '123456789',
        username: 'ZywOo_CS2',
        videoResolutionText: '1280 × 960 (4:3)',
        videoRefreshRateText: '240 Hz',
        crosshairShareCode: 'CSGO-CARD-CODE',
      },
      global: { stubs: { Teleport: true } },
    })
    await flushPromises()

    await wrapper.get('[data-testid="btn-open-config-card"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="config-card-modal"]').exists()).toBe(true)

    // First Escape closes only ConfigCardModal, keeping ConfigOverviewModal open
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()
    expect(wrapper.find('[data-testid="config-card-modal"]').exists()).toBe(false)
    expect(wrapper.emitted('close')).toBeUndefined()

    // Second Escape closes ConfigOverviewModal
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('supports confirmed one-click Config Doctor fixes for mechanical issues with confirmation dialog', async () => {
    mockDiagnoseAccountConfig.mockResolvedValue({
      warning_count: 1,
      suggestion_count: 1,
      passed_count: 6,
      healthy: false,
      findings: [],
      checks: [
        {
          id: 'missing_autoexec_launch',
          category: 'launch',
          name: '启动项自动加载 autoexec',
          status: 'warning',
          summary: '目录里有 autoexec.cfg，但启动项里没加 +exec autoexec.cfg',
          evidence: ['autoexec.cfg'],
          action_kind: 'launch_options',
          action_target: '+exec autoexec.cfg',
        },
        {
          id: 'deprecated_launch_flags',
          category: 'launch',
          name: '过时的 CS:GO 启动参数',
          status: 'suggestion',
          summary: '有 1 个旧版启动参数',
          evidence: ['-novid'],
          action_kind: 'launch_options',
          action_target: '',
        },
      ],
    } satisfies DoctorReport)

    const wrapper = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'ZywOo_CS2', initialTab: 'doctor' },
      global: { stubs: { Teleport: true } },
    })
    await flushPromises()

    await wrapper.get('[data-testid="doctor-fix-missing_autoexec_launch"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('.confirm-modal-box').exists()).toBe(true)
    expect(mockApplyConfigDoctorFix).not.toHaveBeenCalled()

    await wrapper.get('.confirm-modal-box .btn-primary').trigger('click')
    await flushPromises()
    expect(mockApplyConfigDoctorFix).toHaveBeenCalledWith('123456789', 'missing_autoexec_launch', '')

    // When Steam is running during a launch-option fix, prompt to exit Steam first
    mockApplyConfigDoctorFix.mockClear()
    mockIsSteamRunning.mockResolvedValueOnce(true)
    await wrapper.get('[data-testid="doctor-fix-deprecated_launch_flags"]').trigger('click')
    await flushPromises()
    await wrapper.get('.confirm-modal-box .btn-primary').trigger('click')
    await flushPromises()
    expect(wrapper.find('.confirm-modal-box').text()).toContain('检测到 Steam 正在运行')
    expect(mockApplyConfigDoctorFix).not.toHaveBeenCalled()

    await wrapper.get('.confirm-modal-box .btn-primary').trigger('click')
    await flushPromises()
    expect(mockShutdownSteam).toHaveBeenCalledTimes(1)
    expect(mockApplyConfigDoctorFix).toHaveBeenCalledWith('123456789', 'deprecated_launch_flags', '')
    wrapper.unmount()
  })
})
