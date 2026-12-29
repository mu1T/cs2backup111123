import { describe, it, expect } from 'vitest'
import type { ConfigProfile, ManagedScript } from '../types'
import { buildScriptPresets, suggestScriptId } from './scriptPresets'
import {
  createScriptSimulation,
  detectCompoundHoldAliasWarning,
  previewManagedScriptLines,
  stepScriptSimulation,
  validateScriptDraft,
} from './scriptSimulator'

function createProfile(): ConfigProfile {
  return {
    convars: {
      cl_crosshairsize: { name: 'cl_crosshairsize', value: '3.2', version: -1, source: 'user_convars', overridden_by_cfg: false },
      cl_radar_scale: { name: 'cl_radar_scale', value: '0.6', version: -1, source: 'machine_convars', overridden_by_cfg: false },
      cl_radar_always_centered: { name: 'cl_radar_always_centered', value: '1', version: -1, source: 'machine_convars', overridden_by_cfg: false },
      volume: { name: 'volume', value: '0.35', version: -1, source: 'machine_convars', overridden_by_cfg: false },
      snd_voipvolume: { name: 'snd_voipvolume', value: '0.6', version: -1, source: 'machine_convars', overridden_by_cfg: false },
    },
    bindings: {},
    analog_bindings: {},
    aliases: {},
    launch_options: { raw: '', flags: [], execs: [], convars: [], has_autoexec: true },
    files_loaded: [],
    scanned_cfg_files: [],
    exec_issues: [],
    autoexec_exists: true,
    autoexec_in_launch_options: true,
    autoexec_missing_launch: false,
    autoexec_has_bom: false,
    extra_slot_files: [],
    ignored_files: [],
    unbind_all_seen: false,
  }
}

describe('scriptPresets & scriptSimulator', () => {
  it('injects live profile ConVars into curated legal presets and suggests unique cs2b_ IDs', () => {
    const presets = buildScriptPresets(createProfile())
    expect(presets).toHaveLength(6)
    const xhair = presets.find((p) => p.id === 'preset-smoke-xhair')!
    expect(xhair.draft.release_commands).toEqual(['cl_crosshairsize 3.2'])

    expect(suggestScriptId('hold_release', [])).toBe('cs2b_hold')
    expect(suggestScriptId('hold_release', ['cs2b_hold'])).toBe('cs2b_hold_2')
  })

  it('validates built-in collisions, sync cycles, and Valve 24-action compliance with offline ack toggle', () => {
    // Built-in 5,810-command collision rejected
    const builtinRes = validateScriptDraft({
      id: 'cl_radar_scale',
      title: '碰撞测试',
      kind: 'macro',
      commands: ['echo ok'],
      entry_action: '',
      generated_aliases: [],
      line: 0,
    })
    expect(builtinRes.errors.some((e) => e.code === 'reserved_builtin')).toBe(true)

    // Sync cycle rejected
    const cycleRes = validateScriptDraft(
      {
        id: 'cs2b_a',
        title: '环路',
        kind: 'macro',
        commands: ['other_b'],
        entry_action: '',
        generated_aliases: [],
        line: 0,
      },
      {
        profileAliases: {
          other_b: { name: 'other_b', body: 'cs2b_a', source: 'autoexec', line: 1 },
        },
      },
    )
    expect(cycleRes.errors.some((e) => e.code === 'sync_alias_cycle')).toBe(true)

    // Jump-throw blocked by default, downgraded to warning when allowOfflineRestricted = true
    const jtDraft: ManagedScript = {
      id: 'cs2b_jt',
      title: '跳投',
      kind: 'macro',
      commands: ['+jump', '-attack'],
      entry_action: '',
      generated_aliases: [],
      line: 0,
    }
    const blocked = validateScriptDraft(jtDraft)
    expect(blocked.requiresOfflineAck).toBe(true)
    expect(blocked.errors.some((e) => e.code === 'restricted_multi_input')).toBe(true)

    const allowed = validateScriptDraft(jtDraft, { allowOfflineRestricted: true })
    expect(allowed.requiresOfflineAck).toBe(true)
    expect(allowed.errors).toHaveLength(0)
    expect(allowed.warnings.some((w) => w.code === 'restricted_multi_input')).toBe(true)

    // Preview lines include state machine dispatcher + optional bind
    const smLines = previewManagedScriptLines(
      {
        id: 'cs2b_sm',
        title: '静音切换',
        kind: 'state_machine',
        states: [
          { label: '静音', commands: ['snd_voipvolume 0'] },
          { label: '恢复', commands: ['snd_voipvolume 0.5'] },
        ],
        entry_action: '',
        generated_aliases: [],
        line: 0,
      },
      'p',
    )
    expect(smLines.join('\n')).toContain('alias "cs2b_sm_s1" "snd_voipvolume 0; alias cs2b_sm cs2b_sm_s2"')
    expect(smLines.join('\n')).toContain('bind "p" "cs2b_sm"')
  })

  it('simulates hold_release, incrementvar, multvar, and state_machine step transitions accurately', () => {
    const profile = createProfile()

    // 1. incrementvar wrapping
    const incDraft: ManagedScript = {
      id: 'cs2b_step',
      title: '雷达步进',
      kind: 'incrementvar',
      convar: 'cl_radar_scale',
      min: '0.4',
      max: '0.8',
      step: '0.2',
      entry_action: 'cs2b_step',
      generated_aliases: ['cs2b_step'],
      line: 0,
    }
    let sim = createScriptSimulation(incDraft, profile)
    expect(sim.convars.cl_radar_scale).toBe('0.6')
    sim = stepScriptSimulation(sim, incDraft, 'press')
    expect(sim.convars.cl_radar_scale).toBe('0.8')
    sim = stepScriptSimulation(sim, incDraft, 'press')
    expect(sim.convars.cl_radar_scale).toBe('0.4')

    // 2. multvar scaling & wrap
    const multDraft: ManagedScript = {
      id: 'cs2b_mult',
      title: '倍率',
      kind: 'multvar',
      convar: 'sensitivity',
      min: '0.5',
      max: '2',
      step: '2',
      entry_action: 'cs2b_mult',
      generated_aliases: ['cs2b_mult'],
      line: 0,
    }
    let mSim = createScriptSimulation(multDraft, profile)
    mSim.convars.sensitivity = '1'
    mSim = stepScriptSimulation(mSim, multDraft, 'press')
    expect(mSim.convars.sensitivity).toBe('2')
    mSim = stepScriptSimulation(mSim, multDraft, 'press')
    expect(mSim.convars.sensitivity).toBe('0.5')

    // 3. hold_release press vs release
    const hrDraft: ManagedScript = {
      id: 'cs2b_radar',
      title: '按住雷达',
      kind: 'hold_release',
      press_commands: ['cl_radar_scale 0.35'],
      release_commands: ['cl_radar_scale 0.6'],
      entry_action: '+cs2b_radar',
      generated_aliases: ['+cs2b_radar', '-cs2b_radar'],
      line: 0,
    }
    let hSim = createScriptSimulation(hrDraft, profile)
    hSim = stepScriptSimulation(hSim, hrDraft, 'hold')
    expect(hSim.held).toBe(true)
    expect(hSim.convars.cl_radar_scale).toBe('0.35')
    hSim = stepScriptSimulation(hSim, hrDraft, 'release')
    expect(hSim.held).toBe(false)
    expect(hSim.convars.cl_radar_scale).toBe('0.6')

    // 4. Compound +alias warning detection
    const warn = detectCompoundHoldAliasWarning('slot1; +cs2b_radar', {}, [hrDraft])
    expect(warn).toContain('-cs2b_radar')
    expect(detectCompoundHoldAliasWarning('+cs2b_radar', {}, [hrDraft])).toBe('')
  })
})
