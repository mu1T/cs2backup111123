/**
 * 零依赖、两阶段 CS2 指令模糊检索引擎。
 *
 * 覆盖 5,810+ 条全量指令以及配置总览、按键绑定、自定义脚本与对比面板搜索：
 * - Pass 1（高速语义与精确召回，单次 < 2ms）：
 *   1. 精确名 / 前缀 / 词元（`_` 切词）/ 空格当下划线 / 人工口语标签 / 说明 / 类别；
 *   2. 双向 CS2 中英概念同义词扩展（含无空格中文复合词贪心切分，如 `雷达缩放` → `雷达` + `缩放`）；
 *   3. 零依赖精简拼音表（低优先级，绝不抢占真实英文前缀）；
 *   4. 紧凑中文子序列匹配（如 `雷缩放` 命中 `雷达缩放`）；
 *   5. 修正相关性排序（说明 240 > 类别 90，高频先验加权，调试/无说明降权）。
 * - Pass 2（低召回兜底，只在 Pass 1 无结果或极少非前缀结果时触发）：
 *   1. 词首缩略词（如 `crs` → `cl_radar_scale`）；
 *   2. 英文边界加权有序子序列（如 `clrdsc` → `cl_radar_scale`）；
 *   3. 零 GC 复用缓冲区的有界 Damerau-Levenshtein（OSA）拼写容错（支持缺字/多字/错字/相邻换位，如 `senstivity`、`cl_crosshar`、`noclpi`）。
 */
import {
  CHEAT_INTENT_KEYWORDS,
  COMMAND_META_OVERRIDES,
  CONCEPT_SYNONYM_GROUPS,
  CS2_PINYIN_ALIASES,
  POPULAR_COMMANDS,
} from '../data/cs2SearchSynonyms'

export interface SearchableCommand {
  name: string
  desc: string
  category: string
  cheats: boolean
}

export interface ExpandedQueryTerm {
  direct: string
  synonyms: readonly string[]
  pinyinTerms: readonly string[]
  isCjk: boolean
  isAscii: boolean
}

interface IndexedCommand<T extends SearchableCommand> {
  cmd: T
  nameL: string
  nameCore: string
  tokens: string[]
  acronym: string
  descL: string
  catL: string
  aliases: string[]
  aliasBlob: string
  isDebug: boolean
  hasDesc: boolean
  isPopular: boolean
}

const CJK_CHAR_RE = /[\u4e00-\u9fff]/
const PURE_CJK_RE = /^[\u4e00-\u9fff]+$/
const PURE_ASCII_LETTERS_RE = /^[a-z]+$/
const ASCII_QUERY_RE = /^[a-z0-9_+\-.]+$/

// ---- 懒构建静态同义词与分词字典 ----

let cachedSynonymMap: Map<string, string[]> | null = null
let cachedCjkDictByLen: Map<number, Set<string>> | null = null
let maxCjkDictLen = 0

function getSynonymMap(): Map<string, string[]> {
  if (cachedSynonymMap) return cachedSynonymMap
  const map = new Map<string, Set<string>>()
  const cjkLenMap = new Map<number, Set<string>>()
  let maxLen = 0

  const registerCjkWord = (w: string) => {
    if (w.length >= 2 && PURE_CJK_RE.test(w)) {
      let bucket = cjkLenMap.get(w.length)
      if (!bucket) {
        bucket = new Set<string>()
        cjkLenMap.set(w.length, bucket)
      }
      bucket.add(w)
      if (w.length > maxLen) maxLen = w.length
    }
  }

  for (const group of CONCEPT_SYNONYM_GROUPS) {
    const normGroup = group.map((w) => w.trim().toLowerCase()).filter(Boolean)
    for (const word of normGroup) {
      registerCjkWord(word)
      let set = map.get(word)
      if (!set) {
        set = new Set<string>()
        map.set(word, set)
      }
      for (const other of normGroup) {
        if (other !== word) set.add(other)
      }
    }
  }

  // 把高频口语标签中的 2~4 字中文词也纳入无空格复合词切分表（如「雷达」「缩放」「准星」「颜色」）
  for (const tags of Object.values(COMMAND_META_OVERRIDES)) {
    for (const raw of tags) {
      const w = raw.trim().toLowerCase()
      if (w.length >= 2 && w.length <= 4) registerCjkWord(w)
    }
  }

  const frozen = new Map<string, string[]>()
  for (const [k, v] of map.entries()) {
    frozen.set(k, Array.from(v))
  }
  cachedSynonymMap = frozen
  cachedCjkDictByLen = cjkLenMap
  maxCjkDictLen = maxLen
  return frozen
}

/**
 * 无空格中文复合词精确切分（仅在整词不在同义词表中且可被 >=2 个已知概念词完全覆盖时生效）。
 * 例如：「雷达缩放」→ `['雷达', '缩放']`，「准星颜色」→ `['准星', '颜色']`，「残局闭麦」→ `['残局', '闭麦']`。
 */
function segmentUnspacedCjk(term: string): string[] | null {
  if (term.length < 4 || !PURE_CJK_RE.test(term)) return null
  const synMap = getSynonymMap()
  if (synMap.has(term)) return null
  if (!cachedCjkDictByLen || maxCjkDictLen < 2) return null

  const parts: string[] = []
  let i = 0
  while (i < term.length) {
    let matched = ''
    const upper = Math.min(maxCjkDictLen, term.length - i)
    for (let len = upper; len >= 2; len--) {
      const slice = term.slice(i, i + len)
      if (cachedCjkDictByLen.get(len)?.has(slice)) {
        matched = slice
        break
      }
    }
    if (!matched) return null
    parts.push(matched)
    i += matched.length
  }
  return parts.length >= 2 ? parts : null
}

/** 拆解并展开单个查询词的同义词与精简拼音变体。 */
export function expandQueryTerm(rawTerm: string): ExpandedQueryTerm {
  const direct = rawTerm.trim().toLowerCase()
  const synMap = getSynonymMap()
  const synonyms = synMap.get(direct) ?? []

  let pinyinTerms: string[] = []
  if (PURE_ASCII_LETTERS_RE.test(direct)) {
    const pyHeads = CS2_PINYIN_ALIASES[direct]
    if (pyHeads && pyHeads.length > 0) {
      const expanded = new Set<string>()
      for (const zh of pyHeads) {
        const z = zh.toLowerCase()
        expanded.add(z)
        for (const s of synMap.get(z) ?? []) {
          expanded.add(s)
        }
      }
      pinyinTerms = Array.from(expanded)
    }
  }

  return {
    direct,
    synonyms,
    pinyinTerms,
    isCjk: CJK_CHAR_RE.test(direct),
    isAscii: ASCII_QUERY_RE.test(direct),
  }
}

function tokenizeQuery(query: string): ExpandedQueryTerm[] {
  const rawParts = query.trim().toLowerCase().split(/\s+/).filter(Boolean)
  const out: ExpandedQueryTerm[] = []
  for (const part of rawParts) {
    const segmented = segmentUnspacedCjk(part)
    if (segmented) {
      for (const seg of segmented) {
        out.push(expandQueryTerm(seg))
      }
    } else {
      out.push(expandQueryTerm(part))
    }
  }
  return out
}

// ---- 零 GC 有界 Damerau-Levenshtein (OSA) ----

const MAX_EDIT_STR = 64
const dlPrev2 = new Int8Array(MAX_EDIT_STR + 1)
const dlPrev = new Int8Array(MAX_EDIT_STR + 1)
const dlCurr = new Int8Array(MAX_EDIT_STR + 1)

/**
 * 有界 Optimal String Alignment 距离（支持插入、删除、替换、相邻换位）。
 * 超过 `maxDist` 时立刻早退返回 `maxDist + 1`。
 */
export function boundedEditDistance(a: string, b: string, maxDist: number): number {
  const la = a.length
  const lb = b.length
  if (Math.abs(la - lb) > maxDist) return maxDist + 1
  if (a === b) return 0
  if (la === 0) return lb <= maxDist ? lb : maxDist + 1
  if (lb === 0) return la <= maxDist ? la : maxDist + 1
  if (la > MAX_EDIT_STR || lb > MAX_EDIT_STR) return maxDist + 1

  for (let j = 0; j <= lb; j++) {
    dlPrev[j] = j
  }

  for (let i = 1; i <= la; i++) {
    dlCurr[0] = i
    let rowMin = i
    const ai = a.charCodeAt(i - 1)
    const aiPrev = i > 1 ? a.charCodeAt(i - 2) : -1

    for (let j = 1; j <= lb; j++) {
      const bj = b.charCodeAt(j - 1)
      const cost = ai === bj ? 0 : 1

      let v = dlPrev[j] + 1
      const ins = dlCurr[j - 1] + 1
      if (ins < v) v = ins
      const sub = dlPrev[j - 1] + cost
      if (sub < v) v = sub

      // 相邻换位（如 noclpi ↔ noclip）计 1 次编辑
      if (i > 1 && j > 1 && ai === b.charCodeAt(j - 2) && aiPrev === bj) {
        const trans = dlPrev2[j - 2] + 1
        if (trans < v) v = trans
      }

      dlCurr[j] = v
      if (v < rowMin) rowMin = v
    }

    if (rowMin > maxDist) return maxDist + 1

    // 滚动行缓冲区
    for (let j = 0; j <= lb; j++) {
      dlPrev2[j] = dlPrev[j]
      dlPrev[j] = dlCurr[j]
    }
  }

  return dlPrev[lb]
}

/** 紧凑中文子序列匹配（如「雷缩放」命中「雷达缩放」）。未命中返回 0。 */
export function scoreChineseSubsequence(text: string, query: string): number {
  const qLen = query.length
  if (qLen < 2 || !text || text.length < qLen) return 0

  const maxSpan = qLen * 3 + 2
  const firstCh = query[0]
  let bestSpan = Infinity

  // 尝试每个首字符出现位置，寻找最紧凑的跨度，防止前文偶发字拉大 span
  let startPos = text.indexOf(firstCh)
  while (startPos !== -1) {
    let qi = 1
    let ti = startPos + 1
    const limit = Math.min(text.length, startPos + maxSpan)
    while (qi < qLen && ti < limit) {
      if (text[ti] === query[qi]) qi++
      ti++
    }
    if (qi === qLen) {
      const span = ti - startPos
      if (span < bestSpan) bestSpan = span
      if (bestSpan === qLen) break
    }
    startPos = text.indexOf(firstCh, startPos + 1)
  }

  if (bestSpan > maxSpan) return 0
  // 跨度越紧凑得分越高（145 ~ 190）
  return Math.max(145, 195 - (bestSpan - qLen) * 6)
}

/**
 * 英文指令名边界加权有序子序列匹配（如 `clrdsc` → `cl_radar_scale`）。
 * 要求查询长度 >= 3，且命中有足够的词界/连续特征，避免随机散落误命中。
 */
export function scoreEnglishSubsequence(name: string, query: string): number {
  const qLen = query.length
  const nLen = name.length
  if (qLen < 3 || nLen < qLen) return 0

  let qi = 0
  let firstIdx = -1
  let lastIdx = -1
  let prevIdx = -2
  let boundaryHits = 0
  let consecutiveHits = 0

  for (let i = 0; i < nLen && qi < qLen; i++) {
    if (name[i] !== query[qi]) continue

    // 若后面不远处有词界同字符（`_`/`+`/`-` 后），优先抢占词界位置以提升 `clrdsc` 类手感
    const isBoundary = i === 0 || name[i - 1] === '_' || name[i - 1] === '+' || name[i - 1] === '-'
    if (!isBoundary && i !== prevIdx + 1) {
      let betterBoundary = -1
      for (let k = i + 1; k < nLen; k++) {
        if (name[k] === query[qi] && (name[k - 1] === '_' || name[k - 1] === '+' || name[k - 1] === '-')) {
          // 确认剩余字符在 k 之后依然能全部匹配
          let remQ = qi + 1
          for (let m = k + 1; m < nLen && remQ < qLen; m++) {
            if (name[m] === query[remQ]) remQ++
          }
          if (remQ === qLen) {
            betterBoundary = k
            break
          }
        }
      }
      if (betterBoundary !== -1) {
        i = betterBoundary
      }
    }

    const matchedBoundary = i === 0 || name[i - 1] === '_' || name[i - 1] === '+' || name[i - 1] === '-'
    if (matchedBoundary) boundaryHits++
    if (i === prevIdx + 1) consecutiveHits++
    if (firstIdx === -1) firstIdx = i
    lastIdx = i
    prevIdx = i
    qi++
  }

  if (qi !== qLen) return 0

  const span = lastIdx - firstIdx + 1
  if (boundaryHits === 0) return 0
  if (boundaryHits < 2 && consecutiveHits < qLen - 2 && span > qLen * 2 + 2) return 0
  if (span > qLen * 4 + 4) return 0

  const raw = 120 + boundaryHits * 26 + consecutiveHits * 14 - Math.max(0, span - qLen) * 3
  return Math.max(95, Math.min(255, raw))
}

// ---- 索引缓存（WeakMap，按数组引用自动缓存且不泄漏内存） ----

const indexCache = new WeakMap<readonly SearchableCommand[], IndexedCommand<SearchableCommand>[]>()

function buildIndexed<T extends SearchableCommand>(commands: readonly T[]): IndexedCommand<T>[] {
  const existing = indexCache.get(commands)
  if (existing) return existing as IndexedCommand<T>[]

  const indexed: IndexedCommand<T>[] = commands.map((cmd) => {
    const nameL = cmd.name.toLowerCase()
    // 仅剥离 `+` 前缀（让 `forward` 命中 `+forward`），保留 `-` 极性以免 `-attack` 误匹配 `+attack`
    const nameCore = nameL.startsWith('+') ? nameL.slice(1) : nameL
    const tokens = nameCore.replace(/^-/, '').split('_').filter(Boolean)
    const acronym = tokens.map((t) => t[0] || '').join('')
    const descL = cmd.desc.toLowerCase()
    const catL = cmd.category.toLowerCase()
    const aliases = (COMMAND_META_OVERRIDES[nameL] ?? []).map((a) => a.toLowerCase())
    const aliasBlob = aliases.join(' ')

    return {
      cmd,
      nameL,
      nameCore,
      tokens,
      acronym,
      descL,
      catL,
      aliases,
      aliasBlob,
      isDebug: cmd.category === '调试与开发者',
      hasDesc: cmd.desc.length > 0 || aliases.length > 0,
      isPopular: POPULAR_COMMANDS.has(nameL),
    }
  })

  indexCache.set(commands, indexed)
  return indexed
}

// ---- Pass 1 / Pass 2 单条打分 ----

function scoreDirectVariant(entry: IndexedCommand<SearchableCommand>, term: string, isCjk: boolean): { score: number; isDirectPrefix: boolean } {
  if (entry.nameL === term) return { score: 1000, isDirectPrefix: true }
  if (entry.nameCore === term) return { score: 980, isDirectPrefix: true }
  if (entry.nameL.startsWith(term) || entry.nameCore.startsWith(term)) {
    return { score: 720, isDirectPrefix: true }
  }

  let best = 0
  if (entry.aliases.includes(term)) best = Math.max(best, 640)
  if (entry.tokens.includes(term)) best = Math.max(best, 560)
  if (term.length >= 2 && entry.tokens.some((t) => t.startsWith(term))) {
    best = Math.max(best, 460)
  }
  if (entry.aliasBlob && entry.aliasBlob.includes(term)) best = Math.max(best, 420)
  if (entry.nameL.includes(term)) best = Math.max(best, 340)
  if (entry.descL && entry.descL.includes(term)) best = Math.max(best, 240)
  if (entry.catL && entry.catL.includes(term)) best = Math.max(best, 90)

  if (best === 0 && isCjk && term.length >= 2) {
    if (entry.aliasBlob) {
      const subA = scoreChineseSubsequence(entry.aliasBlob, term)
      if (subA > 0) best = Math.max(best, subA + 10)
    }
    if (entry.descL) {
      const subD = scoreChineseSubsequence(entry.descL, term)
      if (subD > 0) best = Math.max(best, subD)
    }
  }

  return { score: best, isDirectPrefix: false }
}

function scoreSynonymVariant(entry: IndexedCommand<SearchableCommand>, syn: string): number {
  const synIsCjk = CJK_CHAR_RE.test(syn)

  // 单字同义词（如「闪」「烟」「火」「跳」）仅匹配精确别名标签，避免在长描述中误伤无关字
  if (syn.length === 1) {
    return entry.aliases.includes(syn) ? 460 : 0
  }

  if (entry.nameL === syn || entry.nameCore === syn) return 680
  if (entry.aliases.includes(syn)) return 500
  if (entry.tokens.includes(syn)) return 470
  if (entry.nameL.startsWith(syn) || entry.nameCore.startsWith(syn)) return 440
  if (syn.length >= 3 && entry.tokens.some((t) => t.startsWith(syn))) return 360
  if (entry.aliasBlob && entry.aliasBlob.includes(syn)) return 320
  if (syn.length >= 3 && entry.nameL.includes(syn)) return 300
  if (entry.descL && (synIsCjk || syn.length >= 3) && entry.descL.includes(syn)) return 205
  if (entry.catL && (synIsCjk || syn.length >= 3) && entry.catL.includes(syn)) return 75
  return 0
}

function scorePass1Term(
  entry: IndexedCommand<SearchableCommand>,
  exp: ExpandedQueryTerm,
): { score: number; isDirectPrefix: boolean } {
  const direct = scoreDirectVariant(entry, exp.direct, exp.isCjk)
  let best = direct.score

  for (const syn of exp.synonyms) {
    const s = scoreSynonymVariant(entry, syn)
    if (s > best) best = s
  }

  // 精简拼音变体按 0.82 系数计分，确保不压过真实英文指令前缀
  if (exp.pinyinTerms.length > 0) {
    for (const py of exp.pinyinTerms) {
      const s = Math.round(scoreSynonymVariant(entry, py) * 0.82)
      if (s > best) best = s
    }
  }

  return { score: best, isDirectPrefix: direct.isDirectPrefix }
}

function scorePass2Term(entry: IndexedCommand<SearchableCommand>, exp: ExpandedQueryTerm): number {
  const term = exp.direct
  if (!exp.isAscii || term.length < 3) return 0
  // 显式 `-` 释放动作（如 `-attack`）不向 `+` 或普通指令做拼写容错扩散
  if (term.startsWith('-') && !entry.nameL.startsWith('-')) return 0

  let best = 0

  // 1. 词首缩略词（如 `crs` → `cl_radar_scale`）
  if (entry.acronym.length >= 2) {
    if (entry.acronym === term) best = Math.max(best, 260)
    else if (entry.acronym.startsWith(term) && term.length >= 3) best = Math.max(best, 215)
  }

  // 2. 英文边界加权有序子序列（如 `clrdsc` → `cl_radar_scale`）
  const sub = scoreEnglishSubsequence(entry.nameCore, term)
  if (sub > best) best = sub

  // 3. 有界 Damerau-Levenshtein 拼写容错（长度 4~6 容错 1，长度 >= 7 容错 2）
  if (term.length >= 4) {
    const maxDist = term.length >= 7 ? 2 : 1

    const fullDist = boundedEditDistance(term, entry.nameCore, maxDist)
    if (fullDist <= maxDist) {
      best = Math.max(best, 240 - fullDist * 55)
    }

    // 针对 `cl_crosshar` 匹配 `cl_crosshairsize` 这类长前缀拼错
    if (term.length >= 6 && entry.nameCore.length > term.length) {
      const prefixSlice = entry.nameCore.slice(0, term.length + 1)
      const prefDist = boundedEditDistance(term, prefixSlice, maxDist)
      if (prefDist <= maxDist) {
        best = Math.max(best, 215 - prefDist * 55)
      }
      const exactLenSlice = entry.nameCore.slice(0, term.length)
      const exactLenDist = boundedEditDistance(term, exactLenSlice, maxDist)
      if (exactLenDist <= maxDist) {
        best = Math.max(best, 210 - exactLenDist * 55)
      }
    }

    // 针对单个下划线词元拼错（如 `crosshar` 命中 `cl_crosshaircolor`、`radra` 命中 `cl_radar_scale`）
    for (const tok of entry.tokens) {
      if (tok.length < 4) continue
      const tokMax = Math.min(maxDist, tok.length >= 7 ? 2 : 1)
      const d = boundedEditDistance(term, tok, tokMax)
      if (d <= tokMax) {
        best = Math.max(best, 200 - d * 55)
      }
    }
  }

  return best
}

function applyRankingPriors(
  entry: IndexedCommand<SearchableCommand>,
  baseScore: number,
  allDirectPrefix: boolean,
  cheatIntent: boolean,
): number {
  let score = baseScore

  if (entry.isPopular) {
    score += 160
  }

  if (!allDirectPrefix) {
    if (entry.isDebug) score -= 110
    if (entry.cmd.cheats && !cheatIntent) score -= 35
    if (!entry.hasDesc) score -= 25
  }

  // 短指令名微调（不盖过命中层级差距）
  score += Math.max(0, 35 - entry.cmd.name.length)
  return score
}

/**
 * 全量 CS2 指令两阶段模糊检索。
 */
export function searchCommandsFuzzy<T extends SearchableCommand>(
  commands: readonly T[],
  query: string,
  limit = 50,
): T[] {
  const q = query.trim().toLowerCase()
  if (!q) return commands.slice(0, limit)

  const indexed = buildIndexed(commands)
  const terms = tokenizeQuery(q)
  if (terms.length === 0) return commands.slice(0, limit)

  const rawUnderscore = q.replace(/\s+/g, '_')
  const hasMultiTokenSpace = terms.length >= 2 && ASCII_QUERY_RE.test(rawUnderscore)
  const cheatIntent = terms.some(
    (t) => CHEAT_INTENT_KEYWORDS.has(t.direct) || t.synonyms.some((s) => CHEAT_INTENT_KEYWORDS.has(s)),
  )

  // ---- Pass 1：精确 / 前缀 / 词元 / 同义词 / 口语标签 / 精简拼音 / 紧凑中文子序列 ----
  const pass1: { entry: IndexedCommand<T>; score: number; allDirectPrefix: boolean }[] = []

  for (const entry of indexed) {
    let sum = 0
    let allMatched = true
    let allDirectPrefix = true

    for (const term of terms) {
      const hit = scorePass1Term(entry, term)
      if (hit.score === 0) {
        allMatched = false
        break
      }
      sum += hit.score
      if (!hit.isDirectPrefix) allDirectPrefix = false
    }

    if (!allMatched) continue

    // 空格当下划线加权（如 `cl show` 优先命中 `cl_showfps`）
    if (hasMultiTokenSpace && (entry.nameL.startsWith(rawUnderscore) || entry.nameCore.startsWith(rawUnderscore))) {
      sum += 260
      allDirectPrefix = true
    }

    const finalScore = applyRankingPriors(entry, sum, allDirectPrefix, cheatIntent)
    pass1.push({ entry, score: finalScore, allDirectPrefix })
  }

  // 若 Pass 1 已有直接前缀命中（例如 `cl_crosshair`、`slot10`），不触发 Pass 2，保证前缀结果纯净
  const hasDirectPrefix = pass1.some((h) => h.allDirectPrefix)
  const needPass2 =
    (pass1.length === 0 || (pass1.length < 5 && !hasDirectPrefix)) &&
    terms.some((t) => t.isAscii && t.direct.length >= 3)

  if (!needPass2) {
    pass1.sort(
      (a, b) =>
        b.score - a.score ||
        a.entry.cmd.name.length - b.entry.cmd.name.length ||
        (a.entry.nameL < b.entry.nameL ? -1 : a.entry.nameL > b.entry.nameL ? 1 : 0),
    )
    return pass1.slice(0, limit).map((h) => h.entry.cmd)
  }

  // ---- Pass 2：缩略词 / 边界子序列 / 有界拼写容错兜底 ----
  const seen = new Set(pass1.map((h) => h.entry.nameL))
  const combined: { entry: IndexedCommand<T>; score: number }[] = pass1.map((h) => ({
    entry: h.entry,
    score: h.score + 500, // Pass 1 精确语义命中始终高于 Pass 2 拼写容错
  }))

  for (const entry of indexed) {
    if (seen.has(entry.nameL)) continue

    let sum = 0
    let allMatched = true
    for (const term of terms) {
      const p1 = scorePass1Term(entry, term).score
      const s = p1 > 0 ? p1 : scorePass2Term(entry, term)
      if (s === 0) {
        allMatched = false
        break
      }
      sum += s
    }

    if (!allMatched) continue
    const finalScore = applyRankingPriors(entry, sum, false, cheatIntent)
    combined.push({ entry, score: finalScore })
  }

  combined.sort(
    (a, b) =>
      b.score - a.score ||
      a.entry.cmd.name.length - b.entry.cmd.name.length ||
      (a.entry.nameL < b.entry.nameL ? -1 : a.entry.nameL > b.entry.nameL ? 1 : 0),
  )
  return combined.slice(0, limit).map((h) => h.entry.cmd)
}

// ---- 通用轻量 UI 模糊打分器（供总览、按键绑定、自定义脚本、对比面板与补全清单复用） ----

export interface FuzzyItemFields {
  primary: string
  secondary?: string
  extra?: string
  /** 可选：提取其中的指令名自动挂载 `COMMAND_META_OVERRIDES` 口语标签 */
  commandHints?: (string | undefined | null)[]
  /** 是否允许在精确/同义词未命中时启用子序列与编辑距离兜底（默认 true） */
  allowFuzzyFallback?: boolean
}

function collectHintAliases(hints?: (string | undefined | null)[]): string[] {
  if (!hints || hints.length === 0) return []
  const out: string[] = []
  for (const raw of hints) {
    if (!raw) continue
    // 支持复合动作如 `toggle cl_radar_scale 0.4 0.85; +lookatweapon`
    const segments = raw.split(';')
    for (const seg of segments) {
      const words = seg.trim().toLowerCase().split(/\s+/).filter(Boolean)
      for (const w of words) {
        const cleaned = w.replace(/^"+|"+$/g, '')
        const tags = COMMAND_META_OVERRIDES[cleaned]
        if (tags) {
          for (const t of tags) out.push(t.toLowerCase())
        }
      }
    }
  }
  return out
}

/**
 * 计算单个 UI 候选条目的模糊匹配得分（0 表示不命中）。
 * 支持中英同义词、精简拼音、紧凑中文子序列、英文子序列与有界拼写容错。
 */
export function scoreFuzzyItem(query: string, fields: FuzzyItemFields): number {
  const q = query.trim().toLowerCase()
  if (!q) return 1

  const terms = tokenizeQuery(q)
  if (terms.length === 0) return 1

  const primaryL = (fields.primary || '').trim().toLowerCase()
  const primaryCore = primaryL.startsWith('+') ? primaryL.slice(1) : primaryL
  const primaryWords = primaryL.split(/[\s;]+/).filter(Boolean)
  const primaryTokens = primaryL.split(/[\s;_+\-]+/).filter(Boolean)
  const secondaryL = (fields.secondary || '').toLowerCase()
  const extraL = (fields.extra || '').toLowerCase()
  const aliases = collectHintAliases(fields.commandHints ?? [fields.primary])
  const aliasBlob = aliases.join(' ')
  const combinedText = `${primaryL} ${secondaryL} ${extraL} ${aliasBlob}`
  const allowFuzzyFallback = fields.allowFuzzyFallback ?? true

  const rawUnderscore = q.replace(/\s+/g, '_')
  let total = 0

  for (const exp of terms) {
    const term = exp.direct
    let best = 0

    // Direct match
    if (primaryL === term || primaryCore === term) best = 1000
    else if (primaryL.startsWith(term) || primaryCore.startsWith(term)) best = 720
    else if (aliases.includes(term)) best = 640
    else if (primaryWords.includes(term) || primaryTokens.includes(term)) best = 560
    else if (term.length >= 2 && primaryTokens.some((t) => t.startsWith(term))) best = 460
    else if (aliasBlob && aliasBlob.includes(term)) best = 420
    else if (primaryL.includes(term)) best = 360
    else if (secondaryL.includes(term)) best = 260
    else if (extraL.includes(term)) best = 180

    // Compact Chinese subsequence
    if (best === 0 && exp.isCjk && term.length >= 2) {
      const sub = Math.max(
        scoreChineseSubsequence(aliasBlob, term),
        scoreChineseSubsequence(secondaryL, term),
      )
      if (sub > 0) best = sub
    }

    // Synonyms
    for (const syn of exp.synonyms) {
      const synIsCjk = CJK_CHAR_RE.test(syn)
      if (syn.length === 1) {
        if (aliases.includes(syn)) best = Math.max(best, 460)
        continue
      }
      if (primaryL === syn || primaryCore === syn) best = Math.max(best, 580)
      else if (aliases.includes(syn)) best = Math.max(best, 500)
      else if (primaryTokens.includes(syn)) best = Math.max(best, 460)
      else if (primaryL.startsWith(syn) || primaryCore.startsWith(syn)) best = Math.max(best, 420)
      else if (aliasBlob && aliasBlob.includes(syn)) best = Math.max(best, 320)
      else if (syn.length >= 3 && primaryL.includes(syn)) best = Math.max(best, 290)
      else if ((synIsCjk || syn.length >= 3) && secondaryL.includes(syn)) best = Math.max(best, 210)
      else if ((synIsCjk || syn.length >= 3) && extraL.includes(syn)) best = Math.max(best, 140)
    }

    // Pinyin
    if (exp.pinyinTerms.length > 0) {
      for (const py of exp.pinyinTerms) {
        const pyIsCjk = CJK_CHAR_RE.test(py)
        if (py.length === 1) {
          if (aliases.includes(py)) best = Math.max(best, 360)
          continue
        }
        if (aliases.includes(py)) best = Math.max(best, 400)
        else if (primaryTokens.includes(py) || primaryCore === py) best = Math.max(best, 380)
        else if ((pyIsCjk || py.length >= 3) && combinedText.includes(py)) best = Math.max(best, 200)
      }
    }

    // English subsequence & bounded edit distance fallback on primary command tokens
    if (allowFuzzyFallback && best === 0 && exp.isAscii && term.length >= 3) {
      if (!(term.startsWith('-') && !primaryL.startsWith('-'))) {
        for (const w of primaryWords) {
          const cleanW = w.startsWith('+') ? w.slice(1) : w
          const sub = scoreEnglishSubsequence(cleanW, term)
          if (sub > best) best = sub

          if (term.length >= 4) {
            const maxDist = term.length >= 7 ? 2 : 1
            const d = boundedEditDistance(term, cleanW, maxDist)
            if (d <= maxDist) best = Math.max(best, 220 - d * 55)
          }
        }
        if (term.length >= 4) {
          const maxDist = term.length >= 7 ? 2 : 1
          for (const tok of primaryTokens) {
            if (tok.length < 4) continue
            const tokMax = Math.min(maxDist, tok.length >= 7 ? 2 : 1)
            const d = boundedEditDistance(term, tok, tokMax)
            if (d <= tokMax) best = Math.max(best, 190 - d * 55)
          }
        }
      }
    }

    if (best === 0) return 0
    total += best
  }

  if (terms.length >= 2 && primaryL.includes(rawUnderscore)) {
    total += 220
  }

  return total
}

/** 面向列表筛选的布尔快捷封装（自动把文本字段和其中的指令口语标签都纳入模糊匹配）。 */
export function matchesFuzzyQuery(
  query: string,
  fields: (string | undefined | null)[],
  commandHints?: (string | undefined | null)[],
): boolean {
  if (!query.trim()) return true
  const nonEmpty = fields.filter((f): f is string => Boolean(f && f.trim()))
  if (nonEmpty.length === 0) return false
  return (
    scoreFuzzyItem(query, {
      primary: nonEmpty[0],
      secondary: nonEmpty[1] ?? '',
      extra: nonEmpty.slice(2).join(' '),
      commandHints: commandHints ?? nonEmpty,
    }) > 0
  )
}
