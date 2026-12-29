import { describe, it, expect } from 'vitest'
import type { SemanticDiffReport } from '../types'
import {
  describeConvarChinese,
  formatRightDiffConsoleCommands,
  shouldIncludeBindingRow,
  shouldIncludeConvarRow,
} from './semanticDiff'

function createSampleReport(): SemanticDiffReport {
  return {
    mode: 'cross_account',
    left_label: '1001',
    right_label: '1002',
    live_autoexec_exists: true,
    left_aliases: {},
    right_aliases: {},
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
        name: 'cl_only_right',
        status: 'added',
        left_value: '',
        right_value: 'hello world',
        left_source: '',
        right_source: 'user_convars',
        shared_autoexec_override: false,
        underlying_vcfg_differs: false,
      },
      {
        name: 'cl_only_left',
        status: 'removed',
        left_value: '1',
        right_value: '',
        left_source: 'user_convars',
        right_source: '',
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
        left_vcfg_value: '1.5',
        right_vcfg_value: '2.0',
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
      {
        key: 'q',
        raw_key: 'q',
        status: 'modified',
        left_action: 'lastinv',
        right_action: '<unbound>',
        left_is_unbound: false,
        right_is_unbound: true,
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
    launch_options: [],
    summary: {
      convar_total: 5,
      convar_changed: 3,
      convar_added: 1,
      convar_removed: 1,
      convar_modified: 1,
      convar_same: 2,
      binding_total: 3,
      binding_changed: 2,
      binding_added: 0,
      binding_removed: 0,
      binding_modified: 2,
      binding_same: 1,
      launch_option_total: 0,
      launch_option_changed: 0,
      shared_autoexec_overrides: 1,
      underlying_vcfg_diff_count: 1,
    },
  }
}

describe('semanticDiff helpers', () => {
  it('formats only concrete right-side convar and binding differences as CS2 console commands', () => {
    const report = createSampleReport()
    const cmds = formatRightDiffConsoleCommands(report)
    expect(cmds).toBe([
      'cl_radar_scale 0.55',
      'cl_only_right "hello world"',
      'bind "MOUSE4" "slot8"',
      'unbind "q"',
    ].join('\n'))
  })

  it('filters unchanged rows by default while surfacing underlying .vcfg drift under shared autoexec', () => {
    const report = createSampleReport()
    const onlyChangedConvars = report.convars.filter((c) => shouldIncludeConvarRow(c, true)).map((c) => c.name)
    expect(onlyChangedConvars).toEqual(['cl_radar_scale', 'cl_only_right', 'cl_only_left', 'sensitivity'])

    const allConvars = report.convars.filter((c) => shouldIncludeConvarRow(c, false)).map((c) => c.name)
    expect(allConvars).toHaveLength(5)

    const onlyChangedBinds = report.bindings.filter((b) => shouldIncludeBindingRow(b, true)).map((b) => b.key)
    expect(onlyChangedBinds).toEqual(['mouse4', 'q'])
  })

  it('resolves Chinese descriptions from curated competitive fields and CS2 command dictionary', () => {
    expect(describeConvarChinese('cl_radar_scale')).toBe('雷达地图缩放')
    expect(describeConvarChinese('sensitivity')).toBe('鼠标灵敏度')
    expect(describeConvarChinese('nonexistent_xyz_cvar')).toBe('')
  })
})
