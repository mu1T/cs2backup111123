import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import SemanticDiffPanel from './SemanticDiffPanel.vue'
import type { SemanticDiffReport } from '../types'

function createCrossAccountReport(): SemanticDiffReport {
  return {
    mode: 'cross_account',
    left_label: '1001',
    right_label: '1002',
    live_autoexec_exists: true,
    left_launch_options_raw: '-freq 240 +exec autoexec.cfg',
    right_launch_options_raw: '-freq 144 +exec autoexec.cfg',
    left_aliases: {
      '+jt': { name: '+jt', body: '+jump', source: 'autoexec', source_file: 'autoexec.cfg', line: 2 },
    },
    right_aliases: {
      '+jt': { name: '+jt', body: '+jump', source: 'autoexec', source_file: 'autoexec.cfg', line: 2 },
    },
    convars: [
      {
        name: 'cl_radar_scale',
        status: 'modified',
        left_value: '0.4',
        right_value: '0.55',
        left_source: 'user_convars',
        right_source: 'user_convars',
        shared_autoexec_override: false,
        underlying_vcfg_differs: false,
      },
      {
        name: 'sensitivity',
        status: 'same',
        left_value: '1.8',
        right_value: '1.8',
        left_source: 'autoexec',
        right_source: 'autoexec',
        left_source_file: 'autoexec.cfg',
        right_source_file: 'autoexec.cfg',
        left_vcfg_value: '1.5',
        right_vcfg_value: '2.0',
        left_vcfg_source: 'user_convars',
        right_vcfg_source: 'user_convars',
        shared_autoexec_override: true,
        underlying_vcfg_differs: true,
      },
      {
        name: 'hud_scaling',
        status: 'same',
        left_value: '0.95',
        right_value: '0.95',
        left_source: 'user_convars',
        right_source: 'user_convars',
        shared_autoexec_override: false,
        underlying_vcfg_differs: false,
      },
    ],
    bindings: [
      {
        key: 'scancode225',
        raw_key: 'scancode225',
        status: 'modified',
        left_action: '+sprint',
        right_action: '+duck',
        left_is_unbound: false,
        right_is_unbound: false,
        left_source: 'user_keys',
        right_source: 'user_keys',
        shared_autoexec_override: false,
        underlying_vcfg_differs: false,
      },
      {
        key: 'w',
        raw_key: 'w',
        status: 'same',
        left_action: '+forward',
        right_action: '+forward',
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
      {
        key: '+exec autoexec.cfg',
        kind: 'exec',
        status: 'same',
        left_value: 'autoexec.cfg',
        right_value: 'autoexec.cfg',
      },
    ],
    summary: {
      convar_total: 3,
      convar_changed: 1,
      convar_added: 0,
      convar_removed: 0,
      convar_modified: 1,
      convar_same: 2,
      binding_total: 2,
      binding_changed: 1,
      binding_added: 0,
      binding_removed: 0,
      binding_modified: 1,
      binding_same: 1,
      launch_option_total: 2,
      launch_option_changed: 1,
      shared_autoexec_overrides: 1,
      underlying_vcfg_diff_count: 1,
    },
  }
}

describe('SemanticDiffPanel.vue', () => {
  const writeTextMock = vi.fn().mockResolvedValue(undefined)

  beforeEach(() => {
    writeTextMock.mockClear()
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: writeTextMock },
      configurable: true,
    })
  })

  it('defaults to changed items only, toggles show-all, annotates shared autoexec overrides, and copies right-side console commands', async () => {
    const wrapper = mount(SemanticDiffPanel, {
      props: {
        report: createCrossAccountReport(),
        leftTitle: '主号 (1001)',
        rightTitle: '小号 (1002)',
      },
    })

    // Defaults to changed only: hud_scaling & w hidden; cl_radar_scale, sensitivity (underlying diff), scancode225, -freq shown
    expect(wrapper.text()).toContain('cl_radar_scale')
    expect(wrapper.text()).toContain('雷达地图缩放')
    expect(wrapper.text()).toContain('共用 autoexec 覆盖')
    expect(wrapper.text()).toContain('1.5')
    expect(wrapper.text()).toContain('2.0')
    expect(wrapper.text()).toContain('左 Shift')
    expect(wrapper.text()).toContain('-freq')
    expect(wrapper.text()).not.toContain('hud_scaling')

    // Toggle to show all
    await wrapper.get('[data-testid="toggle-only-changed"]').trigger('click')
    expect(wrapper.text()).toContain('hud_scaling')
    expect(wrapper.text()).toContain('+forward')

    // Copy right-side differences as console commands
    await wrapper.get('[data-testid="btn-copy-right-commands"]').trigger('click')
    expect(writeTextMock).toHaveBeenCalledTimes(1)
    expect(writeTextMock).toHaveBeenCalledWith(
      'cl_radar_scale 0.55\nbind "scancode225" "+duck"',
    )
  })

  it('renders live autoexec.cfg notice banner in snapshot semantic mode', () => {
    const report: SemanticDiffReport = {
      ...createCrossAccountReport(),
      mode: 'snapshot_live',
      left_label: 'snap_001',
      right_label: '本地配置',
      live_autoexec_exists: true,
      autoexec_notice: '当前游戏目录存在 autoexec.cfg：快照语义对比仅评估两端 .vcfg 层，进游戏时本地 autoexec.cfg 可能会覆盖同名参数或按键。',
      launch_options: [],
      summary: {
        ...createCrossAccountReport().summary,
        launch_option_total: 0,
        launch_option_changed: 0,
        shared_autoexec_overrides: 0,
        underlying_vcfg_diff_count: 0,
      },
    }

    const wrapper = mount(SemanticDiffPanel, {
      props: { report },
    })

    expect(wrapper.find('[data-testid="snapshot-autoexec-notice"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('autoexec.cfg')
  })

  it('renders compact BindingLogicCard for left_logic and right_logic on binding diffs', () => {
    const base = createCrossAccountReport()
    const report: SemanticDiffReport = {
      ...base,
      bindings: [
        {
          key: 'v',
          raw_key: 'v',
          status: 'modified',
          left_action: 'rad_mode',
          right_action: 'rad_mode',
          left_is_unbound: false,
          right_is_unbound: false,
          left_source: 'user_keys',
          right_source: 'user_keys',
          left_logic: {
            kind: 'toggle',
            summary: '循环切换 cl_radar_scale（0.35 → 0.7）',
            convar: 'cl_radar_scale',
            values: ['0.35', '0.7'],
            is_cyclic: true,
            steps: [
              { label: '状态 1', commands: ['cl_radar_scale 0.35'], next_target: '状态 2' },
              { label: '状态 2', commands: ['cl_radar_scale 0.7'], next_target: '状态 1' },
            ],
          },
          right_logic: {
            kind: 'toggle',
            summary: '循环切换 cl_radar_scale（0.45 → 0.9）',
            convar: 'cl_radar_scale',
            values: ['0.45', '0.9'],
            is_cyclic: true,
            steps: [
              { label: '状态 1', commands: ['cl_radar_scale 0.45'], next_target: '状态 2' },
              { label: '状态 2', commands: ['cl_radar_scale 0.9'], next_target: '状态 1' },
            ],
          },
          shared_autoexec_override: false,
          underlying_vcfg_differs: false,
        },
      ],
    }

    const wrapper = mount(SemanticDiffPanel, { props: { report } })
    const cards = wrapper.findAll('[data-testid="binding-logic-card-toggle"]')
    expect(cards).toHaveLength(2)
    expect(wrapper.text()).toContain('0.35')
    expect(wrapper.text()).toContain('0.9')
  })
})
