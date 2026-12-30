/**
 * CS2 启动项的纯文本处理。
 *
 * 从 LocalBackupView 里拆出来的。这段逻辑原来散在五个函数里（`checkPresetActive`
 * / `isPresetActive` / `isPresetActiveInModal` / `addPreset` / `togglePresetInModal`
 * / `handleToggleLaunchPreset`），其中两处是同一套正则抄了两遍，还有一处用
 * 「子串包含」而另一处用「词边界匹配」——不一致但没有测试能发现。
 *
 * 这里统一成四个函数，全部对「空白分隔的一串参数」做词边界操作。
 */

/** 转义正则元字符，参数里可能出现 `-` `.` `(` 这类字符。 */
function escapeRegExp(str: string): string {
  return str.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

/** 把多余空白压成一个，并去掉首尾空白。 */
function normalize(args: string): string {
  return args.replace(/\s+/g, ' ').trim()
}

/** 某个参数是否已经在这串启动项里。按词边界匹配，`-novid` 不会命中 `-novid2`。 */
export function hasFlag(args: string, flag: string): boolean {
  if (!args || !flag) return false
  const regex = new RegExp(`(^|\\s)${escapeRegExp(flag.trim())}(\\s|$)`, 'i')
  return regex.test(args)
}

/**
 * 追加一个参数。
 *
 * `-freq` 是互斥的：游戏只认最后一个，所以先清掉已有的再追加，
 * 否则会攒出 `-freq 60 -freq 144` 这种自己都看不懂的东西。
 */
export function addFlag(args: string, flag: string): string {
  const cur = normalize(args)
  const f = flag.trim()
  if (!f) return cur
  if (hasFlag(cur, f)) return cur

  if (f.startsWith('-freq ')) {
    const withoutFreq = normalize(cur.replace(/-freq\s+\d+/gi, ''))
    return withoutFreq ? `${withoutFreq} ${f}` : f
  }
  return cur ? `${cur} ${f}` : f
}

/** 移除一个参数。 */
export function removeFlag(args: string, flag: string): string {
  const f = flag.trim()
  if (!f) return normalize(args)
  const regex = new RegExp(`(^|\\s)${escapeRegExp(f)}(\\s|$)`, 'gi')
  return normalize(args.replace(regex, ' '))
}

/**
 * 有就去掉，没有就加上。
 *
 * 返回 `next` 与 `wasActive`，调用方据此决定提示文案（「已追加」还是「已移除」）。
 */
export function toggleFlag(args: string, flag: string): { next: string; wasActive: boolean } {
  const wasActive = hasFlag(args, flag)
  return {
    next: wasActive ? removeFlag(args, flag) : addFlag(args, flag),
    wasActive,
  }
}

export interface LaunchOptionDiffChange {
  key: string
  from: string
  to: string
}

export interface LaunchOptionsDiff {
  same: boolean
  added: string[]
  removed: string[]
  changed: LaunchOptionDiffChange[]
}

interface ParsedLaunchItem {
  key: string
  val: string | null
  display: string
}

function splitLaunchTokens(input: string): string[] {
  const clean = normalize(input)
  if (!clean) return []
  const tokens: string[] = []
  let cur = ''
  let inQuote = false
  for (let i = 0; i < clean.length; i++) {
    const ch = clean[i]
    if (ch === '"') {
      inQuote = !inQuote
      cur += ch
      continue
    }
    if (!inQuote && ch === ' ') {
      if (cur.length > 0) {
        tokens.push(cur)
        cur = ''
      }
      continue
    }
    cur += ch
  }
  if (cur.length > 0) {
    tokens.push(cur)
  }
  return tokens
}

function parseLaunchItems(raw: string): ParsedLaunchItem[] {
  const tokens = splitLaunchTokens(raw)
  const items: ParsedLaunchItem[] = []

  for (let i = 0; i < tokens.length; i++) {
    const tok = tokens[i]
    let val: string | null = null
    if ((tok.startsWith('-') || tok.startsWith('+')) && i + 1 < tokens.length) {
      const next = tokens[i + 1]
      if (!next.startsWith('-') && !next.startsWith('+')) {
        val = next
        i++
      }
    }
    items.push({
      key: tok,
      val,
      display: val !== null ? `${tok} ${val}` : tok,
    })
  }
  return items
}

/** 比对两串 CS2 启动项的新增、移除与值变更，用于跨账号同步差异预览。 */
export function diffLaunchOptions(current: string, next: string): LaunchOptionsDiff {
  const oldClean = normalize(current || '')
  const newClean = normalize(next || '')
  if (oldClean === newClean) {
    return { same: true, added: [], removed: [], changed: [] }
  }

  const oldItems = parseLaunchItems(oldClean)
  const newItems = parseLaunchItems(newClean)

  const oldGroups = new Map<string, number[]>()
  oldItems.forEach((it, idx) => {
    const key = it.key.toLowerCase()
    const list = oldGroups.get(key)
    if (list) {
      list.push(idx)
    } else {
      oldGroups.set(key, [idx])
    }
  })

  const newGroups = new Map<string, number[]>()
  newItems.forEach((it, idx) => {
    const key = it.key.toLowerCase()
    const list = newGroups.get(key)
    if (list) {
      list.push(idx)
    } else {
      newGroups.set(key, [idx])
    }
  })

  const matchedOld = new Set<number>()
  const matchedNew = new Set<number>()
  const changedByNewIdx = new Map<number, LaunchOptionDiffChange>()

  for (const [key, oldIdxs] of oldGroups.entries()) {
    const newIdxs = newGroups.get(key)
    if (!newIdxs || newIdxs.length === 0) continue

    if (oldIdxs.length === 1 && newIdxs.length === 1) {
      const oldItem = oldItems[oldIdxs[0]]
      const newItem = newItems[newIdxs[0]]
      matchedOld.add(oldIdxs[0])
      matchedNew.add(newIdxs[0])
      if ((oldItem.val ?? '') !== (newItem.val ?? '')) {
        changedByNewIdx.set(newIdxs[0], {
          key: newItem.key,
          from: oldItem.val ?? '启用',
          to: newItem.val ?? '启用',
        })
      }
      continue
    }

    // Repeatable flags (e.g. multiple +exec entries): pair exact values 1-to-1
    // so every distinct added or removed occurrence surfaces in the diff.
    const remainingNew = [...newIdxs]
    for (const oi of oldIdxs) {
      const oldVal = oldItems[oi].val ?? ''
      const matchPos = remainingNew.findIndex((ni) => (newItems[ni].val ?? '') === oldVal)
      if (matchPos !== -1) {
        matchedOld.add(oi)
        matchedNew.add(remainingNew[matchPos])
        remainingNew.splice(matchPos, 1)
      }
    }
  }

  const removed: string[] = []
  const added: string[] = []
  const changed: LaunchOptionDiffChange[] = []

  oldItems.forEach((item, idx) => {
    if (!matchedOld.has(idx)) {
      removed.push(item.display)
    }
  })
  newItems.forEach((item, idx) => {
    const ch = changedByNewIdx.get(idx)
    if (ch) {
      changed.push(ch)
    } else if (!matchedNew.has(idx)) {
      added.push(item.display)
    }
  })

  return {
    same: added.length === 0 && removed.length === 0 && changed.length === 0,
    added,
    removed,
    changed,
  }
}
