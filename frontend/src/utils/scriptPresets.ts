import type { ConfigProfile, ManagedScript, ManagedScriptKind } from '../types'

export interface ScriptPreset {
  id: string
  name: string
  summary: string
  badge: string
  draft: ManagedScript
}

function readConvar(profile: ConfigProfile | null, name: string, fallback: string): string {
  const raw = profile?.convars?.[name.toLowerCase()]?.value?.trim()
  return raw ? raw : fallback
}

function formatFloatClean(v: number): string {
  const rounded = Math.round(v * 1000) / 1000
  return String(rounded)
}

/**
 * Generates a safe default `cs2b_` script identifier from a title/kind while still allowing
 * advanced users to rename it freely in the editor.
 */
export function suggestScriptId(kind: ManagedScriptKind, existingIds: string[] = []): string {
  const baseByKind: Record<ManagedScriptKind, string> = {
    macro: 'cs2b_macro',
    hold_release: 'cs2b_hold',
    toggle: 'cs2b_toggle',
    incrementvar: 'cs2b_step',
    multvar: 'cs2b_mult',
    state_machine: 'cs2b_cycle',
  }
  const base = baseByKind[kind] || 'cs2b_script'
  const used = new Set(existingIds.map((s) => s.toLowerCase()))
  if (!used.has(base)) return base
  for (let i = 2; i < 100; i++) {
    const cand = `${base}_${i}`
    if (!used.has(cand)) return cand
  }
  return `${base}_${Date.now().toString().slice(-4)}`
}

/**
 * Six 100% Valve-compliant competitive CS2 presets (zero jumpthrow / SOCD / sv_cheats commands).
 * Automatically reads the account's current live ConVar values so release / restore states match
 * the player's real setup without manual lookup.
 */
export function buildScriptPresets(profile: ConfigProfile | null): ScriptPreset[] {
  const curXhairSize = readConvar(profile, 'cl_crosshairsize', '2.5')
  const curRadarScale = readConvar(profile, 'cl_radar_scale', '0.7')
  const curRadarCentered = readConvar(profile, 'cl_radar_always_centered', '1')
  const curVoipVol = readConvar(profile, 'snd_voipvolume', '0.5')
  const curVolStr = readConvar(profile, 'volume', '0.4')
  const curVolNum = Number.parseFloat(curVolStr)
  const clutchVol = Number.isFinite(curVolNum)
    ? formatFloatClean(Math.min(1, Math.max(curVolNum + 0.15, 0.5)))
    : '0.65'

  return [
    {
      id: 'preset-smoke-xhair',
      name: '按住烟雾弹全屏准星',
      summary: `按住切大准星瞄点，松开自动恢复当前尺寸 (${curXhairSize})`,
      badge: '按住/松开',
      draft: {
        id: 'cs2b_smoke_xhair',
        title: '按住烟雾弹全屏准星',
        kind: 'hold_release',
        press_commands: ['cl_crosshairsize 1000'],
        release_commands: [`cl_crosshairsize ${curXhairSize}`],
        entry_action: '+cs2b_smoke_xhair',
        generated_aliases: ['+cs2b_smoke_xhair', '-cs2b_smoke_xhair'],
        line: 0,
      },
    },
    {
      id: 'preset-hold-radar',
      name: '按住放大全景雷达',
      summary: `按住查看全图雷达，松开还原当前缩放 (${curRadarScale})`,
      badge: '按住/松开',
      draft: {
        id: 'cs2b_hold_radar',
        title: '按住放大全景雷达',
        kind: 'hold_release',
        press_commands: ['cl_radar_scale 0.35', 'cl_radar_always_centered 0'],
        release_commands: [
          `cl_radar_scale ${curRadarScale}`,
          `cl_radar_always_centered ${curRadarCentered}`,
        ],
        entry_action: '+cs2b_hold_radar',
        generated_aliases: ['+cs2b_hold_radar', '-cs2b_hold_radar'],
        line: 0,
      },
    },
    {
      id: 'preset-clutch-mode',
      name: '残局一键静音模式',
      summary: `一键静音队友语音并微调游戏音量 (${curVolStr} → ${clutchVol})，再按恢复`,
      badge: '多模式循环',
      draft: {
        id: 'cs2b_clutch',
        title: '残局一键静音模式',
        kind: 'state_machine',
        states: [
          {
            label: '残局静音',
            commands: ['snd_voipvolume 0', `volume ${clutchVol}`, 'playvol buttons/blip2 0.4'],
          },
          {
            label: '恢复正常',
            commands: [
              `snd_voipvolume ${curVoipVol}`,
              `volume ${curVolStr}`,
              'playvol buttons/blip1 0.4',
            ],
          },
        ],
        entry_action: 'cs2b_clutch',
        generated_aliases: ['cs2b_clutch_s1', 'cs2b_clutch_s2', 'cs2b_clutch'],
        line: 0,
      },
    },
    {
      id: 'preset-volume-cycle',
      name: '三档游戏音量循环',
      summary: '一键在 0.15 / 0.4 / 0.7 三档主音量间切换',
      badge: '循环切换',
      draft: {
        id: 'cs2b_vol_cycle',
        title: '三档游戏音量循环',
        kind: 'toggle',
        convar: 'volume',
        values: ['0.15', '0.4', '0.7'],
        entry_action: 'cs2b_vol_cycle',
        generated_aliases: ['cs2b_vol_cycle'],
        line: 0,
      },
    },
    {
      id: 'preset-radar-step',
      name: '雷达缩放逐档调节',
      summary: '每次按键把雷达缩放按 +0.2 在 0.3~0.9 间循环',
      badge: '逐档增减',
      draft: {
        id: 'cs2b_radar_step',
        title: '雷达缩放逐档调节',
        kind: 'incrementvar',
        convar: 'cl_radar_scale',
        min: '0.3',
        max: '0.9',
        step: '0.2',
        entry_action: 'cs2b_radar_step',
        generated_aliases: ['cs2b_radar_step'],
        line: 0,
      },
    },
    {
      id: 'preset-buy-rifle',
      name: '一键买步枪全甲套',
      summary: '一键买 AK/M4A1-S + 全甲 + 拆弹器',
      badge: '快捷宏',
      draft: {
        id: 'cs2b_buy_rifle',
        title: '一键买步枪全甲套',
        kind: 'macro',
        commands: ['buy ak47', 'buy m4a1_silencer', 'buy vesthelm', 'buy defuser'],
        entry_action: 'cs2b_buy_rifle',
        generated_aliases: ['cs2b_buy_rifle'],
        line: 0,
      },
    },
  ]
}
