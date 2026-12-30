import type {
  AliasEntry,
  ConfigProfile,
  HandwrittenAliasConflict,
  ManagedScript,
  ScriptDiagnostic,
} from '../types'
import { findCommand } from './cfgCommands'

export const MAX_ALIAS_COMMAND_LINE_LEN = 240
const SCRIPT_ID_RE = /^[a-zA-Z_][a-zA-Z0-9_]{0,31}$/

/**
 * Exact mirror of Valve's August 19, 2024 24 restricted multi-input actions
 * (`cl_allow_multi_input_binds`) + legacy CS:GO aliases.
 */
export const VALVE_RESTRICTED_24_ACTIONS = new Set([
  'sprint', 'reload', 'attack', 'attack2', 'turnleft', 'turnright', 'turnup', 'turndown',
  'forward', 'back', 'left', 'right', 'moveup', 'movedown', 'klook', 'use',
  'jump', 'duck', 'strafe', 'zoom', 'yaw', 'pitch', 'forwardback', 'rightleft',
  'moveleft', 'moveright', 'speed',
])

const KNOWN_CHEAT_COMMANDS = new Set([
  'exec_async', 'cl_allow_multi_input_binds', 'reset_gameconvars', 'sv_cheats',
  'noclip', 'god', 'gods', 'buddha', 'impulse', 'thirdperson',
  'ent_fire', 'ent_create', 'r_drawothermodels', 'mat_wireframe', 'host_timescale',
])

interface CompiledAliasPair {
  name: string
  body: string
}

export interface ScriptValidationResult {
  diagnostics: ScriptDiagnostic[]
  errors: ScriptDiagnostic[]
  warnings: ScriptDiagnostic[]
  requiresOfflineAck: boolean
  previewLines: string[]
  entryAction: string
  generatedAliases: string[]
}

/** Splits semicolon-separated statements cleanly while respecting double quotes. */
export function splitScriptStatements(raw: string): string[] {
  const out: string[] = []
  let inQuote = false
  let start = 0
  for (let i = 0; i < raw.length; i++) {
    const ch = raw[i]
    if (ch === '"') {
      inQuote = !inQuote
    } else if (ch === ';' && !inQuote) {
      const seg = raw.slice(start, i).trim()
      if (seg) out.push(seg)
      start = i + 1
    }
  }
  const tail = raw.slice(start).trim()
  if (tail) out.push(tail)
  return out
}

function tokenizeSimple(stmt: string): string[] {
  const tokens: string[] = []
  let cur = ''
  let inQuote = false
  let hasToken = false
  for (let i = 0; i < stmt.length; i++) {
    const ch = stmt[i]
    if (ch === '"') {
      inQuote = !inQuote
      hasToken = true
      continue
    }
    if ((ch === ' ' || ch === '\t') && !inQuote) {
      if (hasToken) {
        tokens.push(cur)
        cur = ''
        hasToken = false
      }
      continue
    }
    cur += ch
    hasToken = true
  }
  if (hasToken) tokens.push(cur)
  return tokens
}

function validateCmdPiece(cmd: string): string | null {
  if (!cmd) return null
  if (cmd.includes('//')) return `指令 "${cmd}" 里不能写注释 //`
  if (/[\x00-\x1f\x7f\r\n"]/.test(cmd)) {
    return `指令 "${cmd}" 里不能有双引号或换行（CS2 不支持嵌套引号）`
  }
  return null
}

function normalizeCmdList(rawList: string[] | undefined): { cmds: string[]; error: string | null } {
  const cmds: string[] = []
  for (const item of rawList ?? []) {
    for (const piece of splitScriptStatements(item)) {
      const err = validateCmdPiece(piece)
      if (err) return { cmds: [], error: err }
      if (piece) cmds.push(piece)
    }
  }
  return { cmds, error: null }
}

function buildChunkedAliases(rootName: string, chunkPrefix: string, cmds: string[]): CompiledAliasPair[] {
  const joined = cmds.join('; ')
  if (joined.length <= MAX_ALIAS_COMMAND_LINE_LEN || cmds.length <= 1) {
    return [{ name: rootName, body: joined }]
  }
  const chunks: string[] = []
  let cur: string[] = []
  let curLen = 0
  for (const c of cmds) {
    const addLen = cur.length > 0 ? c.length + 2 : c.length
    if (cur.length > 0 && curLen + addLen > MAX_ALIAS_COMMAND_LINE_LEN) {
      chunks.push(cur.join('; '))
      cur = [c]
      curLen = c.length
    } else {
      cur.push(c)
      curLen += addLen
    }
  }
  if (cur.length > 0) chunks.push(cur.join('; '))
  if (chunks.length <= 1) return [{ name: rootName, body: joined }]

  const pairs: CompiledAliasPair[] = []
  const refs: string[] = []
  chunks.forEach((body, idx) => {
    const part = `${chunkPrefix}_p${idx + 1}`
    pairs.push({ name: part, body })
    refs.push(part)
  })
  pairs.push({ name: rootName, body: refs.join('; ') })
  return pairs
}

function compileDraftPairs(draft: ManagedScript): {
  pairs: CompiledAliasPair[]
  entryAction: string
  error: string | null
} {
  const id = (draft.id || '').trim()
  if (!id) return { pairs: [], entryAction: '', error: '请填写指令名' }
  if (!SCRIPT_ID_RE.test(id)) {
    return {
      pairs: [],
      entryAction: '',
      error: `指令名 "${id}" 只能用英文字母、数字和下划线，且要以字母或下划线开头（1~32 字）`,
    }
  }

  switch (draft.kind) {
    case 'macro': {
      const { cmds, error } = normalizeCmdList(draft.commands)
      if (error) return { pairs: [], entryAction: id, error }
      if (cmds.length === 0) return { pairs: [], entryAction: id, error: '至少要填 1 条指令' }
      return { pairs: buildChunkedAliases(id, id, cmds), entryAction: id, error: null }
    }
    case 'hold_release': {
      const p = normalizeCmdList(draft.press_commands)
      if (p.error) return { pairs: [], entryAction: `+${id}`, error: p.error }
      const r = normalizeCmdList(draft.release_commands)
      if (r.error) return { pairs: [], entryAction: `+${id}`, error: r.error }
      if (p.cmds.length === 0 || r.cmds.length === 0) {
        return {
          pairs: [],
          entryAction: `+${id}`,
          error: '按下和松开两边都至少要填 1 条指令',
        }
      }
      return {
        pairs: [
          ...buildChunkedAliases(`+${id}`, `${id}_on`, p.cmds),
          ...buildChunkedAliases(`-${id}`, `${id}_off`, r.cmds),
        ],
        entryAction: `+${id}`,
        error: null,
      }
    }
    case 'toggle': {
      const cvar = (draft.convar || '').trim()
      if (!cvar || /[\s;"]/.test(cvar) || cvar.includes('//')) {
        return { pairs: [], entryAction: id, error: '请填写正确的参数名' }
      }
      const vals = (draft.values ?? []).map((v) => v.trim()).filter(Boolean)
      for (const v of vals) {
        if (/[\s;"]/.test(v) || v.includes('//')) {
          return { pairs: [], entryAction: id, error: `取值 "${v}" 里有不能用的字符` }
        }
      }
      const effectiveVals = vals.length === 0 ? ['0', '1'] : vals
      if (effectiveVals.length < 2) {
        return { pairs: [], entryAction: id, error: '循环切换至少要 2 个值（不填则默认 0 和 1）' }
      }
      return {
        pairs: [{ name: id, body: `toggle ${cvar} ${effectiveVals.join(' ')}` }],
        entryAction: id,
        error: null,
      }
    }
    case 'incrementvar': {
      const cvar = (draft.convar || '').trim()
      if (!cvar || /[\s;"]/.test(cvar) || cvar.includes('//')) {
        return { pairs: [], entryAction: id, error: '请填写正确的参数名' }
      }
      const minV = Number(draft.min)
      const maxV = Number(draft.max)
      const deltaV = Number(draft.step)
      if (!draft.min?.trim() || !draft.max?.trim() || !draft.step?.trim() ||
          !Number.isFinite(minV) || !Number.isFinite(maxV) || !Number.isFinite(deltaV)) {
        return { pairs: [], entryAction: id, error: '最小值、最大值和每次增减量都必须是数字' }
      }
      if (minV > maxV) return { pairs: [], entryAction: id, error: '最小值不能大于最大值' }
      if (deltaV === 0) return { pairs: [], entryAction: id, error: '每次增减量不能为 0' }
      return {
        pairs: [{ name: id, body: `incrementvar ${cvar} ${draft.min.trim()} ${draft.max.trim()} ${draft.step.trim()}` }],
        entryAction: id,
        error: null,
      }
    }
    case 'multvar': {
      const cvar = (draft.convar || '').trim()
      if (!cvar || /[\s;"]/.test(cvar) || cvar.includes('//')) {
        return { pairs: [], entryAction: id, error: '请填写正确的参数名' }
      }
      const minV = Number(draft.min)
      const maxV = Number(draft.max)
      const factorV = Number(draft.step)
      if (!draft.min?.trim() || !draft.max?.trim() || !draft.step?.trim() ||
          !Number.isFinite(minV) || !Number.isFinite(maxV) || !Number.isFinite(factorV)) {
        return { pairs: [], entryAction: id, error: '最小值、最大值和倍率都必须是数字' }
      }
      if (minV <= 0 || minV >= maxV) {
        return { pairs: [], entryAction: id, error: '按倍率缩放需要满足 0 < 最小值 < 最大值' }
      }
      if (factorV <= 0 || Math.abs(factorV - 1) < 1e-9) {
        return { pairs: [], entryAction: id, error: '倍率必须大于 0 且不能等于 1' }
      }
      return {
        pairs: [{ name: id, body: `multvar ${cvar} ${draft.min.trim()} ${draft.max.trim()} ${draft.step.trim()}` }],
        entryAction: id,
        error: null,
      }
    }
    case 'state_machine': {
      const states = draft.states ?? []
      if (states.length < 2) return { pairs: [], entryAction: id, error: '多模式循环至少需要 2 个模式' }
      if (states.length > 16) return { pairs: [], entryAction: id, error: '多模式循环最多支持 16 个模式' }
      const normStates: { label: string; cmds: string[] }[] = []
      for (let i = 0; i < states.length; i++) {
        const res = normalizeCmdList(states[i].commands)
        if (res.error) return { pairs: [], entryAction: id, error: `模式 ${i + 1}：${res.error}` }
        if (res.cmds.length === 0) return { pairs: [], entryAction: id, error: `模式 ${i + 1} 至少需要 1 条指令` }
        normStates.push({ label: states[i].label?.trim() || `状态 ${i + 1}`, cmds: res.cmds })
      }
      const pairs: CompiledAliasPair[] = []
      normStates.forEach((st, i) => {
        const curAlias = `${id}_s${i + 1}`
        const nextAlias = `${id}_s${((i + 1) % normStates.length) + 1}`
        const redef = `alias ${id} ${nextAlias}`
        const full = [...st.cmds, redef].join('; ')
        if (full.length <= MAX_ALIAS_COMMAND_LINE_LEN) {
          pairs.push({ name: curAlias, body: full })
        } else {
          pairs.push(...buildChunkedAliases(`${curAlias}_body`, curAlias, st.cmds))
          pairs.push({ name: curAlias, body: `${curAlias}_body; ${redef}` })
        }
      })
      pairs.push({ name: id, body: `${id}_s1` })
      return { pairs, entryAction: id, error: null }
    }
    default:
      return { pairs: [], entryAction: id, error: `不支持的脚本类型: ${draft.kind}` }
  }
}

export function previewManagedScriptLines(draft: ManagedScript, bindKey = ''): string[] {
  const { pairs, entryAction, error } = compileDraftPairs(draft)
  if (error || pairs.length === 0) return []
  const lines = pairs.map((p) => `alias "${p.name}" "${p.body}"`)
  if (bindKey.trim() && entryAction) {
    lines.push(`// 同时写入下方改键区：`)
    lines.push(`bind "${bindKey.trim()}" "${entryAction}"`)
  }
  return lines
}

function expandActionTokens(
  action: string,
  aliasMap: Map<string, string>,
  depth = 0,
  visited = new Set<string>(),
): Set<string> {
  const cmds = new Set<string>()
  for (const stmt of splitScriptStatements(action)) {
    const toks = tokenizeSimple(stmt)
    if (toks.length === 0) continue
    const head = toks[0].trim().toLowerCase()
    if (!head) continue
    cmds.add(head)
    if (depth < 8 && !visited.has(head) && aliasMap.has(head)) {
      const nextVisited = new Set(visited)
      nextVisited.add(head)
      for (const sub of expandActionTokens(aliasMap.get(head)!, aliasMap, depth + 1, nextVisited)) {
        cmds.add(sub)
      }
    }
  }
  return cmds
}

function detectSyncCycle(pairs: CompiledAliasPair[], aliasMap: Map<string, string>): string[] | null {
  const color = new Map<string, number>() // 0=white, 1=gray, 2=black
  const stack: string[] = []
  let found: string[] | null = null

  const syncTargets = (body: string): string[] => {
    const out: string[] = []
    const seen = new Set<string>()
    for (const stmt of splitScriptStatements(body)) {
      const toks = tokenizeSimple(stmt)
      if (toks.length === 0) continue
      const head = toks[0].trim().toLowerCase()
      if (!head || head === 'alias' || head === 'bind' || head === 'unbind' || head === 'bindtoggle') continue
      if (aliasMap.has(head) && !seen.has(head)) {
        seen.add(head)
        out.push(head)
      }
    }
    return out
  }

  const dfs = (node: string): boolean => {
    color.set(node, 1)
    stack.push(node)
    const body = aliasMap.get(node)
    if (body) {
      for (const next of syncTargets(body)) {
        if (color.get(next) === 1) {
          const idx = stack.indexOf(next)
          found = [...stack.slice(Math.max(0, idx)), next]
          return true
        }
        if (!color.get(next) && dfs(next)) return true
      }
    }
    stack.pop()
    color.set(node, 2)
    return false
  }

  for (const p of pairs) {
    const key = p.name.toLowerCase()
    if (!color.get(key) && dfs(key)) return found
  }
  return null
}

function detectComplianceOnCommands(cmds: Set<string>): {
  socd: string[]
  multiInput: string[]
  cheats: string[]
} {
  const socd: string[] = []
  if (cmds.has('+forward') && (cmds.has('+back') || cmds.has('-back'))) socd.push('+forward', cmds.has('+back') ? '+back' : '-back')
  else if (cmds.has('+back') && cmds.has('-forward')) socd.push('+back', '-forward')
  if (cmds.has('+left') && (cmds.has('+right') || cmds.has('-right'))) socd.push('+left', cmds.has('+right') ? '+right' : '-right')
  else if (cmds.has('+right') && cmds.has('-left')) socd.push('+right', '-left')
  if (cmds.has('+moveleft') && (cmds.has('+moveright') || cmds.has('-moveright'))) socd.push('+moveleft', cmds.has('+moveright') ? '+moveright' : '-moveright')
  else if (cmds.has('+moveright') && cmds.has('-moveleft')) socd.push('+moveright', '-moveleft')

  const baseMap = new Map<string, string>()
  const cheats: string[] = []
  for (const cmd of cmds) {
    const base = cmd.startsWith('+') || cmd.startsWith('-') ? cmd.slice(1) : cmd
    if (VALVE_RESTRICTED_24_ACTIONS.has(base)) {
      const existing = baseMap.get(base)
      if (!existing || (cmd.startsWith('+') && !existing.startsWith('+'))) {
        baseMap.set(base, cmd)
      }
    }
    const dictHit = findCommand(cmd)
    if (KNOWN_CHEAT_COMMANDS.has(cmd) || dictHit?.cheats) {
      cheats.push(cmd)
    }
  }
  const multiInput = baseMap.size >= 2 ? Array.from(baseMap.values()).sort() : []
  return { socd, multiInput, cheats: Array.from(new Set(cheats)).sort() }
}

/**
 * Full client-side pre-validation mirroring Go `ValidateManagedScript` PLUS checking
 * the full 5,810-entry CS2 built-in command dictionary (`findCommand`).
 */
export function validateScriptDraft(
  draft: ManagedScript,
  options: {
    existingManaged?: ManagedScript[]
    previousId?: string
    handwrittenAliases?: HandwrittenAliasConflict[]
    profileAliases?: Record<string, AliasEntry>
    allowOfflineRestricted?: boolean
    bindKey?: string
  } = {},
): ScriptValidationResult {
  const diagnostics: ScriptDiagnostic[] = []
  const compiled = compileDraftPairs(draft)
  const generatedAliases = compiled.pairs.map((p) => p.name)
  const previewLines = compiled.error ? [] : previewManagedScriptLines(draft, options.bindKey || '')

  if (compiled.error) {
    diagnostics.push({ code: 'syntax_invalid', severity: 'error', message: compiled.error })
    return {
      diagnostics,
      errors: diagnostics,
      warnings: [],
      requiresOfflineAck: false,
      previewLines: [],
      entryAction: compiled.entryAction,
      generatedAliases: [],
    }
  }

  // Check against full 5,810-command CS2 dictionary
  for (const aliasName of generatedAliases) {
    const lower = aliasName.toLowerCase()
    const base = lower.replace(/^[+-]/, '')
    if (findCommand(lower) || (lower === draft.id.trim().toLowerCase() && findCommand(base))) {
      diagnostics.push({
        code: 'reserved_builtin',
        severity: 'error',
        field: 'id',
        message: `"${aliasName}" 是 CS2 内置指令，换个名字吧（建议用 cs2b_ 开头）`,
      })
    }
  }

  // Check duplicate managed script IDs / aliases
  const prevLower = (options.previousId || '').trim().toLowerCase()
  const genLowerSet = new Set(generatedAliases.map((a) => a.toLowerCase()))
  for (const other of options.existingManaged ?? []) {
    if (prevLower && other.id.toLowerCase() === prevLower) continue
    if (other.id.toLowerCase() === draft.id.trim().toLowerCase()) {
      diagnostics.push({
        code: 'duplicate_script_id',
        severity: 'error',
        field: 'id',
        message: `已经有同名脚本 "${other.id}"，请换个指令名或直接编辑原脚本`,
      })
    } else {
      for (const oa of other.generated_aliases ?? []) {
        if (genLowerSet.has(oa.toLowerCase())) {
          diagnostics.push({
            code: 'managed_alias_collision',
            severity: 'error',
            field: 'id',
            message: `指令 "${oa}" 和已有脚本 "${other.id}" 重名`,
          })
        }
      }
    }
  }

  // Build combined alias map for cycle & compliance checks
  const aliasMap = new Map<string, string>()
  for (const a of Object.values(options.profileAliases ?? {})) {
    aliasMap.set(a.name.toLowerCase(), a.body)
  }
  for (const h of options.handwrittenAliases ?? []) {
    aliasMap.set(h.alias_name.toLowerCase(), h.body)
  }
  for (const p of compiled.pairs) {
    aliasMap.set(p.name.toLowerCase(), p.body)
  }

  const cycle = detectSyncCycle(compiled.pairs, aliasMap)
  if (cycle) {
    diagnostics.push({
      code: 'sync_alias_cycle',
      severity: 'error',
      message: `脚本互相调用形成了死循环：${cycle.join(' → ')}`,
      details: cycle,
    })
  }

  // Handwritten alias conflicts
  for (const h of options.handwrittenAliases ?? []) {
    if (genLowerSet.has(h.alias_name.toLowerCase())) {
      diagnostics.push({
        code: 'handwritten_alias_conflict',
        severity: 'warning',
        field: 'id',
        message: `和手写别名重名（${h.source_file}:${h.line} 的 ${h.alias_name}，${h.overrides ? '会盖掉这个脚本' : '会被这个脚本覆盖'}）`,
      })
    }
  }

  // Valve 24-action / SOCD / sv_cheats compliance per independent key-event phase
  let requiresOfflineAck = false
  const checkScope = (label: string, actionStr: string) => {
    const cmds = expandActionTokens(actionStr, aliasMap)
    const { socd, multiInput, cheats } = detectComplianceOnCommands(cmds)
    const prefix = label ? `${label}：` : ''
    if (socd.length > 0) {
      requiresOfflineAck = true
      diagnostics.push({
        code: 'restricted_socd',
        severity: options.allowOfflineRestricted ? 'warning' : 'error',
        message: `${prefix}同时操作了相反方向的移动（${socd.join(' + ')}），官匹和 FACEIT 禁止急停宏，用了会被踢出对局。`,
        details: socd,
      })
    }
    if (multiInput.length > 0) {
      requiresOfflineAck = true
      diagnostics.push({
        code: 'restricted_multi_input',
        severity: options.allowOfflineRestricted ? 'warning' : 'error',
        message: `${prefix}同时执行了多个受限动作（${multiInput.join(' + ')}），官匹会直接忽略，只有本地跑图开启 sv_cheats 1 才能用。`,
        details: multiInput,
      })
    }
    if (cheats.length > 0) {
      diagnostics.push({
        code: 'cheat_command',
        severity: 'warning',
        message: `${prefix}${cheats.join('、')} 需要开启 sv_cheats 1，在官匹里不会生效。`,
        details: cheats,
      })
    }
  }

  if (draft.kind === 'macro') {
    checkScope('', (draft.commands ?? []).join('; '))
  } else if (draft.kind === 'hold_release') {
    checkScope('按下时', (draft.press_commands ?? []).join('; '))
    checkScope('松开时', (draft.release_commands ?? []).join('; '))
  } else if (draft.kind === 'state_machine') {
    for (const st of draft.states ?? []) {
      checkScope(`模式「${st.label || '未命名'}」`, (st.commands ?? []).join('; '))
    }
  } else if (draft.convar) {
    checkScope('', draft.convar)
  }

  return {
    diagnostics,
    errors: diagnostics.filter((d) => d.severity === 'error'),
    warnings: diagnostics.filter((d) => d.severity === 'warning'),
    requiresOfflineAck,
    previewLines,
    entryAction: compiled.entryAction,
    generatedAliases,
  }
}

/**
 * Checks whether a bind action string mixes a paired `+alias` with additional `;` statements,
 * which prevents CS2 from automatically firing `-alias` on key release.
 */
export function detectCompoundHoldAliasWarning(
  action: string,
  aliases: Record<string, AliasEntry> = {},
  managedScripts: ManagedScript[] = [],
): string {
  const stmts = splitScriptStatements(action)
  if (stmts.length <= 1) return ''
  const holdSet = new Set<string>()
  for (const s of managedScripts) {
    if (s.kind === 'hold_release' && s.entry_action.startsWith('+')) {
      holdSet.add(s.entry_action.toLowerCase())
    }
  }
  const aliasLower = new Set(Object.keys(aliases).map((k) => k.toLowerCase()))
  for (const k of aliasLower) {
    if (k.startsWith('+') && k.length > 1 && aliasLower.has(`-${k.slice(1)}`)) {
      holdSet.add(k)
    }
  }
  for (const st of stmts) {
    const toks = tokenizeSimple(st)
    if (toks.length === 0) continue
    const head = toks[0].trim().toLowerCase()
    if (holdSet.has(head)) {
      return `把 ${toks[0]} 和别的指令写在一起时，松开按键不会自动执行 "-${head.slice(1)}"，容易卡在按下状态；请单独绑定 "${toks[0]}"。`
    }
  }
  return ''
}

// =========================================================================
// Interactive Dry-Run Step Simulator
// =========================================================================

export interface SimulationStepRecord {
  stepNumber: number
  eventLabel: string
  executedCommands: string[]
  changes: { convar: string; before: string; after: string }[]
}

export interface ScriptSimulationState {
  pressCount: number
  held: boolean
  stateIndex: number
  convars: Record<string, string>
  history: SimulationStepRecord[]
}

function cleanNum(v: number): string {
  const rounded = Math.round(v * 1e6) / 1e6
  return rounded === 0 ? '0' : String(rounded)
}

function resolveInitialConvar(name: string, profile: ConfigProfile | null): string {
  const lower = name.toLowerCase()
  const fromProfile = profile?.convars?.[lower]?.value?.trim()
  if (fromProfile !== undefined && fromProfile !== '') return fromProfile
  const dict = findCommand(lower)
  if (dict?.def) return dict.def
  return '0'
}

export function createScriptSimulation(
  draft: ManagedScript,
  profile: ConfigProfile | null,
): ScriptSimulationState {
  const convars: Record<string, string> = {}
  const register = (cvar: string) => {
    const k = cvar.trim().toLowerCase()
    if (k && !(k in convars)) {
      convars[k] = resolveInitialConvar(k, profile)
    }
  }

  if (draft.convar?.trim()) {
    register(draft.convar)
  }
  const allCmds = [
    ...(draft.commands ?? []),
    ...(draft.press_commands ?? []),
    ...(draft.release_commands ?? []),
    ...(draft.states ?? []).flatMap((s) => s.commands ?? []),
  ]
  for (const raw of allCmds) {
    for (const stmt of splitScriptStatements(raw)) {
      const toks = tokenizeSimple(stmt)
      if (toks.length >= 2) {
        const head = toks[0].toLowerCase()
        if (head === 'toggle' || head === 'incrementvar' || head === 'multvar') {
          register(toks[1])
        } else if (findCommand(head)?.kind === 'cvar') {
          register(head)
        }
      }
    }
  }

  return {
    pressCount: 0,
    held: false,
    stateIndex: 0,
    convars,
    history: [],
  }
}

function applyCommandListToSim(
  cmds: string[],
  convars: Record<string, string>,
): { convar: string; before: string; after: string }[] {
  const changes: { convar: string; before: string; after: string }[] = []
  for (const raw of cmds) {
    for (const stmt of splitScriptStatements(raw)) {
      const toks = tokenizeSimple(stmt)
      if (toks.length < 2) continue
      const head = toks[0].toLowerCase()
      if (head === 'toggle') {
        const cvar = toks[1].toLowerCase()
        const vals = toks.length > 2 ? toks.slice(2) : ['0', '1']
        const before = convars[cvar] ?? '0'
        const idx = vals.findIndex((v) => v === before || (Number.isFinite(Number(v)) && Number(v) === Number(before)))
        const after = vals[(idx + 1) % vals.length]
        convars[cvar] = after
        changes.push({ convar: cvar, before, after })
      } else if (head === 'incrementvar' && toks.length >= 5) {
        const cvar = toks[1].toLowerCase()
        const minV = Number(toks[2])
        const maxV = Number(toks[3])
        const delta = Number(toks[4])
        const before = convars[cvar] ?? toks[2]
        const cur = Number(before)
        if (Number.isFinite(minV) && Number.isFinite(maxV) && Number.isFinite(delta) && delta !== 0) {
          let next = Number.isFinite(cur) ? cur + delta : minV
          if (delta > 0 && next > maxV + 1e-9) next = minV
          if (delta < 0 && next < minV - 1e-9) next = maxV
          const after = cleanNum(next)
          convars[cvar] = after
          changes.push({ convar: cvar, before, after })
        }
      } else if (head === 'multvar' && toks.length >= 5) {
        const cvar = toks[1].toLowerCase()
        const minV = Number(toks[2])
        const maxV = Number(toks[3])
        const factor = Number(toks[4])
        const before = convars[cvar] ?? toks[2]
        const cur = Number(before)
        if (Number.isFinite(minV) && Number.isFinite(maxV) && Number.isFinite(factor) && factor > 0 && minV > 0) {
          let next = Number.isFinite(cur) && cur > 0 ? cur * factor : minV
          if (factor > 1 && next > maxV + 1e-9) next = minV
          if (factor < 1 && next < minV - 1e-9) next = maxV
          const after = cleanNum(next)
          convars[cvar] = after
          changes.push({ convar: cvar, before, after })
        }
      } else if (findCommand(head)?.kind === 'cvar' || head in convars) {
        const before = convars[head] ?? '(未设)'
        const after = toks.slice(1).join(' ')
        convars[head] = after
        changes.push({ convar: head, before, after })
      }
    }
  }
  return changes
}

export function stepScriptSimulation(
  state: ScriptSimulationState,
  draft: ManagedScript,
  event: 'press' | 'hold' | 'release' = 'press',
): ScriptSimulationState {
  const nextConvars = { ...state.convars }
  const nextCount = state.pressCount + 1
  let nextHeld = state.held
  let nextStateIdx = state.stateIndex
  let eventLabel = `第 ${nextCount} 次按下`
  let executedCommands: string[] = []

  if (draft.kind === 'macro') {
    executedCommands = [...(draft.commands ?? [])].filter((c) => c.trim())
  } else if (draft.kind === 'hold_release') {
    if (event === 'release') {
      nextHeld = false
      eventLabel = `松开按键 (-${draft.id || 'script'})`
      executedCommands = [...(draft.release_commands ?? [])].filter((c) => c.trim())
    } else {
      nextHeld = true
      eventLabel = `按住按键 (+${draft.id || 'script'})`
      executedCommands = [...(draft.press_commands ?? [])].filter((c) => c.trim())
    }
  } else if (draft.kind === 'toggle' && draft.convar?.trim()) {
    const vals = (draft.values ?? []).map((v) => v.trim()).filter(Boolean)
    const eff = vals.length >= 2 ? vals : ['0', '1']
    executedCommands = [`toggle ${draft.convar.trim()} ${eff.join(' ')}`]
  } else if (draft.kind === 'incrementvar' && draft.convar?.trim()) {
    executedCommands = [`incrementvar ${draft.convar.trim()} ${draft.min || '0'} ${draft.max || '1'} ${draft.step || '0.1'}`]
  } else if (draft.kind === 'multvar' && draft.convar?.trim()) {
    executedCommands = [`multvar ${draft.convar.trim()} ${draft.min || '0.5'} ${draft.max || '2'} ${draft.step || '2'}`]
  } else if (draft.kind === 'state_machine' && (draft.states?.length ?? 0) >= 2) {
    const states = draft.states!
    const curIdx = state.stateIndex % states.length
    const curState = states[curIdx]
    nextStateIdx = (curIdx + 1) % states.length
    eventLabel = `第 ${nextCount} 次按下 → ${curState.label || `模式 ${curIdx + 1}`}`
    executedCommands = [...(curState.commands ?? [])].filter((c) => c.trim())
  }

  const changes = applyCommandListToSim(executedCommands, nextConvars)
  const record: SimulationStepRecord = {
    stepNumber: nextCount,
    eventLabel,
    executedCommands,
    changes,
  }
  return {
    pressCount: nextCount,
    held: nextHeld,
    stateIndex: nextStateIdx,
    convars: nextConvars,
    history: [record, ...state.history].slice(0, 6),
  }
}
