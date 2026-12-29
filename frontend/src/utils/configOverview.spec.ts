import { describe, it, expect, beforeEach } from 'vitest'
import type { AliasEntry, BindingEntry, ConfigProfile } from '../types'
import {
  DEFAULT_MOUSE_DPI,
  MOUSE_DPI_STORAGE_KEY,
  calculateMouseMetrics,
  categorizeBinding,
  describeConfigSource,
  formatBindKeyLabel,
  formatBindingConsoleCommand,
  formatConvarConsoleCommand,
  readSavedMouseDpi,
  resolveOverviewViewmodel,
  saveMouseDpi,
  summarizeConfigProfile,
  translateBindAction,
} from './configOverview'

function makeEmptyProfile(): ConfigProfile {
  return {
    convars: {},
    bindings: {},
    analog_bindings: {},
    aliases: {},
    launch_options: { raw: '', flags: [], execs: [], convars: [], has_autoexec: false },
    files_loaded: [],
    scanned_cfg_files: [],
    exec_issues: [],
    autoexec_exists: false,
    autoexec_in_launch_options: false,
    autoexec_missing_launch: false,
    autoexec_has_bom: false,
    extra_slot_files: [],
    ignored_files: [],
    unbind_all_seen: false,
  }
}

describe('configOverview DPI / eDPI / cm360 & m_yaw', () => {
  beforeEach(() => {
    localStorage.removeItem(MOUSE_DPI_STORAGE_KEY)
  })

  it('persists mouse DPI in localStorage with safe fallback to 800', () => {
    expect(readSavedMouseDpi()).toBe(DEFAULT_MOUSE_DPI)
    saveMouseDpi(1600)
    expect(localStorage.getItem(MOUSE_DPI_STORAGE_KEY)).toBe('1600')
    expect(readSavedMouseDpi()).toBe(1600)

    localStorage.setItem(MOUSE_DPI_STORAGE_KEY, '-10')
    expect(readSavedMouseDpi()).toBe(DEFAULT_MOUSE_DPI)
  })

  it('computes eDPI and cm/360 accurately for default m_yaw=0.022', () => {
    const profile = makeEmptyProfile()
    profile.convars.sensitivity = { name: 'sensitivity', value: '1.0', version: -1, source: 'user_convars', overridden_by_cfg: false }
    profile.convars.m_yaw = { name: 'm_yaw', value: '0.022', version: -1, source: 'default', overridden_by_cfg: false }
    profile.convars.zoom_sensitivity_ratio = { name: 'zoom_sensitivity_ratio', value: '0.82', version: -1, source: 'user_convars', overridden_by_cfg: false }
    profile.convars.sensitivity_y_scale = { name: 'sensitivity_y_scale', value: '1', version: -1, source: 'default', overridden_by_cfg: false }

    const metrics = calculateMouseMetrics(profile, 800)
    expect(metrics.edpi).toBeCloseTo(800, 4)
    // (360 / (800 * 1.0 * 0.022)) * 2.54 = 51.954545...
    expect(metrics.cmPer360).toBeCloseTo(51.95, 2)
    expect(metrics.isCustomMYaw).toBe(false)
    expect(metrics.zoomSensitivityRatio).toBeCloseTo(0.82, 4)
  })

  it('flags non-default m_yaw (e.g. 4:3 stretched 0.0165) and adjusts cm/360', () => {
    const profile = makeEmptyProfile()
    profile.convars.sensitivity = { name: 'sensitivity', value: '2.0', version: -1, source: 'user_convars', overridden_by_cfg: false }
    profile.convars.m_yaw = { name: 'm_yaw', value: '0.0165', version: -1, source: 'autoexec', overridden_by_cfg: true }

    const metrics = calculateMouseMetrics(profile, 400)
    expect(metrics.isCustomMYaw).toBe(true)
    expect(metrics.edpi).toBeCloseTo(800, 4)
    // (360 / (400 * 2.0 * 0.0165)) * 2.54 = 69.2727...
    expect(metrics.cmPer360).toBeCloseTo(69.27, 2)
  })
})

describe('configOverview key & scancode display labels', () => {
  it('renders readable labels for mouse, keypad, and physical scancode keys without mutating rawKey', () => {
    const scShift = formatBindKeyLabel('scancode225')
    expect(scShift.rawKey).toBe('scancode225')
    expect(scShift.isScancode).toBe(true)
    expect(scShift.label).toContain('Shift')

    const scW = formatBindKeyLabel('scancode26')
    expect(scW.rawKey).toBe('scancode26')
    expect(scW.isScancode).toBe(true)
    expect(scW.label).toBe('W')

    expect(formatBindKeyLabel('MOUSE1').label).toBe('鼠标左键')
    expect(formatBindKeyLabel('MWHEELDOWN').label).toBe('滚轮向下')
    expect(formatBindKeyLabel('KP_END').label).toBe('小键盘 1')
    expect(formatBindKeyLabel('SPACE').label).toBe('空格')
  })
})

describe('configOverview three-tier action translator & categorization', () => {
  const aliases: Record<string, AliasEntry> = {
    '+jt': {
      name: '+jt',
      body: '+jump; -attack',
      source: 'autoexec',
      source_file: 'autoexec.cfg',
      line: 12,
    },
  }

  it('uses Tier 1 competitive map for common actions and compound actions', () => {
    const res = translateBindAction('+attack', aliases)
    expect(res.tier).toBe('competitive')
    expect(res.label).toBe('开火 / 主攻击')

    const compound = translateBindAction('slot3; slot7', aliases)
    expect(compound.tier).toBe('competitive')
    expect(compound.label).toContain('匕首')
    expect(compound.label).toContain('闪光')

    const leftStrafe = translateBindAction('+left', aliases)
    expect(leftStrafe.tier).toBe('competitive')
    expect(leftStrafe.label).toBe('向左移动')

    const rightStrafe = translateBindAction('+right', aliases)
    expect(rightStrafe.tier).toBe('competitive')
    expect(rightStrafe.label).toBe('向右移动')
  })

  it('uses Tier 2 alias expansion when action matches an autoexec alias', () => {
    const res = translateBindAction('+jt', aliases)
    expect(res.tier).toBe('alias')
    expect(res.aliasName).toBe('+jt')
    expect(res.aliasBody).toBe('+jump; -attack')
    expect(res.label).toContain('自定义别名')
  })

  it('uses Tier 3 full CS2 command dictionary for long-tail commands', () => {
    const res = translateBindAction('r_cleardecals', aliases)
    expect(res.tier === 'dictionary' || res.tier === 'raw').toBe(true)

    const known = translateBindAction('fps_max 300', aliases)
    expect(known.tier).toBe('dictionary')
    expect(known.label.length).toBeGreaterThan(0)
  })

  it('categorizes bindings into movement/combat/weapons/grenades/communication/ui/other', () => {
    const mk = (action: string): BindingEntry => ({
      key: 'x',
      raw_key: 'x',
      action,
      is_unbound: action === '<unbound>',
      source: 'user_keys',
      overridden_by_cfg: false,
    })
    expect(categorizeBinding(mk('+forward'), aliases)).toBe('movement')
    expect(categorizeBinding(mk('+left'), aliases)).toBe('movement')
    expect(categorizeBinding(mk('+right'), aliases)).toBe('movement')
    expect(categorizeBinding(mk('+attack'), aliases)).toBe('combat')
    expect(categorizeBinding(mk('slot1'), aliases)).toBe('weapons')
    expect(categorizeBinding(mk('slot7'), aliases)).toBe('grenades')
    expect(categorizeBinding(mk('+voicerecord'), aliases)).toBe('communication')
    expect(categorizeBinding(mk('buymenu'), aliases)).toBe('ui')
  })
})

describe('configOverview console commands, sources & summary', () => {
  it('formats console commands with proper quoting', () => {
    expect(formatConvarConsoleCommand('sensitivity', '1.8')).toBe('sensitivity 1.8')
    expect(formatConvarConsoleCommand('sound_device_override', '{0.0.0.00000000} Device')).toBe(
      'sound_device_override "{0.0.0.00000000} Device"',
    )
    expect(formatBindingConsoleCommand('scancode225', '+sprint', false)).toBe('bind "scancode225" "+sprint"')
    expect(formatBindingConsoleCommand('j', '<unbound>', true)).toBe('unbind "j"')
  })

  it('summarizes profile for AccountConfigCard overview strip', () => {
    const profile = makeEmptyProfile()
    profile.convars.sensitivity = { name: 'sensitivity', value: '1.600000', version: -1, source: 'user_convars', overridden_by_cfg: false }
    profile.convars.cl_radar_scale = { name: 'cl_radar_scale', value: '0.450000', version: -1, source: 'user_convars', overridden_by_cfg: false }
    profile.bindings = {
      w: { key: 'w', raw_key: 'w', action: '+forward', is_unbound: false, source: 'user_keys', overridden_by_cfg: false },
      mouse1: { key: 'mouse1', raw_key: 'MOUSE1', action: '+attack', is_unbound: false, source: 'user_keys', overridden_by_cfg: false },
      j: { key: 'j', raw_key: 'j', action: '<unbound>', is_unbound: true, source: 'user_keys', overridden_by_cfg: false },
    }
    profile.autoexec_exists = true
    profile.autoexec_missing_launch = true

    const summary = summarizeConfigProfile(profile)
    expect(summary.sensitivityText).toBe('1.6')
    expect(summary.radarScaleText).toBe('0.45')
    expect(summary.boundKeyCount).toBe(2)
    expect(summary.autoexecMissingLaunch).toBe(true)
    expect(describeConfigSource('autoexec', 'autoexec.cfg').label).toBe('autoexec.cfg')
  })

  it('resolves viewmodel_presetpos 1/2/3 accurately while honoring explicit higher/same-layer overrides', () => {
    const classicProfile = makeEmptyProfile()
    classicProfile.convars.viewmodel_fov = { name: 'viewmodel_fov', value: '60', version: -1, source: 'default', overridden_by_cfg: false }
    classicProfile.convars.viewmodel_offset_x = { name: 'viewmodel_offset_x', value: '1', version: -1, source: 'default', overridden_by_cfg: false }
    classicProfile.convars.viewmodel_offset_y = { name: 'viewmodel_offset_y', value: '1', version: -1, source: 'default', overridden_by_cfg: false }
    classicProfile.convars.viewmodel_offset_z = { name: 'viewmodel_offset_z', value: '-1.5', version: -1, source: 'default', overridden_by_cfg: false }
    classicProfile.convars.viewmodel_presetpos = { name: 'viewmodel_presetpos', value: '3', version: -1, source: 'user_convars', overridden_by_cfg: false }

    const classic = resolveOverviewViewmodel(classicProfile)
    expect(classic.fov).toBe('68')
    expect(classic.offsetX).toBe('2.5')
    expect(classic.offsetY).toBe('0')
    expect(classic.offsetZ).toBe('-1.5')
    expect(classic.highestEntry.source).toBe('user_convars')

    // Couch preset (2) has offset_z = -2 (matching internal/viewmodel/model.go)
    classicProfile.convars.viewmodel_presetpos.value = '2'
    const couch = resolveOverviewViewmodel(classicProfile)
    expect(couch.fov).toBe('54')
    expect(couch.offsetX).toBe('0')
    expect(couch.offsetY).toBe('0')
    expect(couch.offsetZ).toBe('-2')

    // Explicit autoexec override on offset_y wins over Classic preset
    classicProfile.convars.viewmodel_presetpos.value = '3'
    classicProfile.convars.viewmodel_offset_y = {
      name: 'viewmodel_offset_y',
      value: '2',
      version: -1,
      source: 'autoexec',
      source_file: 'autoexec.cfg',
      overridden_by_cfg: false,
    }
    const hybrid = resolveOverviewViewmodel(classicProfile)
    expect(hybrid.fov).toBe('68')
    expect(hybrid.offsetX).toBe('2.5')
    expect(hybrid.offsetY).toBe('2')
    expect(hybrid.offsetZ).toBe('-1.5')
    expect(hybrid.highestEntry.source).toBe('autoexec')
  })
})
