import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import ConfigOverviewModal from './ConfigOverviewModal.vue'
import type { ConfigProfile, DoctorReport, SemanticDiffReport, UserCardInfo } from '../types'
import { MOUSE_DPI_STORAGE_KEY } from '../utils/configOverview'
import { resetEscapeStackForTesting } from '../utils/modalStack'

const mockGetAccountConfigProfile = vi.fn()
const mockDiagnoseAccountConfig = vi.fn()
const mockCompareAccountProfiles = vi.fn()

vi.mock('../utils/wails', () => ({
  getAccountConfigProfile: (...args: unknown[]) => mockGetAccountConfigProfile(...args),
  diagnoseAccountConfig: (...args: unknown[]) => mockDiagnoseAccountConfig(...args),
  compareAccountProfiles: (...args: unknown[]) => mockCompareAccountProfiles(...args),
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
    writeTextMock.mockClear()
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: writeTextMock },
      configurable: true,
    })
  })

  afterEach(() => {
    resetEscapeStackForTesting()
  })

  it('renders 6 core sections, missing +exec autoexec alert, override highlight, and live DPI/eDPI/m_yaw', async () => {
    const wrapper = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'ZywOo_CS2' },
    })
    await flushPromises()

    expect(mockGetAccountConfigProfile).toHaveBeenCalledWith('123456789')

    const text = wrapper.text()
    // 6 sections present
    expect(text).toContain('鼠标与灵敏度')
    expect(text).toContain('雷达与 HUD')
    expect(text).toContain('网络与遥测')
    expect(text).toContain('音频与视觉')
    expect(text).toContain('持枪视角与准星')
    expect(text).toContain('按键绑定')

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
  })

  it('renders scancode & alias bindings, hides <unbound> and analogbindings by default, and toggles them open', async () => {
    const wrapper = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'ZywOo_CS2' },
    })
    await flushPromises()

    const bindingsText = wrapper.find('[data-testid="section-bindings"]').text()
    // Physical scancode readable label + raw key preserved
    expect(bindingsText).toContain('左 Shift')
    expect(bindingsText).toContain('scancode225')
    // Alias translation & expansion
    expect(bindingsText).toContain('+my_inspect')
    expect(bindingsText).toContain('自定义别名')
    // <unbound> and analogbindings collapsed by default
    expect(wrapper.find('[data-testid="unbound-list"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="analog-list"]').exists()).toBe(false)

    // Toggle open <unbound> and analogbindings
    await wrapper.find('[data-testid="toggle-unbound"]').trigger('click')
    expect(wrapper.find('[data-testid="unbound-list"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="unbound-list"]').text()).toContain('<unbound>')

    await wrapper.find('[data-testid="toggle-analog"]').trigger('click')
    expect(wrapper.find('[data-testid="analog-list"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="analog-list"]').text()).toContain('X_AXIS')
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

  it('filters bindings by category/search, expands alias body, and updates custom DPI live', async () => {
    const wrapper = mount(ConfigOverviewModal, {
      props: { visible: true, accountId: '123456789', username: 'ZywOo_CS2' },
    })
    await flushPromises()

    // Expand alias body inline
    const aliasBtn = wrapper.find('.btn-alias-expand')
    expect(aliasBtn.exists()).toBe(true)
    expect(wrapper.find('.alias-body-box').exists()).toBe(false)
    await aliasBtn.trigger('click')
    expect(wrapper.find('.alias-body-box').text()).toContain('+lookatweapon; r_cleardecals')

    // Filter by search term matching scancode label
    await wrapper.find('[data-testid="binding-search"]').setValue('scancode225')
    const rows = wrapper.findAll('.binding-row')
    expect(rows).toHaveLength(1)
    expect(rows[0].text()).toContain('左 Shift')

    // Custom DPI input updates eDPI & persists to localStorage
    await wrapper.find('[data-testid="dpi-custom-input"]').setValue('1000')
    expect(wrapper.find('[data-testid="edpi-value"]').text()).toBe('2000')
    expect(localStorage.getItem(MOUSE_DPI_STORAGE_KEY)).toBe('1000')
  })

  it('opens Config Doctor tab via initialTab="doctor", displays grouped findings, and forwards read-only navigation emits', async () => {
    const doctorFixture: DoctorReport = {
      warning_count: 1,
      suggestion_count: 1,
      healthy: false,
      findings: [
        {
          id: 'utf8_bom:autoexec.cfg',
          severity: 'warning',
          title: '配置文件包含 UTF-8 BOM 头：autoexec.cfg',
          detail: '建议另存为无 BOM UTF-8。',
          action_kind: 'open_cfg',
          action_target: 'autoexec.cfg',
        },
        {
          id: 'deprecated_launch_flags',
          severity: 'suggestion',
          title: '启动项包含过时参数（-high）',
          detail: '建议清理旧参数。',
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
    expect(wrapper.find('[data-testid="doctor-warnings-group"]').text()).toContain('UTF-8 BOM')
    expect(wrapper.find('[data-testid="doctor-suggestions-group"]').text()).toContain('-high')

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
    expect(wrapper.text()).toContain('共享 autoexec 覆盖')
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

    expect(wrapper.text()).toContain('仅检测到当前一个本地 Steam 账号')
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
})
