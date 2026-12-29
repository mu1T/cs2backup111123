import type { ManagedKeybindMode } from '../types'

const CODE_TO_CS2_KEY: Record<string, string> = {
  Space: 'space',
  Tab: 'tab',
  ShiftLeft: 'shift',
  ShiftRight: 'rshift',
  ControlLeft: 'ctrl',
  ControlRight: 'rctrl',
  AltLeft: 'alt',
  AltRight: 'ralt',
  CapsLock: 'capslock',
  Enter: 'enter',
  Backspace: 'backspace',
  Insert: 'ins',
  Delete: 'del',
  Home: 'home',
  End: 'end',
  PageUp: 'pgup',
  PageDown: 'pgdn',
  ArrowUp: 'uparrow',
  ArrowDown: 'downarrow',
  ArrowLeft: 'leftarrow',
  ArrowRight: 'rightarrow',
  Pause: 'pause',
  ScrollLock: 'scrolllock',
  Backquote: '`',
  Minus: '-',
  Equal: '=',
  BracketLeft: '[',
  BracketRight: ']',
  Backslash: '\\',
  Semicolon: 'semicolon',
  Quote: "'",
  Comma: ',',
  Period: '.',
  Slash: '/',
  Numpad0: 'kp_0',
  Numpad1: 'kp_1',
  Numpad2: 'kp_2',
  Numpad3: 'kp_3',
  Numpad4: 'kp_4',
  Numpad5: 'kp_5',
  Numpad6: 'kp_6',
  Numpad7: 'kp_7',
  Numpad8: 'kp_8',
  Numpad9: 'kp_9',
  NumpadDecimal: 'kp_del',
  NumpadEnter: 'kp_enter',
  NumpadAdd: 'kp_plus',
  NumpadSubtract: 'kp_minus',
  NumpadMultiply: 'kp_multiply',
  NumpadDivide: 'kp_divide',
  NumLock: 'kp_numlock',
}

/**
 * Mirrors internal/vcfg/keys.go canonicalKeyAliases so frontend conflict warnings,
 * rebind key-change detection, and managed-entry matching treat `scancode*` and logical
 * keys (e.g. `scancode26` == `w`, `scancode225` == `shift`) as the same physical key.
 */
const CANONICAL_KEY_ALIASES: Record<string, string> = {
  scancode4: 'a',
  scancode5: 'b',
  scancode6: 'c',
  scancode7: 'd',
  scancode8: 'e',
  scancode9: 'f',
  scancode10: 'g',
  scancode11: 'h',
  scancode12: 'i',
  scancode13: 'j',
  scancode14: 'k',
  scancode15: 'l',
  scancode16: 'm',
  scancode17: 'n',
  scancode18: 'o',
  scancode19: 'p',
  scancode20: 'q',
  scancode21: 'r',
  scancode22: 's',
  scancode23: 't',
  scancode24: 'u',
  scancode25: 'v',
  scancode26: 'w',
  scancode27: 'x',
  scancode28: 'y',
  scancode29: 'z',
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
  scancode40: 'enter',
  scancode41: 'escape',
  scancode42: 'backspace',
  scancode43: 'tab',
  scancode44: 'space',
  scancode45: '-',
  minus: '-',
  scancode46: '=',
  equals: '=',
  scancode47: '[',
  lbracket: '[',
  scancode48: ']',
  rbracket: ']',
  scancode49: '\\',
  backslash: '\\',
  scancode51: 'semicolon',
  ';': 'semicolon',
  scancode52: "'",
  apostrophe: "'",
  scancode53: '`',
  backquote: '`',
  '~': '`',
  scancode54: ',',
  comma: ',',
  scancode55: '.',
  period: '.',
  scancode56: '/',
  slash: '/',
  scancode57: 'capslock',
  scancode58: 'f1',
  scancode59: 'f2',
  scancode60: 'f3',
  scancode61: 'f4',
  scancode62: 'f5',
  scancode63: 'f6',
  scancode64: 'f7',
  scancode65: 'f8',
  scancode66: 'f9',
  scancode67: 'f10',
  scancode68: 'f11',
  scancode69: 'f12',
  scancode70: 'printscreen',
  scancode71: 'scrolllock',
  scancode72: 'pause',
  scancode73: 'ins',
  scancode74: 'home',
  scancode75: 'pgup',
  scancode76: 'del',
  scancode77: 'end',
  scancode78: 'pgdn',
  scancode79: 'rightarrow',
  scancode80: 'leftarrow',
  scancode81: 'downarrow',
  scancode82: 'uparrow',
  scancode83: 'kp_numlock',
  scancode84: 'kp_divide',
  kp_slash: 'kp_divide',
  scancode85: 'kp_multiply',
  scancode86: 'kp_minus',
  scancode87: 'kp_plus',
  scancode88: 'kp_enter',
  scancode89: 'kp_1',
  kp_end: 'kp_1',
  scancode90: 'kp_2',
  kp_downarrow: 'kp_2',
  scancode91: 'kp_3',
  kp_pgdn: 'kp_3',
  scancode92: 'kp_4',
  kp_leftarrow: 'kp_4',
  scancode93: 'kp_5',
  scancode94: 'kp_6',
  kp_rightarrow: 'kp_6',
  scancode95: 'kp_7',
  kp_home: 'kp_7',
  scancode96: 'kp_8',
  kp_uparrow: 'kp_8',
  scancode97: 'kp_9',
  kp_pgup: 'kp_9',
  scancode98: 'kp_0',
  kp_ins: 'kp_0',
  scancode99: 'kp_del',
  scancode224: 'ctrl',
  scancode225: 'shift',
  scancode226: 'alt',
  scancode227: 'lwin',
  scancode228: 'rctrl',
  scancode229: 'rshift',
  scancode230: 'ralt',
  scancode231: 'rwin',
}

/** Returns canonical key identity collapsing `scancode*` and legacy aliases to one key. */
export function canonicalBindKey(rawKey: string): string {
  const norm = (rawKey || '').trim().toLowerCase()
  if (!norm) return ''
  return CANONICAL_KEY_ALIASES[norm] ?? norm
}

/** Reports whether two CS2 key tokens denote the same physical/logical key. */
export function areBindKeysEquivalent(a: string, b: string): boolean {
  const ca = canonicalBindKey(a)
  const cb = canonicalBindKey(b)
  return Boolean(ca) && ca === cb
}

/** Shared human-readable description of a handwritten bind conflict position. */
export function describeHandwrittenConflictPosition(
  pos: string,
  overrides: boolean,
): string {
  if (pos === 'launch_exec') {
    return '来自启动项 +exec 文件，在 autoexec.cfg 后面执行，会盖掉这里的改键'
  }
  if (overrides || pos === 'after_block') {
    return '写在改键区后面，会盖掉这里的设置；重新保存会自动把改键区移到最后'
  }
  if (pos === 'included_cfg') {
    return '来自 exec 子文件（不会改动你手写的文件）'
  }
  if (pos === 'before_block') {
    return '写在改键区前面，会被这里的改键覆盖'
  }
  return '在手写区域里，保存后这里的改键优先生效'
}

/**
 * Maps a DOM KeyboardEvent to its canonical CS2 key token.
 * Returns null for Escape (used to cancel capture) and OS meta keys.
 */
export function mapKeyboardEventToCS2Key(
  e: Pick<KeyboardEvent, 'code' | 'key'>,
): string | null {
  const code = e.code || ''
  if (code === 'Escape' || e.key === 'Escape') return null
  if (code === 'MetaLeft' || code === 'MetaRight') return null

  if (CODE_TO_CS2_KEY[code]) {
    return CODE_TO_CS2_KEY[code]
  }
  if (/^Key([A-Z])$/.test(code)) {
    return code.slice(3).toLowerCase()
  }
  if (/^Digit([0-9])$/.test(code)) {
    return code.slice(5)
  }
  if (/^F([1-9]|1[0-2])$/.test(code)) {
    return code.toLowerCase()
  }
  return null
}

/** Maps a DOM MouseEvent.button index (0..4) to a CS2 mouse key token. */
export function mapMouseButtonToCS2Key(button: number): string | null {
  switch (button) {
    case 0:
      return 'mouse1'
    case 1:
      return 'mouse3'
    case 2:
      return 'mouse2'
    case 3:
      return 'mouse4'
    case 4:
      return 'mouse5'
    default:
      return null
  }
}

/** Maps a WheelEvent.deltaY to CS2 mwheelup / mwheeldown. */
export function mapWheelDeltaToCS2Key(deltaY: number): string | null {
  if (deltaY < 0) return 'mwheelup'
  if (deltaY > 0) return 'mwheeldown'
  return null
}

/**
 * Mirrors backend ValidateBindKey / ValidateBindAction rules to provide
 * immediate inline validation feedback before submitting.
 */
export function validateKeybindDraft(
  rawKey: string,
  rawAction: string,
  mode: Extract<ManagedKeybindMode, 'upsert' | 'unbind'> = 'upsert',
): string {
  const key = rawKey.trim()
  if (!key) return '请输入或录入按键'
  if (key.includes('//')) return '按键名不能包含 //'
  if (/[\s";\r\n\x00-\x1f\x7f]/.test(key)) {
    return '按键名不能包含空格、引号、分号或换行'
  }

  if (mode === 'upsert') {
    const action = rawAction.trim()
    if (!action) return '请填写要绑定的指令'
    if (action === '<unbound>') return '要解绑按键请直接点「解绑」'
    if (/["\r\n\x00-\x1f\x7f]/.test(action)) {
      return '绑定指令不能包含双引号或换行'
    }
  }
  return ''
}

export interface BindPreviewInput {
  mode: Extract<ManagedKeybindMode, 'upsert' | 'unbind'>
  key: string
  action: string
  previousKey?: string
  unbindPreviousKey?: boolean
  previousKeyIsManaged?: boolean
}

/** Builds the exact line(s) / notes describing what will change in the autoexec.cfg managed bind block. */
export function previewManagedBindLines(input: BindPreviewInput): string[] {
  const key = input.key.trim()
  const action = input.action.trim()
  const prev = (input.previousKey ?? '').trim()
  if (!key) return []

  const lines: string[] = []
  if (input.mode === 'upsert' && prev && !areBindKeysEquivalent(prev, key)) {
    if (input.unbindPreviousKey) {
      lines.push(`unbind "${prev}"`)
    } else if (input.previousKeyIsManaged) {
      lines.push(`// 同时移出原按键 "${prev}"`)
    }
  }
  if (input.mode === 'unbind') {
    lines.push(`unbind "${key}"`)
  } else if (action) {
    lines.push(`bind "${key}" "${action}"`)
  }
  return lines
}

export interface QuickActionPreset {
  label: string
  action: string
}

export const QUICK_KEYBIND_ACTIONS: QuickActionPreset[] = [
  { label: '跳跃', action: '+jump' },
  { label: '按键语音', action: '+voicerecord' },
  { label: '闪光弹', action: 'slot7' },
  { label: '烟雾弹', action: 'slot8' },
  { label: '燃烧弹', action: 'slot10' },
  { label: '左右手切换', action: 'switchhands' },
  { label: '雷达缩放切换', action: 'toggle cl_radar_scale 0.4 0.85' },
  { label: '穿墙飞行', action: 'noclip' },
]
