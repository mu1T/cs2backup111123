import type { AliasEntry, ManagedScript } from '../types'
import {
  CFG_COMMANDS,
  boolHintOf,
  findCommand,
  matchCommands,
  searchCommands,
  type CfgCommand,
} from './cfgCommands'
import { scoreFuzzyItem } from './commandFuzzySearch'

export type ActionSuggestionSource = 'script' | 'alias' | 'competitive' | 'template' | 'command' | 'value'

export interface ActionSuggestion {
  /** Unique key for list rendering */
  id: string
  /** Text inserted for the active token or entire segment */
  insertText: string
  /** Primary display label (usually command/action syntax) */
  label: string
  /** Concise Chinese explanation */
  desc: string
  /** Source category tag */
  source: ActionSuggestionSource
  /** Category label (e.g., 竞技动作 / 自定义别名 / 雷达与HUD) */
  category: string
  /** True when the command requires sv_cheats 1 */
  cheats?: boolean
  /** True when this item is a ConVar (supports quick `toggle <cvar> 0 1` action) */
  isConvar?: boolean
  /** Default value hint for ConVars */
  def?: string
}

interface CuratedActionItem {
  action: string
  desc: string
  category: string
  cheats?: boolean
  source?: ActionSuggestionSource
}

/** High-frequency competitive CS2 bind actions & common logic templates (not in raw cvar table). */
export const CURATED_BIND_ACTIONS: CuratedActionItem[] = [
  // Movement
  { action: '+forward', desc: '向前移动', category: '移动' },
  { action: '+back', desc: '向后移动', category: '移动' },
  { action: '+left', desc: '向左移动', category: '移动' },
  { action: '+right', desc: '向右移动', category: '移动' },
  { action: '+jump', desc: '跳跃', category: '移动' },
  { action: '+duck', desc: '下蹲', category: '移动' },
  { action: '+sprint', desc: '静步 / 慢走', category: '移动' },
  // Combat
  { action: '+attack', desc: '开火', category: '战斗' },
  { action: '+attack2', desc: '开镜 / 拆装消音器', category: '战斗' },
  { action: '+reload', desc: '换弹', category: '战斗' },
  { action: '+use', desc: '互动 / 拆包 / 开门', category: '战斗' },
  // Weapons
  { action: 'slot1', desc: '切出主武器', category: '武器' },
  { action: 'slot2', desc: '切出手枪', category: '武器' },
  { action: 'slot3', desc: '切出匕首', category: '武器' },
  { action: 'slot4', desc: '循环切换投掷物', category: '投掷物' },
  { action: 'slot5', desc: '切出 C4 炸弹', category: '武器' },
  { action: 'slot6', desc: '切出高爆手雷 (HE)', category: '投掷物' },
  { action: 'slot7', desc: '切出闪光弹', category: '投掷物' },
  { action: 'slot8', desc: '切出烟雾弹', category: '投掷物' },
  { action: 'slot9', desc: '切出诱饵弹', category: '投掷物' },
  { action: 'slot10', desc: '切出燃烧弹 / 燃烧瓶', category: '投掷物' },
  { action: 'slot11', desc: '切出电击枪 (Zeus)', category: '武器' },
  { action: 'lastinv', desc: '切回上次武器 (Q 切)', category: '武器' },
  { action: 'drop', desc: '丢弃当前武器', category: '武器' },
  { action: '+lookatweapon', desc: '检视武器', category: '武器' },
  { action: 'switchhands', desc: '切换左右手持枪', category: '武器' },
  // Communication & UI
  { action: '+voicerecord', desc: '按住说话 / 开麦', category: '交流' },
  { action: 'player_ping', desc: '标记地点 (Ping)', category: '交流' },
  { action: 'messagemode', desc: '全局文字聊天', category: '交流' },
  { action: 'messagemode2', desc: '队内文字聊天', category: '交流' },
  { action: 'clutch_mode_toggle', desc: '残局静音开关', category: '交流' },
  { action: '+showscores', desc: '查看计分板', category: '界面' },
  { action: '+cl_show_team_equipment', desc: '显示队友装备', category: '界面' },
  { action: 'buymenu', desc: '打开购买菜单', category: '界面' },
  { action: 'rebuy', desc: '重新购买上回合装备', category: '界面' },
  { action: 'sellbackall', desc: '退回本回合已购装备', category: '界面' },
  { action: 'toggleconsole', desc: '打开 / 关闭控制台', category: '界面' },
  // Practice (sv_cheats)
  { action: 'noclip', desc: '穿墙飞行（跑图练习）', category: '跑图练习', cheats: true },
  { action: 'sv_rethrow_last_grenade', desc: '重扔上一颗投掷物（跑图练习）', category: '跑图练习', cheats: true },
  // Logic Templates
  {
    action: 'toggle cl_radar_scale 0.4 0.85',
    desc: '一键循环切换雷达缩放（0.4 ↔ 0.85）',
    category: '切换模板',
    source: 'template',
  },
  {
    action: 'toggle voice_modenable 0 1',
    desc: '一键开关队内语音静音（0 ↔ 1）',
    category: '切换模板',
    source: 'template',
  },
  {
    action: 'toggle cl_radar_always_centered 0 1',
    desc: '一键切换雷达居中模式',
    category: '切换模板',
    source: 'template',
  },
  {
    action: 'incrementvar volume 0.1 0.8 0.1',
    desc: '逐档调节主音量（0.1 ~ 0.8，每次 +0.1）',
    category: '切换模板',
    source: 'template',
  },
  {
    action: 'toggle ',
    desc: '循环切换参数：toggle <参数> <值1> <值2>',
    category: '切换模板',
    source: 'template',
  },
  {
    action: 'incrementvar ',
    desc: '逐档增减：incrementvar <参数> <最小> <最大> <每次增减>',
    category: '切换模板',
    source: 'template',
  },
]

const BUY_TARGETS: { item: string; desc: string }[] = [
  { item: 'ak47', desc: '快捷购买 AK-47 / M4' },
  { item: 'm4a1_silencer', desc: '快捷购买 M4A1-S' },
  { item: 'awp', desc: '快捷购买 AWP' },
  { item: 'deagle', desc: '快捷购买沙漠之鹰' },
  { item: 'vesthelm', desc: '快捷购买全甲（头盔 + 防弹衣）' },
  { item: 'vest', desc: '快捷购买半甲（防弹衣）' },
  { item: 'defuser', desc: '快捷购买拆弹器' },
  { item: 'flashbang', desc: '快捷购买闪光弹' },
  { item: 'smokegrenade', desc: '快捷购买烟雾弹' },
  { item: 'hegrenade', desc: '快捷购买高爆手雷' },
  { item: 'molotov', desc: '快捷购买燃烧瓶 / 燃烧弹' },
]

function toCommandSuggestion(cmd: CfgCommand): ActionSuggestion {
  return {
    id: `cmd:${cmd.name}`,
    insertText: cmd.kind === 'cvar' ? `${cmd.name} ` : cmd.name,
    label: cmd.name,
    desc: cmd.desc || cmd.category,
    source: 'command',
    category: cmd.category,
    cheats: cmd.cheats,
    isConvar: cmd.kind === 'cvar',
    def: cmd.def,
  }
}

function toCuratedSuggestion(item: CuratedActionItem): ActionSuggestion {
  return {
    id: `${item.source ?? 'competitive'}:${item.action}`,
    insertText: item.action,
    label: item.action.trim(),
    desc: item.desc,
    source: item.source ?? 'competitive',
    category: item.category,
    cheats: item.cheats,
    isConvar: false,
  }
}

function toAliasSuggestion(alias: AliasEntry): ActionSuggestion {
  return {
    id: `alias:${alias.name}`,
    insertText: alias.name,
    label: alias.name,
    desc: alias.body ? `自定义别名 → ${alias.body}` : '自定义别名',
    source: 'alias',
    category: '自定义别名',
    isConvar: false,
  }
}

export interface ActiveSegmentContext {
  /** Text before the current `;` segment (including `; ` if present) */
  beforeSegment: string
  /** Current trailing segment being edited */
  segment: string
  /** Leading whitespace inside current segment */
  leadingSpace: string
  /** Trimmed segment text */
  trimmed: string
}

/** Splits an action string at the last `;` so completion only replaces the trailing command segment. */
export function extractActiveActionSegment(input: string): ActiveSegmentContext {
  const lastSemi = input.lastIndexOf(';')
  const beforeSegment = lastSemi >= 0 ? input.slice(0, lastSemi + 1) : ''
  const rawSegment = lastSemi >= 0 ? input.slice(lastSemi + 1) : input
  const leadingMatch = rawSegment.match(/^\s*/)
  const leadingSpace = leadingMatch ? leadingMatch[0] : ''
  return {
    beforeSegment,
    segment: rawSegment,
    leadingSpace,
    trimmed: rawSegment.trimStart(),
  }
}

/** Suppresses redundant single-item dropdowns when the user has already typed the exact completion text. */
function finalizeCompletions(
  items: ActionSuggestion[],
  rawSegment: string,
  limit: number,
): ActionSuggestion[] {
  const sliced = items.slice(0, limit)
  if (
    sliced.length === 1 &&
    sliced[0].insertText.toLowerCase() === rawSegment.toLowerCase()
  ) {
    return []
  }
  return sliced
}

/**
 * Context-aware inline autocomplete for the `绑定动作 / 指令` input box.
 * Supports:
 * - User custom aliases (`profile.aliases`)
 * - Competitive actions (`+jump`, `slot7`, `switchhands`, ...)
 * - `toggle <cvar>` & `incrementvar <cvar>` second-token ConVar completion
 * - `buy <item>` item completion
 * - ConVar value hints (`cl_crosshairstyle `, boolean `0`/`1`)
 * - Full CS2 dictionary prefix + space-as-underscore + Chinese keyword matching
 */
function toManagedScriptSuggestion(script: ManagedScript): ActionSuggestion {
  const kindLabel: Record<string, string> = {
    macro: '快捷宏',
    hold_release: '按住/松开',
    toggle: '循环切换',
    incrementvar: '逐档增减',
    multvar: '按倍率缩放',
    state_machine: '多模式循环',
  }
  const tag = kindLabel[script.kind] || '自定义脚本'
  return {
    id: `script:${script.id}`,
    insertText: script.entry_action || script.id,
    label: script.entry_action || script.id,
    desc: `${script.title || script.id}（${tag}）`,
    source: 'script',
    category: '自定义脚本',
  }
}

export function getActionCompletions(
  input: string,
  aliases: Record<string, AliasEntry> = {},
  limit = 12,
  managedScripts: ManagedScript[] = [],
): ActionSuggestion[] {
  const ctx = extractActiveActionSegment(input)
  const raw = ctx.trimmed
  if (!raw) return []

  const hasTrailingSpace = /\s$/.test(raw)
  const parts = raw.trim().split(/\s+/).filter(Boolean)
  if (parts.length === 0) return []

  const head = parts[0].toLowerCase()

  // Context 1: `toggle <cvar>`, `incrementvar <cvar>`, or `multvar <cvar>` -> suggest ConVars for the 2nd token
  if ((head === 'toggle' || head === 'incrementvar' || head === 'multvar') && (parts.length === 1 && hasTrailingSpace || parts.length === 2 && !hasTrailingSpace)) {
    const cvarQuery = parts.length === 2 ? parts[1] : ''
    const cvarMatches = cvarQuery
      ? matchCommands(cvarQuery).filter((c) => c.kind === 'cvar')
      : CFG_COMMANDS.filter((c) => c.kind === 'cvar' && (c.name.startsWith('cl_radar') || c.name.startsWith('volume') || c.name.startsWith('voice_') || c.name.startsWith('cl_crosshair')))
    const fallback = cvarMatches.length > 0 || !cvarQuery
      ? cvarMatches
      : searchCommands(cvarQuery, limit * 3).filter((c) => c.kind === 'cvar')
    return finalizeCompletions(
      fallback.slice(0, limit).map((cmd) => ({
        id: `arg-cvar:${cmd.name}`,
        insertText:
          head === 'toggle'
            ? `toggle ${cmd.name} 0 1`
            : head === 'multvar'
              ? `multvar ${cmd.name} 0.5 2 2`
              : `incrementvar ${cmd.name} 0 1 0.1`,
        label: `${head} ${cmd.name}`,
        desc: cmd.desc || cmd.category,
        source: 'command',
        category: cmd.category,
        cheats: cmd.cheats,
        isConvar: true,
        def: cmd.def,
      })),
      raw,
      limit,
    )
  }

  // Context 2: `buy <item>` -> suggest weapon / gear targets (supports Chinese aliases like 全甲 / 沙鹰 / 钳子)
  if (head === 'buy' && (parts.length === 1 && hasTrailingSpace || parts.length === 2 && !hasTrailingSpace)) {
    const itemQ = parts.length === 2 ? parts[1] : ''
    let matchedBuy = BUY_TARGETS
    if (itemQ) {
      const pass1 = BUY_TARGETS
        .map((b) => ({
          b,
          score: scoreFuzzyItem(itemQ, {
            primary: b.item,
            secondary: b.desc,
            commandHints: [b.item],
            allowFuzzyFallback: false,
          }),
        }))
        .filter((x) => x.score > 0)
        .sort((a, b) => b.score - a.score)
        .map((x) => x.b)
      matchedBuy = pass1.length > 0
        ? pass1
        : BUY_TARGETS
            .map((b) => ({
              b,
              score: scoreFuzzyItem(itemQ, {
                primary: b.item,
                secondary: b.desc,
                commandHints: [b.item],
                allowFuzzyFallback: true,
              }),
            }))
            .filter((x) => x.score > 0)
            .sort((a, b) => b.score - a.score)
            .map((x) => x.b)
    }
    return finalizeCompletions(
      matchedBuy
        .slice(0, limit)
        .map((b) => ({
          id: `buy:${b.item}`,
          insertText: `buy ${b.item}`,
          label: `buy ${b.item}`,
          desc: b.desc,
          source: 'competitive',
          category: '快捷购买',
        })),
      raw,
      limit,
    )
  }

  // Context 3: `<convar> <val>` -> value hints for known ConVar
  if (parts.length === 1 && hasTrailingSpace || parts.length === 2 && !hasTrailingSpace) {
    const knownCmd = findCommand(head)
    if (knownCmd && knownCmd.kind === 'cvar') {
      const valPrefix = parts.length === 2 ? parts[1].toLowerCase() : ''
      const candidates = knownCmd.values ?? boolHintOf(knownCmd) ?? (knownCmd.def ? [knownCmd.def] : [])
      if (candidates.length > 0) {
        return finalizeCompletions(
          candidates
            .filter((v) => !valPrefix || v.toLowerCase().startsWith(valPrefix))
            .slice(0, limit)
            .map((v) => ({
              id: `val:${knownCmd.name}:${v}`,
              insertText: `${knownCmd.name} ${v}`,
              label: `${knownCmd.name} ${v}`,
              desc:
                knownCmd.def === v
                  ? `${knownCmd.desc || knownCmd.name}（默认值）`
                  : (knownCmd.desc || knownCmd.category),
              source: 'value',
              category: '推荐取值',
              cheats: knownCmd.cheats,
            })),
          raw,
          limit,
        )
      }
    }
  }

  // Context 4: Completing the command/action itself (supports synonyms, pinyin, subsequence & typo tolerance)
  if (parts.length > 1 && !/^[a-zA-Z0-9_+\-\s]+$/.test(raw)) {
    return finalizeCompletions(searchActionCatalog(raw, aliases, 'all', limit, managedScripts), raw, limit)
  }

  const seen = new Set<string>()
  const results: ActionSuggestion[] = []

  const pushUnique = (item: ActionSuggestion) => {
    const key = item.label.toLowerCase()
    if (seen.has(key)) return
    seen.add(key)
    results.push(item)
  }

  // Pass 1 (strict direct / synonym / pinyin / Chinese subsequence — avoids edit-distance noise on exact commands like `slot10`)
  const collectMatches = (allowFuzzyFallback: boolean) => {
    // 0. Managed custom scripts pinned first (ranked by fuzzy relevance)
    const matchedScripts = managedScripts
      .map((script) => ({
        script,
        score: scoreFuzzyItem(raw, {
          primary: script.entry_action || script.id,
          secondary: script.title,
          extra: `${script.id} ${script.kind} ${(script.commands ?? []).join(' ')} ${script.convar ?? ''}`,
          commandHints: [script.entry_action, script.convar, ...(script.commands ?? [])],
          allowFuzzyFallback,
        }),
      }))
      .filter((x) => x.score > 0)
      .sort((a, b) => b.score - a.score)
    for (const { script } of matchedScripts) {
      pushUnique(toManagedScriptSuggestion(script))
    }

    // 1. User custom aliases next
    const matchedAliases = Object.values(aliases)
      .map((alias) => ({
        alias,
        score: scoreFuzzyItem(raw, {
          primary: alias.name,
          secondary: alias.body,
          commandHints: [alias.name, alias.body],
          allowFuzzyFallback,
        }),
      }))
      .filter((x) => x.score > 0)
      .sort((a, b) => b.score - a.score)
    for (const { alias } of matchedAliases) {
      pushUnique(toAliasSuggestion(alias))
    }

    // 2. Curated competitive actions & templates (ranked by fuzzy score so exact/synonym tops list)
    const matchedCurated = CURATED_BIND_ACTIONS
      .map((item) => ({
        item,
        score: scoreFuzzyItem(raw, {
          primary: item.action,
          secondary: item.desc,
          extra: item.category,
          commandHints: [item.action],
          allowFuzzyFallback,
        }),
      }))
      .filter((x) => x.score > 0)
      .sort((a, b) => b.score - a.score)
    for (const { item } of matchedCurated) {
      pushUnique(toCuratedSuggestion(item))
    }
  }

  collectMatches(false)

  // 3. Prefix matches in full CS2 dictionary (space-as-underscore)
  for (const cmd of matchCommands(raw)) {
    if (results.length >= limit) break
    pushUnique(toCommandSuggestion(cmd))
  }

  // Pass 2 fallback for scripts / aliases / curated actions only when Pass 1 produced zero hits
  if (results.length === 0) {
    collectMatches(true)
  }

  // 4. Full fuzzy CS2 dictionary search (synonyms, pinyin, subsequence, typo fallback)
  if (results.length < limit) {
    for (const cmd of searchCommands(raw, limit)) {
      if (results.length >= limit) break
      pushUnique(toCommandSuggestion(cmd))
    }
  }

  return finalizeCompletions(results, raw, limit)
}

/** Applies a chosen autocomplete suggestion onto the current action string, preserving prior `;` segments. */
export function applyActionCompletion(currentInput: string, suggestion: ActionSuggestion): string {
  const ctx = extractActiveActionSegment(currentInput)
  const prefix = ctx.beforeSegment
    ? `${ctx.beforeSegment}${ctx.leadingSpace || ' '}`
    : ''
  return `${prefix}${suggestion.insertText}`
}

/** Appends a command cleanly after `; ` for compound bindings. */
export function appendActionCommand(currentInput: string, commandText: string): string {
  const existing = currentInput.trim().replace(/;+\s*$/, '')
  const next = commandText.trim()
  if (!existing) return next
  if (!next) return existing
  return `${existing}; ${next}`
}

export type ActionCatalogScope = 'all' | 'competitive' | 'alias' | 'template' | 'command'

/**
 * Full searchable command catalog for the drawer's Command Browser panel.
 * Supports Chinese descriptions, multi-keyword AND search, and scope filtering.
 */
export function searchActionCatalog(
  query: string,
  aliases: Record<string, AliasEntry> = {},
  scope: ActionCatalogScope = 'all',
  limit = 40,
  managedScripts: ManagedScript[] = [],
): ActionSuggestion[] {
  const q = query.trim()
  const seen = new Set<string>()
  const out: ActionSuggestion[] = []
  const push = (item: ActionSuggestion) => {
    const key = item.label.toLowerCase()
    if (seen.has(key)) return
    seen.add(key)
    out.push(item)
  }

  if (scope === 'all' || scope === 'alias') {
    const scripts = q
      ? managedScripts
          .map((script) => ({
            script,
            score: scoreFuzzyItem(q, {
              primary: script.entry_action || script.id,
              secondary: script.title,
              extra: `${script.id} ${script.kind} script 脚本 alias 别名 ${(script.commands ?? []).join(' ')} ${script.convar ?? ''}`,
              commandHints: [script.entry_action, script.convar, ...(script.commands ?? [])],
            }),
          }))
          .filter((x) => x.score > 0)
          .sort((a, b) => b.score - a.score)
          .map((x) => x.script)
      : managedScripts
    for (const script of scripts) {
      push(toManagedScriptSuggestion(script))
    }

    const aliasList = q
      ? Object.values(aliases)
          .map((alias) => ({
            alias,
            score: scoreFuzzyItem(q, {
              primary: alias.name,
              secondary: alias.body,
              extra: 'alias 别名',
              commandHints: [alias.name, alias.body],
            }),
          }))
          .filter((x) => x.score > 0)
          .sort((a, b) => b.score - a.score)
          .map((x) => x.alias)
      : Object.values(aliases)
    for (const alias of aliasList) {
      push(toAliasSuggestion(alias))
    }
  }

  if (scope === 'all' || scope === 'competitive') {
    const compRaw = CURATED_BIND_ACTIONS.filter((item) => (item.source ?? 'competitive') === 'competitive')
    const compList = q
      ? compRaw
          .map((item) => ({
            item,
            score: scoreFuzzyItem(q, {
              primary: item.action,
              secondary: item.desc,
              extra: item.category,
              commandHints: [item.action],
            }),
          }))
          .filter((x) => x.score > 0)
          .sort((a, b) => b.score - a.score)
          .map((x) => x.item)
      : compRaw
    for (const item of compList) {
      push(toCuratedSuggestion(item))
    }
  }

  if (scope === 'all' || scope === 'template') {
    const tplRaw = CURATED_BIND_ACTIONS.filter((item) => item.source === 'template')
    const tplList = q
      ? tplRaw
          .map((item) => ({
            item,
            score: scoreFuzzyItem(q, {
              primary: item.action,
              secondary: item.desc,
              extra: item.category,
              commandHints: [item.action],
            }),
          }))
          .filter((x) => x.score > 0)
          .sort((a, b) => b.score - a.score)
          .map((x) => x.item)
      : tplRaw
    for (const item of tplList) {
      push(toCuratedSuggestion(item))
    }
  }

  if (scope === 'all' || scope === 'command') {
    const dictMatches = q
      ? searchCommands(q, limit)
      : CFG_COMMANDS.slice(0, Math.max(0, limit - out.length))
    for (const cmd of dictMatches) {
      if (out.length >= limit) break
      push(toCommandSuggestion(cmd))
    }
  }

  return out.slice(0, limit)
}
