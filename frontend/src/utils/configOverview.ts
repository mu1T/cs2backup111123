import type { AliasEntry, BindingEntry, ConfigProfile, ConvarEntry } from '../types'
import { findCommand } from './cfgCommands'

export const MOUSE_DPI_STORAGE_KEY = 'cs2_overview_mouse_dpi'
export const DEFAULT_MOUSE_DPI = 800
export const MOUSE_DPI_PRESETS = [400, 800, 1600] as const
export const DEFAULT_CS2_M_YAW = 0.022

/** CS2 官方持枪视角预设参数（严格对齐 internal/viewmodel/model.go OfficialPreset）。 */
export const OFFICIAL_VIEWMODEL_PRESETS: Record<
  number,
  { name: string; fov: number; x: number; y: number; z: number }
> = {
  1: { name: 'Desktop', fov: 60, x: 1, y: 1, z: -1.5 },
  2: { name: 'Couch', fov: 54, x: 0, y: 0, z: -2 },
  3: { name: 'Classic', fov: 68, x: 2.5, y: 0, z: -1.5 },
}

const CONVAR_SOURCE_RANK: Record<string, number> = {
  default: 0,
  machine_convars: 1,
  user_convars: 2,
  autoexec: 3,
  launch_exec: 4,
  launch_cvar: 5,
}

export interface ResolvedOverviewViewmodel {
  fov: string
  offsetX: string
  offsetY: string
  offsetZ: string
  presetPos: number
  leftHanded: boolean
  highestEntry: ConvarEntry
  overriddenByCfg: boolean
}

function getConvarOrDefault(profile: ConfigProfile | null | undefined, key: string): ConvarEntry {
  const found = profile?.convars?.[key]
  if (found) return found
  return {
    name: key,
    value: '',
    version: -1,
    source: 'default',
    overridden_by_cfg: false,
  }
}

function convarSourceRank(source: string | undefined): number {
  return CONVAR_SOURCE_RANK[source ?? 'default'] ?? 0
}

/**
 * 解析总览弹窗「持枪视角摘要」的生效参数。
 *
 * 对齐 `internal/viewmodel/reader.go` 的 CS2 引擎语义：
 * - 当 `viewmodel_presetpos` 为官方预设 `1/2/3`（Desktop/Couch/Classic）时，
 *   以预设值覆盖来源层级更低（或默认）的 `viewmodel_fov` 与三轴偏移；
 * - 若同层级或更高非默认层级（例如同 `.vcfg` 或 `autoexec.cfg`）显式设置了
 *   某字段，则保留该显式覆盖值。
 */
export function resolveOverviewViewmodel(
  profile: ConfigProfile | null | undefined,
): ResolvedOverviewViewmodel {
  const presetEntry = getConvarOrDefault(profile, 'viewmodel_presetpos')
  const fovEntry = getConvarOrDefault(profile, 'viewmodel_fov')
  const oxEntry = getConvarOrDefault(profile, 'viewmodel_offset_x')
  const oyEntry = getConvarOrDefault(profile, 'viewmodel_offset_y')
  const ozEntry = getConvarOrDefault(profile, 'viewmodel_offset_z')
  const leftEntry = getConvarOrDefault(profile, 'cl_prefer_lefthanded')

  const parsedPreset = Math.trunc(Number(String(presetEntry.value ?? '').trim()))
  const officialPreset = Number.isFinite(parsedPreset)
    ? OFFICIAL_VIEWMODEL_PRESETS[parsedPreset]
    : undefined
  const presetRank = convarSourceRank(presetEntry.source)

  const pickField = (
    entry: ConvarEntry,
    presetVal: number | undefined,
    fallback: string,
  ): string => {
    const entryRank = convarSourceRank(entry.source)
    if (officialPreset && presetVal !== undefined) {
      // 显式字段必须来自非默认层且层级 >= presetpos 所在层才覆盖官方预设
      if (entry.value !== '' && entryRank > 0 && entryRank >= presetRank) {
        return entry.value
      }
      return String(presetVal)
    }
    return entry.value || fallback
  }

  const fov = pickField(fovEntry, officialPreset?.fov, '60')
  const offsetX = pickField(oxEntry, officialPreset?.x, '1')
  const offsetY = pickField(oyEntry, officialPreset?.y, '1')
  const offsetZ = pickField(ozEntry, officialPreset?.z, '-1.5')

  const leftRaw = (leftEntry.value || 'false').trim().toLowerCase()
  const leftHanded = leftRaw === 'true' || leftRaw === '1'

  const tracked = [presetEntry, fovEntry, oxEntry, oyEntry, ozEntry, leftEntry]
  const highestEntry = tracked.reduce((best, cur) =>
    convarSourceRank(cur.source) > convarSourceRank(best.source) ? cur : best,
  )

  return {
    fov,
    offsetX,
    offsetY,
    offsetZ,
    presetPos: Number.isFinite(parsedPreset) ? parsedPreset : 1,
    leftHanded,
    highestEntry,
    overriddenByCfg: tracked.some((e) => e.overridden_by_cfg),
  }
}

export interface MouseMetrics {
  dpi: number
  sensitivity: number
  zoomSensitivityRatio: number
  mYaw: number
  sensitivityYScale: number
  edpi: number
  cmPer360: number
  isCustomMYaw: boolean
}

export interface BindKeyDisplay {
  label: string
  rawKey: string
  isScancode: boolean
  changed: boolean
}

export type ActionTranslationTier = 'competitive' | 'alias' | 'dictionary' | 'raw'

export interface ActionTranslation {
  tier: ActionTranslationTier
  label: string
  aliasName?: string
  aliasBody?: string
  aliasHint?: string
}

export type BindingCategory =
  | 'movement'
  | 'combat'
  | 'weapons'
  | 'grenades'
  | 'communication'
  | 'ui'
  | 'other'

export interface BindingCategoryOption {
  id: 'all' | BindingCategory
  label: string
}

export const BINDING_CATEGORIES: BindingCategoryOption[] = [
  { id: 'all', label: '全部' },
  { id: 'movement', label: '移动' },
  { id: 'combat', label: '战斗' },
  { id: 'weapons', label: '武器' },
  { id: 'grenades', label: '投掷物' },
  { id: 'communication', label: '交流' },
  { id: 'ui', label: '界面' },
  { id: 'other', label: '其他' },
]

export interface SourceBadgeMeta {
  label: string
  shortLabel: string
  tone: 'autoexec' | 'launch' | 'user' | 'machine' | 'default'
  tooltip: string
}

export type OverviewFieldEditor =
  | {
      kind: 'range'
      min: number
      max: number
      step: number
      decimals?: number
      unit?: string
      zeroLabel?: string
    }
  | {
      kind: 'bool'
    }
  | {
      kind: 'enum'
      options: { value: string; label: string }[]
    }
  | {
      kind: 'readonly'
      reason: string
    }

export interface OverviewFieldSpec {
  key: string
  label: string
  hint?: string
  format?: (raw: string) => string
  editor?: OverviewFieldEditor
}

export interface ConfigOverviewProfileSummary {
  sensitivityText: string
  radarScaleText: string
  boundKeyCount: number
  autoexecMissingLaunch: boolean
}

/** 读取保存在浏览器 localStorage 的鼠标 DPI（绝不写入 CS2 或后端配置）。 */
export function readSavedMouseDpi(): number {
  if (typeof localStorage === 'undefined') return DEFAULT_MOUSE_DPI
  try {
    const raw = localStorage.getItem(MOUSE_DPI_STORAGE_KEY)
    if (!raw) return DEFAULT_MOUSE_DPI
    const parsed = Number(raw)
    if (!Number.isFinite(parsed) || parsed < 50 || parsed > 50000) {
      return DEFAULT_MOUSE_DPI
    }
    return Math.round(parsed)
  } catch {
    return DEFAULT_MOUSE_DPI
  }
}

/** 保存鼠标 DPI 至浏览器 localStorage。 */
export function saveMouseDpi(dpi: number): void {
  if (typeof localStorage === 'undefined') return
  if (!Number.isFinite(dpi) || dpi < 50 || dpi > 50000) return
  try {
    localStorage.setItem(MOUSE_DPI_STORAGE_KEY, String(Math.round(dpi)))
  } catch {
    // 忽略受限环境下的存储失败
  }
}

export function parseNumericConvar(entry: ConvarEntry | undefined, fallback: number): number {
  if (!entry) return fallback
  const n = Number(String(entry.value ?? '').trim())
  return Number.isFinite(n) ? n : fallback
}

export function formatNumericDisplay(raw: string | number, maxDecimals = 4): string {
  const num = typeof raw === 'number' ? raw : Number(String(raw ?? '').trim())
  if (!Number.isFinite(num)) return String(raw ?? '')
  const factor = Math.pow(10, maxDecimals)
  const rounded = Math.round(num * factor) / factor
  return String(rounded === 0 ? 0 : rounded)
}

export function formatBoolDisplay(raw: string): string {
  const v = String(raw ?? '').trim().toLowerCase()
  if (v === '1' || v === 'true') return '开启'
  if (v === '0' || v === 'false') return '关闭'
  return raw
}

/** 标准化布尔值为 '1' 或 '0'。 */
export function normalizeBoolConvarValue(raw: string | undefined): '0' | '1' {
  const v = String(raw ?? '').trim().toLowerCase()
  return v === '1' || v === 'true' ? '1' : '0'
}

/** 实时计算 eDPI、cm/360° 与非默认 m_yaw 提醒状态（支持编辑态草稿覆盖值）。 */
export function calculateMouseMetrics(
  profile: ConfigProfile | null | undefined,
  dpi: number,
  overrides?: Record<string, string>,
): MouseMetrics {
  const safeDpi = Number.isFinite(dpi) && dpi > 0 ? dpi : DEFAULT_MOUSE_DPI
  const convars = profile?.convars ?? {}
  const readNum = (key: string, fallback: number): number => {
    if (overrides && Object.prototype.hasOwnProperty.call(overrides, key)) {
      const n = Number(String(overrides[key] ?? '').trim())
      if (Number.isFinite(n)) return n
    }
    return parseNumericConvar(convars[key], fallback)
  }
  const sensitivity = readNum('sensitivity', 1.25)
  const zoomSensitivityRatio = readNum('zoom_sensitivity_ratio', 1)
  const mYaw = readNum('m_yaw', DEFAULT_CS2_M_YAW)
  const sensitivityYScale = readNum('sensitivity_y_scale', 1)

  const edpi = safeDpi * sensitivity
  const denom = safeDpi * sensitivity * Math.abs(mYaw)
  const cmPer360 = denom > 0 ? (360 / denom) * 2.54 : 0
  const isCustomMYaw = Math.abs(mYaw - DEFAULT_CS2_M_YAW) > 1e-6

  return {
    dpi: safeDpi,
    sensitivity,
    zoomSensitivityRatio,
    mYaw,
    sensitivityYScale,
    edpi,
    cmPer360,
    isCustomMYaw,
  }
}

/** CS2 常见键名与 USB HID 物理 scancode 可读展示表（仅展示，不改写原始键名）。 */
const KEY_LABEL_MAP: Record<string, string> = {
  // 鼠标
  mouse1: '鼠标左键',
  mouse2: '鼠标右键',
  mouse3: '鼠标中键',
  mouse4: '鼠标侧键 4 (后退)',
  mouse5: '鼠标侧键 5 (前进)',
  mwheelup: '滚轮向上',
  mwheeldown: '滚轮向下',
  mouse_x: '鼠标 X 轴',
  mouse_y: '鼠标 Y 轴',

  // 修饰与控制键
  space: '空格',
  tab: 'Tab',
  shift: '左 Shift',
  rshift: '右 Shift',
  ctrl: '左 Ctrl',
  rctrl: '右 Ctrl',
  alt: '左 Alt',
  ralt: '右 Alt',
  capslock: 'Caps Lock',
  enter: '回车',
  escape: 'Esc',
  backspace: '退格',
  ins: 'Insert',
  del: 'Delete',
  home: 'Home',
  end: 'End',
  pgup: 'Page Up',
  pgdn: 'Page Down',
  uparrow: '方向键 ↑',
  downarrow: '方向键 ↓',
  leftarrow: '方向键 ←',
  rightarrow: '方向键 →',
  pause: 'Pause',
  scrolllock: 'Scroll Lock',
  printscreen: 'Print Screen',
  lwin: '左 Win',
  rwin: '右 Win',
  apps: '菜单键',

  // 符号键
  semicolon: '; 分号',
  backquote: '` 波浪号',
  '`': '` 波浪号',
  '~': '` 波浪号',
  minus: '- 减号',
  equals: '= 等号',
  lbracket: '[ 左括号',
  rbracket: '] 右括号',
  backslash: '\\ 反斜杠',
  apostrophe: "' 单引号",
  comma: ', 逗号',
  period: '. 句号',
  slash: '/ 斜杠',

  // 小键盘
  kp_0: '小键盘 0',
  kp_1: '小键盘 1',
  kp_2: '小键盘 2',
  kp_3: '小键盘 3',
  kp_4: '小键盘 4',
  kp_5: '小键盘 5',
  kp_6: '小键盘 6',
  kp_7: '小键盘 7',
  kp_8: '小键盘 8',
  kp_9: '小键盘 9',
  kp_ins: '小键盘 0',
  kp_end: '小键盘 1',
  kp_downarrow: '小键盘 2',
  kp_pgdn: '小键盘 3',
  kp_leftarrow: '小键盘 4',
  kp_rightarrow: '小键盘 6',
  kp_home: '小键盘 7',
  kp_uparrow: '小键盘 8',
  kp_pgup: '小键盘 9',
  kp_del: '小键盘 .',
  kp_enter: '小键盘回车',
  kp_plus: '小键盘 +',
  kp_minus: '小键盘 -',
  kp_multiply: '小键盘 *',
  kp_divide: '小键盘 /',
  kp_slash: '小键盘 /',
  kp_numlock: 'Num Lock',
  kp_equal: '小键盘 =',

  // USB HID 物理 scancode (Source 2 / CS2 常用 4..231)
  scancode4: 'A',
  scancode5: 'B',
  scancode6: 'C',
  scancode7: 'D',
  scancode8: 'E',
  scancode9: 'F',
  scancode10: 'G',
  scancode11: 'H',
  scancode12: 'I',
  scancode13: 'J',
  scancode14: 'K',
  scancode15: 'L',
  scancode16: 'M',
  scancode17: 'N',
  scancode18: 'O',
  scancode19: 'P',
  scancode20: 'Q',
  scancode21: 'R',
  scancode22: 'S',
  scancode23: 'T',
  scancode24: 'U',
  scancode25: 'V',
  scancode26: 'W',
  scancode27: 'X',
  scancode28: 'Y',
  scancode29: 'Z',
  scancode30: '1',
  scancode31: '2',
  scancode32: '3',
  scancode33: '4',
  scancode34: '5',
  scancode35: '6',
  scancode36: '7',
  scancode37: '8',
  scancode38: '9',
  scancode39: '0',
  scancode40: '回车',
  scancode41: 'Esc',
  scancode42: '退格',
  scancode43: 'Tab',
  scancode44: '空格',
  scancode45: '-',
  scancode46: '=',
  scancode47: '[',
  scancode48: ']',
  scancode49: '\\',
  scancode50: '#',
  scancode51: ';',
  scancode52: "'",
  scancode53: '`',
  scancode54: ',',
  scancode55: '.',
  scancode56: '/',
  scancode57: 'Caps Lock',
  scancode58: 'F1',
  scancode59: 'F2',
  scancode60: 'F3',
  scancode61: 'F4',
  scancode62: 'F5',
  scancode63: 'F6',
  scancode64: 'F7',
  scancode65: 'F8',
  scancode66: 'F9',
  scancode67: 'F10',
  scancode68: 'F11',
  scancode69: 'F12',
  scancode70: 'Print Screen',
  scancode71: 'Scroll Lock',
  scancode72: 'Pause',
  scancode73: 'Insert',
  scancode74: 'Home',
  scancode75: 'Page Up',
  scancode76: 'Delete',
  scancode77: 'End',
  scancode78: 'Page Down',
  scancode79: '方向键 →',
  scancode80: '方向键 ←',
  scancode81: '方向键 ↓',
  scancode82: '方向键 ↑',
  scancode83: 'Num Lock',
  scancode84: '小键盘 /',
  scancode85: '小键盘 *',
  scancode86: '小键盘 -',
  scancode87: '小键盘 +',
  scancode88: '小键盘回车',
  scancode89: '小键盘 1',
  scancode90: '小键盘 2',
  scancode91: '小键盘 3',
  scancode92: '小键盘 4',
  scancode93: '小键盘 5',
  scancode94: '小键盘 6',
  scancode95: '小键盘 7',
  scancode96: '小键盘 8',
  scancode97: '小键盘 9',
  scancode98: '小键盘 0',
  scancode99: '小键盘 .',
  scancode100: '非美标 \\',
  scancode224: '左 Ctrl',
  scancode225: '左 Shift',
  scancode226: '左 Alt',
  scancode227: '左 Win',
  scancode228: '右 Ctrl',
  scancode229: '右 Shift',
  scancode230: '右 Alt',
  scancode231: '右 Win',
}

/** 将键名或物理 scancode 转为可读显示标签（原始键名保持原样）。 */
export function formatBindKeyLabel(rawKey: string): BindKeyDisplay {
  const trimmed = (rawKey || '').trim()
  const lower = trimmed.toLowerCase()
  const isScancode = lower.startsWith('scancode')

  if (KEY_LABEL_MAP[lower]) {
    const label = KEY_LABEL_MAP[lower]
    return {
      label,
      rawKey: trimmed,
      isScancode,
      changed: label.toLowerCase() !== lower,
    }
  }
  if (/^[a-z0-9]$/.test(lower) || /^f(?:1[0-2]|[1-9])$/.test(lower)) {
    const upper = trimmed.toUpperCase()
    return {
      label: upper,
      rawKey: trimmed,
      isScancode: false,
      changed: false,
    }
  }
  return {
    label: trimmed.toUpperCase(),
    rawKey: trimmed,
    isScancode,
    changed: false,
  }
}

/** Tier 1: 高频竞技动作中文直译表。 */
const COMPETITIVE_ACTION_MAP: Record<string, string> = {
  '+forward': '向前移动',
  '+back': '向后移动',
  '+left': '向左移动',
  '+right': '向右移动',
  '+moveleft': '向左移动',
  '+moveright': '向右移动',
  '+jump': '跳跃',
  '+duck': '下蹲',
  '+sprint': '静步 / 慢走',
  '+speed': '静步 / 慢走',
  '+walk': '静步 / 慢走',
  '+attack': '开火',
  '+attack2': '开镜 / 拆装消音器',
  '+reload': '换弹',
  '+use': '互动 / 拆包 / 开门',
  '+lookatweapon': '检视武器',
  '+spray_menu': '喷漆轮盘',
  '+showscores': '查看计分板',
  '+voicerecord': '按住说话 / 开麦',
  '+radialradio': '战术轮盘语音 1',
  '+radialradio2': '战术轮盘语音 2',
  '+radialradio3': '战术轮盘语音 3',
  '+cl_show_team_equipment': '显示队友装备',
  slot1: '切出主武器',
  slot2: '切出手枪',
  slot3: '切出匕首',
  slot4: '循环切换投掷物',
  slot5: '切出 C4 炸弹',
  slot6: '切出高爆手雷 (HE)',
  slot7: '切出闪光弹',
  slot8: '切出烟雾弹',
  slot9: '切出诱饵弹',
  slot10: '切出燃烧弹 / 燃烧瓶',
  slot11: '切出电击枪 (Zeus)',
  slot12: '切出医疗针',
  slot13: '切出功能道具',
  lastinv: '切回上次武器 (Q 切)',
  invnext: '下一武器',
  invprev: '上一武器',
  invnextnongrenade: '切换主/副武器',
  drop: '丢弃当前武器',
  buymenu: '打开购买菜单',
  autobuy: '自动购买',
  rebuy: '重新购买上回合装备',
  sellbackall: '退回本回合已购装备',
  messagemode: '全局文字聊天',
  messagemode2: '队内文字聊天',
  player_ping: '标记地点 (Ping)',
  radio: '无线电消息',
  radio1: '无线电指令菜单 1',
  radio2: '无线电指令菜单 2',
  radio3: '无线电指令菜单 3',
  teammenu: '选择阵营菜单',
  switchhands: '切换左右手持枪',
  toggleconsole: '打开 / 关闭控制台',
  cancelselect: '取消选择 / 游戏菜单',
  noclip: '穿墙飞行 (练习模式)',
  sv_rethrow_last_grenade: '重扔上一颗投掷物',
  clutch_mode_toggle: '残局静音开关',
  callvote: '发起投票',
  show_loadout_toggle: '切换装备栏常显',
  '<unbound>': '已解绑',
}

const BUY_ITEM_LABELS: Record<string, string> = {
  ak47: 'AK-47 / M4',
  m4a1: 'M4A4 / M4A1-S',
  m4a1_silencer: 'M4A1-S',
  awp: 'AWP',
  deagle: '沙漠之鹰',
  vest: '防弹衣',
  vesthelm: '全甲 (头盔+防弹衣)',
  defuser: '拆弹器',
  flashbang: '闪光弹',
  smokegrenade: '烟雾弹',
  hegrenade: '高爆手雷',
  molotov: '燃烧瓶 / 燃烧弹',
  incgrenade: '燃烧弹',
  decoy: '诱饵弹',
}

function translateSingleToken(
  stmt: string,
  aliases: Record<string, AliasEntry>,
  allowAlias: boolean,
): ActionTranslation {
  const trimmed = stmt.trim()
  if (!trimmed) return { tier: 'raw', label: '' }

  const lower = trimmed.toLowerCase()
  if (COMPETITIVE_ACTION_MAP[lower]) {
    return { tier: 'competitive', label: COMPETITIVE_ACTION_MAP[lower] }
  }

  // 处理 `buy <item>`、`use weapon_<x>`、`toggle <cvar>`
  const parts = trimmed.split(/\s+/)
  const head = parts[0].toLowerCase()
  const rest = parts.slice(1).join(' ').trim()

  if (head === 'buy' && rest) {
    const itemLabel = BUY_ITEM_LABELS[rest.toLowerCase()] ?? rest
    return { tier: 'competitive', label: `快捷购买：${itemLabel}` }
  }
  if (head === 'use' && rest) {
    const weapon = rest.toLowerCase().replace(/^weapon_/, '')
    const weaponMap: Record<string, string> = {
      knife: '匕首',
      c4: 'C4 炸弹',
      flashbang: '闪光震撼弹',
      smokegrenade: '烟雾弹',
      hegrenade: '高爆手雷',
      molotov: '燃烧瓶',
      incgrenade: '燃烧弹',
      decoy: '诱饵弹',
    }
    return { tier: 'competitive', label: `切出 ${weaponMap[weapon] ?? rest}` }
  }
  if (head === 'toggle' && parts[1]) {
    const targetCmd = findCommand(parts[1])
    if (targetCmd?.desc) {
      return { tier: 'dictionary', label: `切换：${targetCmd.desc}` }
    }
    return { tier: 'competitive', label: `切换开关：${parts[1]}` }
  }

  // Tier 2: 自定义 alias 展开
  if (allowAlias) {
    const aliasMatch = aliases[trimmed] ?? Object.values(aliases).find((a) => a.name.toLowerCase() === head)
    if (aliasMatch) {
      const hint = translateCompoundBody(aliasMatch.body, aliases, false)
      return {
        tier: 'alias',
        label: hint ? `别名（${hint}）` : `别名：${aliasMatch.name}`,
        aliasName: aliasMatch.name,
        aliasBody: aliasMatch.body,
        aliasHint: hint,
      }
    }
  }

  // Tier 3: 全量 CS2 指令词典（5,810 条）
  const dictCmd = findCommand(head)
  if (dictCmd) {
    const desc = dictCmd.desc || dictCmd.category
    return {
      tier: 'dictionary',
      label: rest ? `${desc} (${rest})` : desc,
    }
  }

  return { tier: 'raw', label: trimmed }
}

function translateCompoundBody(
  action: string,
  aliases: Record<string, AliasEntry>,
  allowAlias: boolean,
): string {
  const segments = action
    .split(';')
    .map((s) => s.trim())
    .filter(Boolean)
  if (segments.length === 0) return ''
  const labels = segments.map((seg) => translateSingleToken(seg, aliases, allowAlias).label).filter(Boolean)
  return labels.join('；')
}

/** 三级动作翻译：高频竞技直译 → autoexec alias 展开 → 全量 CS2 指令词典。 */
export function translateBindAction(
  action: string,
  aliases: Record<string, AliasEntry> = {},
): ActionTranslation {
  const trimmed = (action || '').trim()
  if (!trimmed) return { tier: 'raw', label: '' }

  // 先尝试整串精确匹配（单条语句或自定义 alias）
  if (!trimmed.includes(';')) {
    return translateSingleToken(trimmed, aliases, true)
  }

  const segments = trimmed
    .split(';')
    .map((s) => s.trim())
    .filter(Boolean)
  if (segments.length === 1) {
    return translateSingleToken(segments[0], aliases, true)
  }

  const translated = segments.map((seg) => translateSingleToken(seg, aliases, true))
  const aliasEntry = translated.find((t) => t.tier === 'alias')
  const bestTier: ActionTranslationTier = translated.some((t) => t.tier === 'alias')
    ? 'alias'
    : translated.some((t) => t.tier === 'competitive')
      ? 'competitive'
      : translated.some((t) => t.tier === 'dictionary')
        ? 'dictionary'
        : 'raw'

  return {
    tier: bestTier,
    label: translated.map((t) => t.label).filter(Boolean).join('；'),
    aliasName: aliasEntry?.aliasName,
    aliasBody: aliasEntry?.aliasBody,
    aliasHint: aliasEntry?.aliasHint,
  }
}

/** 按动作语义对按键绑定归类，用于按键过滤标签页。 */
export function categorizeBinding(
  entry: BindingEntry,
  aliases: Record<string, AliasEntry> = {},
): BindingCategory {
  if (entry.is_unbound) return 'other'
  const rawAction = (entry.action || '').trim().toLowerCase()
  const aliasTarget = aliases[entry.action]?.body?.toLowerCase() ?? ''
  const haystack = `${rawAction} ${aliasTarget}`

  if (/(?:^|[\s;])\+(?:forward|back|left|right|moveleft|moveright|jump|duck|sprint|speed|walk)\b/.test(haystack)) {
    return 'movement'
  }
  if (/(?:^|[\s;])\+(?:attack|attack2|reload|use)\b/.test(haystack)) {
    return 'combat'
  }
  if (
    /\bslot(?:4|6|7|8|9|10)\b/.test(haystack) ||
    /\b(?:flashbang|smokegrenade|hegrenade|molotov|incgrenade|decoy|sv_rethrow_last_grenade)\b/.test(haystack)
  ) {
    return 'grenades'
  }
  if (
    /\bslot(?:1|2|3|5|11|12|13)\b/.test(haystack) ||
    /\b(?:lastinv|invnext|invprev|drop|switchhands)\b/.test(haystack) ||
    /(?:^|[\s;])\+lookatweapon\b/.test(haystack)
  ) {
    return 'weapons'
  }
  if (
    /(?:^|[\s;])\+(?:voicerecord|radialradio|radialradio2|radialradio3)\b/.test(haystack) ||
    /\b(?:messagemode|messagemode2|player_ping|radio|radio1|radio2|radio3|clutch_mode_toggle)\b/.test(haystack)
  ) {
    return 'communication'
  }
  if (
    /(?:^|[\s;])\+showscores\b/.test(haystack) ||
    /\b(?:buymenu|autobuy|rebuy|sellbackall|teammenu|toggleconsole|cancelselect|callvote|buy\s)\b/.test(haystack)
  ) {
    return 'ui'
  }
  return 'other'
}

export function describeConfigSource(source: string, sourceFile?: string): SourceBadgeMeta {
  switch (source) {
    case 'autoexec':
      return {
        label: sourceFile || 'autoexec.cfg',
        shortLabel: sourceFile && sourceFile !== 'autoexec.cfg' ? sourceFile : 'autoexec.cfg',
        tone: 'autoexec',
        tooltip: `由 ${sourceFile || 'autoexec.cfg'} 覆盖生效`,
      }
    case 'launch_exec':
      return {
        label: sourceFile ? `+exec ${sourceFile}` : '启动项 +exec',
        shortLabel: sourceFile ? `+exec ${sourceFile}` : '+exec',
        tone: 'launch',
        tooltip: `由 Steam 启动项 +exec ${sourceFile || ''} 加载`,
      }
    case 'launch_cvar':
      return {
        label: '启动项 +cvar',
        shortLabel: '启动项',
        tone: 'launch',
        tooltip: '由 Steam 启动项传入，优先级最高',
      }
    case 'user_convars':
      return {
        label: 'user_convars',
        shortLabel: '账号配置',
        tone: 'user',
        tooltip: '来自账号配置 (cs2_user_convars_0_slot0.vcfg)',
      }
    case 'user_keys':
      return {
        label: 'user_keys',
        shortLabel: '账号按键',
        tone: 'user',
        tooltip: '来自账号按键配置 (cs2_user_keys_0_slot0.vcfg)',
      }
    case 'machine_convars':
      return {
        label: 'machine_convars',
        shortLabel: '本机配置',
        tone: 'machine',
        tooltip: '来自本机配置 (cs2_machine_convars.vcfg)',
      }
    default:
      return {
        label: 'default',
        shortLabel: '游戏默认',
        tone: 'default',
        tooltip: '未在配置中修改，使用游戏默认值',
      }
  }
}

function quoteIfNeeded(value: string): string {
  const s = String(value ?? '')
  if (s === '') return '""'
  if (/[\s;"{}]/.test(s)) {
    return `"${s.replace(/"/g, '\\"')}"`
  }
  return s
}

/** 格式化单条 ConVar 为可直接粘贴进 CS2 控制台的指令。 */
export function formatConvarConsoleCommand(name: string, value: string): string {
  return `${name} ${quoteIfNeeded(value)}`
}

/** 格式化单条按键绑定为可直接粘贴进 CS2 控制台的指令。 */
export function formatBindingConsoleCommand(rawKey: string, action: string, isUnbound: boolean): string {
  const safeKey = rawKey.replace(/"/g, '')
  if (isUnbound) {
    return `unbind "${safeKey}"`
  }
  const safeAction = action.replace(/"/g, "'")
  return `bind "${safeKey}" "${safeAction}"`
}

/** 提炼账号卡片紧凑摘要行所需的三个关键指标（灵敏度 / 雷达缩放 / 已绑定按键数）。 */
export function summarizeConfigProfile(profile: ConfigProfile | null | undefined): ConfigOverviewProfileSummary {
  if (!profile) {
    return {
      sensitivityText: '',
      radarScaleText: '',
      boundKeyCount: 0,
      autoexecMissingLaunch: false,
    }
  }
  const convars = profile.convars ?? {}
  const sens = convars.sensitivity ? formatNumericDisplay(convars.sensitivity.value, 3) : ''
  const radar = convars.cl_radar_scale ? formatNumericDisplay(convars.cl_radar_scale.value, 2) : ''
  const boundKeyCount = Object.values(profile.bindings ?? {}).filter((b) => !b.is_unbound).length

  return {
    sensitivityText: sens,
    radarScaleText: radar,
    boundKeyCount,
    autoexecMissingLaunch: Boolean(profile.autoexec_missing_launch),
  }
}

// ---- 六大核心分区字段清单 ----

const HUD_COLOR_LABELS: Record<string, string> = {
  '0': '0 · 阵营色',
  '1': '1 · 白色',
  '2': '2 · 浅蓝',
  '3': '3 · 蓝色',
  '4': '4 · 紫色',
  '5': '5 · 红色',
  '6': '6 · 橙色',
  '7': '7 · 黄色',
  '8': '8 · 绿色',
  '9': '9 · 青色',
  '10': '10 · 粉色',
  '11': '11 · 浅灰',
  '12': '12 · 暗红',
}

const TELEMETRY_SHOW_LABELS: Record<string, string> = {
  '0': '0 · 从不显示',
  '1': '1 · 仅异常时显示',
  '2': '2 · 始终显示',
}

const HEADPHONE_EQ_LABELS: Record<string, string> = {
  '0': '0 · 自然 (Natural)',
  '1': '1 · 清脆 (Crisp)',
  '2': '2 · 柔和 (Smooth)',
}

const NET_BUFFER_LABELS: Record<string, string> = {
  '0': '0 · 无缓冲 (最低延迟)',
  '1': '1 · 1 Tick 缓冲',
  '2': '2 · 2 Tick 缓冲',
}

const enumOptionsFromMap = (labels: Record<string, string>) =>
  Object.entries(labels).map(([value, label]) => ({ value, label }))

export const MOUSE_SECTION_FIELDS: OverviewFieldSpec[] = [
  {
    key: 'sensitivity',
    label: '鼠标灵敏度',
    format: (v) => formatNumericDisplay(v, 4),
    editor: { kind: 'range', min: 0.1, max: 10, step: 0.01, decimals: 4 },
  },
  {
    key: 'zoom_sensitivity_ratio',
    label: '开镜灵敏度倍率',
    format: (v) => formatNumericDisplay(v, 4),
    editor: { kind: 'range', min: 0.1, max: 3, step: 0.01, decimals: 4 },
  },
  {
    key: 'm_yaw',
    label: '横向灵敏度比例 (m_yaw)',
    format: (v) => formatNumericDisplay(v, 5),
    editor: { kind: 'range', min: 0.01, max: 0.05, step: 0.0005, decimals: 5 },
  },
  {
    key: 'sensitivity_y_scale',
    label: '垂直灵敏度比例',
    format: (v) => formatNumericDisplay(v, 4),
    editor: { kind: 'range', min: 0.5, max: 2, step: 0.05, decimals: 4 },
  },
]

export const RADAR_HUD_SECTION_FIELDS: OverviewFieldSpec[] = [
  {
    key: 'cl_hud_radar_scale',
    label: '雷达框体大小',
    format: (v) => formatNumericDisplay(v, 2),
    editor: { kind: 'range', min: 0.8, max: 1.3, step: 0.05, decimals: 2 },
  },
  {
    key: 'cl_radar_scale',
    label: '雷达地图缩放',
    format: (v) => formatNumericDisplay(v, 2),
    editor: { kind: 'range', min: 0.25, max: 1.0, step: 0.05, decimals: 2 },
  },
  {
    key: 'cl_radar_always_centered',
    label: '雷达始终居中',
    format: formatBoolDisplay,
    editor: { kind: 'bool' },
  },
  {
    key: 'cl_radar_rotate',
    label: '雷达随视角旋转',
    format: formatBoolDisplay,
    editor: { kind: 'bool' },
  },
  {
    key: 'cl_radar_icon_scale_min',
    label: '雷达图标最小尺寸',
    format: (v) => formatNumericDisplay(v, 2),
    editor: { kind: 'range', min: 0.4, max: 1.25, step: 0.05, decimals: 2 },
  },
  {
    key: 'hud_scaling',
    label: 'HUD 整体缩放',
    format: (v) => formatNumericDisplay(v, 2),
    editor: { kind: 'range', min: 0.5, max: 1.1, step: 0.05, decimals: 2 },
  },
  {
    key: 'cl_hud_color',
    label: 'HUD 主题色',
    format: (v) => HUD_COLOR_LABELS[v.trim()] ?? v,
    editor: { kind: 'enum', options: enumOptionsFromMap(HUD_COLOR_LABELS) },
  },
  {
    key: 'safezonex',
    label: 'HUD 水平安全区',
    format: (v) => formatNumericDisplay(v, 2),
    editor: { kind: 'range', min: 0.5, max: 1.0, step: 0.01, decimals: 2 },
  },
  {
    key: 'safezoney',
    label: 'HUD 垂直安全区',
    format: (v) => formatNumericDisplay(v, 2),
    editor: { kind: 'range', min: 0.5, max: 1.0, step: 0.01, decimals: 2 },
  },
]

export const NETWORK_TELEMETRY_SECTION_FIELDS: OverviewFieldSpec[] = [
  {
    key: 'cl_predict_body_shot_fx',
    label: '命中身体伤害预测',
    format: formatBoolDisplay,
    editor: { kind: 'bool' },
  },
  {
    key: 'cl_predict_head_shot_fx',
    label: '命中爆头伤害预测',
    format: formatBoolDisplay,
    editor: { kind: 'bool' },
  },
  {
    key: 'cl_predict_kill_ragdolls',
    label: '击杀布娃娃预测',
    format: formatBoolDisplay,
    editor: { kind: 'bool' },
  },
  {
    key: 'cl_net_buffer_ticks',
    label: '抖动缓冲 (Tick)',
    format: (v) => NET_BUFFER_LABELS[v.trim()] ?? v,
    editor: { kind: 'enum', options: enumOptionsFromMap(NET_BUFFER_LABELS) },
  },
  {
    key: 'cl_hud_telemetry_frametime_show',
    label: '帧数 / 帧时间显示',
    format: (v) => TELEMETRY_SHOW_LABELS[v.trim()] ?? v,
    editor: { kind: 'enum', options: enumOptionsFromMap(TELEMETRY_SHOW_LABELS) },
  },
  {
    key: 'cl_hud_telemetry_ping_show',
    label: '延迟 (Ping) 显示',
    format: (v) => TELEMETRY_SHOW_LABELS[v.trim()] ?? v,
    editor: { kind: 'enum', options: enumOptionsFromMap(TELEMETRY_SHOW_LABELS) },
  },
  {
    key: 'cl_hud_telemetry_net_misdelivery_show',
    label: '丢包 / 抖动显示',
    format: (v) => TELEMETRY_SHOW_LABELS[v.trim()] ?? v,
    editor: { kind: 'enum', options: enumOptionsFromMap(TELEMETRY_SHOW_LABELS) },
  },
  {
    key: 'cl_hud_telemetry_net_detailed',
    label: '详细网络状态图',
    format: formatBoolDisplay,
    editor: { kind: 'bool' },
  },
  {
    key: 'rate',
    label: '最大网络带宽 (rate)',
    format: (v) => formatNumericDisplay(v, 0),
    editor: { kind: 'range', min: 98304, max: 1000000, step: 10000, decimals: 0 },
  },
  {
    key: 'mm_dedicated_search_maxping',
    label: '匹配最大延迟上限 (ms)',
    format: (v) => formatNumericDisplay(v, 0),
    editor: { kind: 'range', min: 25, max: 350, step: 5, decimals: 0, unit: 'ms' },
  },
]

export const AUDIO_VISUAL_SECTION_FIELDS: OverviewFieldSpec[] = [
  {
    key: 'volume',
    label: '主音量',
    format: (v) => formatNumericDisplay(v, 2),
    editor: { kind: 'range', min: 0, max: 1, step: 0.01, decimals: 2 },
  },
  {
    key: 'snd_voipvolume',
    label: '队友语音音量',
    format: (v) => formatNumericDisplay(v, 2),
    editor: { kind: 'range', min: 0, max: 2, step: 0.05, decimals: 2 },
  },
  {
    key: 'snd_headphone_eq',
    label: '耳机均衡器 (EQ)',
    format: (v) => HEADPHONE_EQ_LABELS[v.trim()] ?? v,
    editor: { kind: 'enum', options: enumOptionsFromMap(HEADPHONE_EQ_LABELS) },
  },
  {
    key: 'snd_spatialize_lerp',
    label: '左右声道隔离度',
    format: (v) => formatNumericDisplay(v, 2),
    editor: { kind: 'range', min: 0, max: 1, step: 0.05, decimals: 2 },
  },
  {
    key: 'snd_steamaudio_enable_perspective_correction',
    label: '声学透视校正',
    format: formatBoolDisplay,
    editor: { kind: 'bool' },
  },
  {
    key: 'snd_mvp_volume',
    label: '回合 MVP 音乐音量',
    format: (v) => formatNumericDisplay(v, 2),
    editor: { kind: 'range', min: 0, max: 1, step: 0.05, decimals: 2 },
  },
  {
    key: 'sound_device_override',
    label: '音频输出设备',
    format: (v) => (v.trim() ? v : '系统默认'),
    editor: { kind: 'readonly', reason: '绑定当前电脑音频硬件，不写入通用 autoexec.cfg' },
  },
  {
    key: 'r_fullscreen_gamma',
    label: '全屏伽马亮度',
    format: (v) => formatNumericDisplay(v, 2),
    editor: { kind: 'range', min: 1.0, max: 4.0, step: 0.05, decimals: 2 },
  },
  {
    key: 'fps_max',
    label: '游戏内帧率上限',
    format: (v) => (Number(v) === 0 ? '0 (不限制)' : formatNumericDisplay(v, 0)),
    editor: { kind: 'range', min: 0, max: 1000, step: 10, decimals: 0, zeroLabel: '不限制' },
  },
  {
    key: 'cl_spec_flashbang_opacity',
    label: '观战致盲不透明度',
    format: (v) => formatNumericDisplay(v, 2),
    editor: { kind: 'range', min: 0, max: 1, step: 0.05, decimals: 2 },
  },
]
