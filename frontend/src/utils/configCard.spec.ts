import { describe, expect, it, vi } from 'vitest'
import type { ConfigProfile } from '../types'
import {
  buildConfigCardData,
  CONFIG_CARD_HEIGHT,
  CONFIG_CARD_WIDTH,
  formatConfigCardText,
  renderConfigCardCanvas,
} from './configCard'

function makeSampleProfile(): ConfigProfile {
  return {
    autoexec_exists: true,
    autoexec_in_launch_options: true,
    autoexec_missing_launch: false,
    autoexec_has_bom: false,
    files_loaded: ['autoexec.cfg'],
    scanned_cfg_files: [],
    extra_slot_files: [],
    ignored_files: [],
    unbind_all_seen: false,
    convars: {
      sensitivity: { name: 'sensitivity', value: '1.25', version: 1, source: 'autoexec', overridden_by_cfg: true },
      zoom_sensitivity_ratio: { name: 'zoom_sensitivity_ratio', value: '0.82', version: 1, source: 'user_convars', overridden_by_cfg: false },
      m_yaw: { name: 'm_yaw', value: '0.022', version: 1, source: 'default', overridden_by_cfg: false },
      cl_hud_radar_scale: { name: 'cl_hud_radar_scale', value: '1.15', version: 1, source: 'autoexec', overridden_by_cfg: true },
      cl_radar_scale: { name: 'cl_radar_scale', value: '0.45', version: 1, source: 'autoexec', overridden_by_cfg: true },
      cl_radar_always_centered: { name: 'cl_radar_always_centered', value: '0', version: 1, source: 'autoexec', overridden_by_cfg: true },
      cl_radar_rotate: { name: 'cl_radar_rotate', value: '1', version: 1, source: 'user_convars', overridden_by_cfg: false },
      volume: { name: 'volume', value: '0.65', version: 1, source: 'autoexec', overridden_by_cfg: true },
      snd_voipvolume: { name: 'snd_voipvolume', value: '0.8', version: 1, source: 'user_convars', overridden_by_cfg: false },
      snd_headphone_eq: { name: 'snd_headphone_eq', value: '1', version: 1, source: 'autoexec', overridden_by_cfg: true },
      snd_steamaudio_enable_perspective_correction: {
        name: 'snd_steamaudio_enable_perspective_correction',
        value: '0',
        version: 1,
        source: 'user_convars',
        overridden_by_cfg: false,
      },
      fps_max: { name: 'fps_max', value: '0', version: 1, source: 'autoexec', overridden_by_cfg: true },
      viewmodel_presetpos: { name: 'viewmodel_presetpos', value: '3', version: 1, source: 'user_convars', overridden_by_cfg: false },
      cl_prefer_lefthanded: { name: 'cl_prefer_lefthanded', value: 'true', version: 1, source: 'user_convars', overridden_by_cfg: false },
    },
    bindings: {
      space: { key: 'space', raw_key: 'space', action: '+jump', is_unbound: false, source: 'user_keys', overridden_by_cfg: false },
      mwheeldown: { key: 'mwheeldown', raw_key: 'mwheeldown', action: '+jump', is_unbound: false, source: 'autoexec', overridden_by_cfg: true },
      f: { key: 'f', raw_key: 'f', action: '+lookatweapon', is_unbound: false, source: 'user_keys', overridden_by_cfg: false },
      x: { key: 'x', raw_key: 'x', action: 'slot7', is_unbound: false, source: 'autoexec', overridden_by_cfg: true },
      c: { key: 'c', raw_key: 'c', action: 'slot8', is_unbound: false, source: 'autoexec', overridden_by_cfg: true },
      h: { key: 'h', raw_key: 'h', action: 'switchhands', is_unbound: false, source: 'autoexec', overridden_by_cfg: true },
      k: { key: 'k', raw_key: 'k', action: '<unbound>', is_unbound: true, source: 'autoexec', overridden_by_cfg: true },
    },
    analog_bindings: {},
    aliases: {},
    exec_issues: [],
    launch_options: {
      raw: '+exec autoexec',
      flags: [],
      execs: [],
      convars: [],
      has_autoexec: true,
    },
  }
}

describe('configCard', () => {
  it('builds structured card data hiding SteamID by default and resolving viewmodel/metrics/keybinds', () => {
    const data = buildConfigCardData({
      playerName: 'ZywOo',
      accountId: '416225219',
      dpi: 800,
      profile: makeSampleProfile(),
      videoResolutionText: '1280 × 960 (4:3)',
      videoRefreshRateText: '240 Hz',
      crosshairShareCode: 'CSGO-ABCDE-FGHIJ-KLMNO-PQRST-UVWXY',
      crosshairSummary: '经典静态 · 绿色',
      scriptCount: 2,
      generatedDate: '2026-12-30',
    })

    expect(data.playerName).toBe('ZywOo')
    expect(data.accountIdText).toBe('') // hidden by default
    expect(data.edpi).toBe('1000')
    expect(data.fpsMax).toBe('不限制')
    expect(data.viewmodel.fov).toBe('68')
    expect(data.viewmodel.hand).toBe('左手')
    expect(data.radar.centered).toBe('关闭')
    expect(data.audio.eq).toBe('清脆')
    expect(data.boundKeyTotal).toBe(6)
    expect(data.customScriptCount).toBe(2)

    const jumpBind = data.keybinds.find((b) => b.id === 'jump')
    expect(jumpBind?.keys).toContain('空格')
    expect(jumpBind?.keys).toContain('滚轮向下')
  })

  it('includes SteamID when hideAccountId is false and formats plain + markdown outputs cleanly', () => {
    const data = buildConfigCardData({
      playerName: 'donk',
      accountId: '123456789',
      hideAccountId: false,
      dpi: 800,
      profile: makeSampleProfile(),
      videoResolutionText: '1280 × 960 (4:3)',
      videoRefreshRateText: '360 Hz',
      crosshairShareCode: 'CSGO-TEST-CODE',
      generatedDate: '2026-12-30',
    })

    expect(data.accountIdText).toBe('123456789')

    const plain = formatConfigCardText(data, 'plain')
    expect(plain).toContain('【donk 的 CS2 配置名片】 (SteamID: 123456789)')
    expect(plain).toContain('1000 eDPI (800 DPI × 1.25)')
    expect(plain).toContain('准星码：CSGO-TEST-CODE')
    expect(plain).toContain('跳跃[空格/滚轮向下]')

    const md = formatConfigCardText(data, 'markdown')
    expect(md).toContain('# donk 的 CS2 配置名片 (SteamID: 123456789)')
    expect(md).toContain('**1000 eDPI**')
    expect(md).toContain('`CSGO-TEST-CODE`')
    expect(md).toContain('## 核心按键')
  })

  it('handles empty/null profile gracefully with safe fallbacks', () => {
    const data = buildConfigCardData({
      playerName: '',
      dpi: 0,
      profile: null,
      generatedDate: '2026-12-30',
    })
    expect(data.playerName).toBe('CS2 玩家')
    expect(data.dpi).toBe(800)
    expect(data.resolution).toBe('未检测到')
    expect(data.crosshairCode).toBe('未读取到分享码')
    expect(data.keybinds).toEqual([])
  })

  it('renders to a 2x Retina HTMLCanvasElement without throwing', () => {
    const gradient = { addColorStop: vi.fn() }
    const ctx = {
      save: vi.fn(),
      restore: vi.fn(),
      scale: vi.fn(),
      createLinearGradient: vi.fn(() => gradient),
      createRadialGradient: vi.fn(() => gradient),
      fillRect: vi.fn(),
      beginPath: vi.fn(),
      moveTo: vi.fn(),
      lineTo: vi.fn(),
      arcTo: vi.fn(),
      closePath: vi.fn(),
      fill: vi.fn(),
      stroke: vi.fn(),
      fillText: vi.fn(),
      measureText: vi.fn((t: string) => ({ width: t.length * 8 })),
      fillStyle: '',
      strokeStyle: '',
      lineWidth: 1,
      font: '',
      textAlign: 'left',
    }
    const canvas = {
      width: 0,
      height: 0,
      getContext: vi.fn(() => ctx),
    } as unknown as HTMLCanvasElement

    const data = buildConfigCardData({
      playerName: 's1mple',
      dpi: 400,
      profile: makeSampleProfile(),
      videoResolutionText: '1280 × 960 (4:3)',
      videoRefreshRateText: '240 Hz',
      crosshairShareCode: 'CSGO-12345-67890',
      generatedDate: '2026-12-30',
    })

    renderConfigCardCanvas(canvas, data)
    expect(canvas.width).toBe(CONFIG_CARD_WIDTH * 2)
    expect(canvas.height).toBe(CONFIG_CARD_HEIGHT * 2)
    expect(ctx.fillText).toHaveBeenCalledWith('CS2 CONFIG CARD', expect.any(Number), expect.any(Number))
    expect(ctx.fillText).toHaveBeenCalledWith('s1mple', expect.any(Number), expect.any(Number))
  })
})
