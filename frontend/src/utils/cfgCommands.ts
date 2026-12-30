/**
 * CFG 补全与检索用的指令表。
 *
 * 数据来自 `data/cs2Commands.generated.ts`——那是收录的 CS2 公开指令全量表
 * （5810 条）经 `scripts/gen-cs2-commands.mjs` 裁剪生成的，**不要再往这里手写指令**。
 * 手写时代只有 59 条，玩家敲 `mp_` 或 `sv_` 基本补不出来。
 *
 * 这里只做三件事：
 * 1. 把生成好的元组摊成对象，并建一份小写索引（补全和诊断都要按名字查）；
 * 2. 补上数据集给不了的东西：**取值提示**（JSON 只有默认值，看不出枚举范围）、
 *    **bind 用的键名/动作**（含 `+forward` 等 21 条基础动作）以及语义模糊检索；
 * 3. 提供前缀匹配与两阶段全量模糊搜索。
 *
 * 关于「是否需要 sv_cheats」：生成器用的是「数据集字段 ∪ 作弊与跑图练习类别」。
 * 单看字段会漏——`noclip` / `give` / `god` / `impulse` 在数据集里都标着 false，
 * 但玩家在 autoexec 里写它们显然不会生效。并集才是玩家真正需要的那份名单。
 * 反过来 `sv_cheats` 自己在这个类别里，但它不是「需要作弊」的指令，生成器已豁免。
 */
import {
  CS2_COMMANDS,
  CS2_CATEGORIES,
  type Cs2Kind,
  type Cs2Side,
} from '../data/cs2Commands.generated'
import { CORE_BIND_ACTION_DEFS } from '../data/cs2SearchSynonyms'
import { searchCommandsFuzzy } from './commandFuzzySearch'

export type CfgKind = Cs2Kind
export type CfgSide = Cs2Side

export interface CfgCommand {
  name: string
  /** 中文说明；空串表示游戏没提供（数据集里是「游戏本身列表中没有描述的设置。」）。 */
  desc: string
  /** 中文类别，例如「回合与比赛规则」。 */
  category: string
  /** 这条指令在哪一侧生效：服务器 / 客户端 / 两边都有。 */
  side: CfgSide
  /** cvar 是变量（可赋值），command 是执行一次的命令。 */
  kind: CfgKind
  /** 默认值；空串表示没有默认值或数据集未收录。 */
  def: string
  /** 是否需要 `sv_cheats 1` 才能生效。 */
  cheats: boolean
  /**
   * **人工确认过**的取值枚举；没有则为 undefined。
   *
   * 只有这张表里的值可以拿来校验（`value-not-allowed`）——它是人看过游戏行为
   * 才写下的。从默认值推导的 0/1 只用于补全提示，见 `boolHintOf`。
   */
  values?: string[]
}

/**
 * 人工取值覆盖层。
 *
 * 只写「数据集帮不上忙」的：JSON 里 `cl_crosshairstyle` 的默认值是 `Not listed`，
 * 看不出它接受 0-5 和 9。布尔类的不用写，见下面的 `derivedValues`。
 */
const VALUE_HINTS: Record<string, string[]> = {
  cl_crosshairstyle: ['0', '1', '2', '3', '4', '5', '9'],
  cl_crosshaircolor: ['0', '1', '2', '3', '4', '5'],
  cl_showfps: ['0', '1', '2', '3', '4', '5'],
  viewmodel_presetpos: ['1', '2', '3'],
}

/**
 * 默认值是 0/1/true/false 的 cvar，大概率是开关，补全时把 0/1 两个候选给出来。
 *
 * **只用于补全提示，绝不用于校验。** 默认值是 1 不等于「只接受 0/1」：
 * `cl_radar_scale_alternate` 默认值 1，描述里写着「有效值为 0.25 到 1.0」。
 * 之前校验直接用了这个推导值，于是 `1.00` 被判成非法——用户报的就是这个。
 */
const BOOL_DEFAULTS = new Set(['0', '1', 'true', 'false'])

/** 布尔类 cvar 的补全候选；不是枚举，别拿它做校验。 */
export function boolHintOf(c: CfgCommand): string[] | undefined {
  return BOOL_DEFAULTS.has(c.def) ? ['0', '1'] : undefined
}

export const CFG_COMMANDS: CfgCommand[] = CS2_COMMANDS.map((row) => {
  const [name, desc, category, side, kind, def, cheats] = row
  const cmd: CfgCommand = {
    name,
    desc,
    category: CS2_CATEGORIES[category] ?? '未分类',
    side,
    kind,
    def,
    cheats: cheats === 1,
  }
  // 只认人工枚举；推导出来的 0/1 走 boolHintOf，留在补全层
  const values = VALUE_HINTS[name]
  if (values) cmd.values = values
  return cmd
})

/** 按小写名字查，补全和诊断都用它。 */
const COMMAND_INDEX = new Map(CFG_COMMANDS.map((c) => [c.name.toLowerCase(), c]))

/** 补齐生成表缺失的核心 bind 动作（不污染 `CFG_COMMANDS` 的 1:1 数据集契约）。 */
const CORE_BIND_ACTION_COMMANDS: CfgCommand[] = CORE_BIND_ACTION_DEFS
  .filter((d) => !COMMAND_INDEX.has(d.name.toLowerCase()))
  .map((d) => ({
    name: d.name,
    desc: d.desc,
    category: d.category,
    side: 'client' as const,
    kind: 'command' as const,
    def: '',
    cheats: false,
  }))

const CORE_BIND_ACTION_INDEX = new Map(
  CORE_BIND_ACTION_COMMANDS.map((c) => [c.name.toLowerCase(), c]),
)

/** 全量可检索指令表（5810 条生成指令 + 21 条缺失核心动作，去重）。 */
const SEARCHABLE_COMMANDS: readonly CfgCommand[] = [
  ...CFG_COMMANDS,
  ...CORE_BIND_ACTION_COMMANDS,
]

/** 查一条指令（含核心 bind 动作兜底）；表里没有返回 undefined。 */
export function findCommand(name: string): CfgCommand | undefined {
  const key = name.trim().toLowerCase()
  return COMMAND_INDEX.get(key) ?? CORE_BIND_ACTION_INDEX.get(key)
}

/**
 * 指令名允许的字符集，三处共用：补全的「光标前那个词」、搜索面板插入时的
 * 「光标前残缺的词」、语法高亮的分词器。以前三处各写一份（高亮那份还多了个
 * `$`），改「什么算一个词」要同时动三个文件。
 */
export const CFG_WORD_AT_END = /[\w+\-._]*$/
export const CFG_WORD_AT_START = /^[\w+\-._]+/

/** 常见的 bind 键名，补全 `bind ` 之后用。键位表不在 JSON 里，只能手写。 */
export const BIND_KEYS: string[] = [
  'MOUSE1', 'MOUSE2', 'MOUSE3', 'MOUSE4', 'MOUSE5',
  'W', 'A', 'S', 'D', 'Q', 'E', 'R', 'F', 'G', 'C', 'V', 'B', 'T', 'X', 'Z',
  'SPACE', 'SHIFT', 'CTRL', 'ALT', 'TAB', 'ESC', 'ENTER', 'BACKSPACE',
  '1', '2', '3', '4', '5', '6', '7', '8', '9', '0',
  'F1', 'F2', 'F3', 'F4', 'F5', 'F6', 'F7', 'F8', 'F9', 'F10', 'F11', 'F12',
  'KP_END', 'KP_DOWNARROW', 'KP_PGDN', 'KP_LEFTARROW', 'KP_5', 'KP_RIGHTARROW',
  'KP_HOME', 'KP_UPARROW', 'KP_PGUP', 'KP_ENTER', 'KP_INS', 'KP_DEL',
]

/** 常见的 +动作与竞技绑定指令，补全 `bind <键> ` 之后用。 */
export const BIND_ACTIONS: string[] = [
  '+attack', '+attack2', '+forward', '+back', '+left', '+right', '+moveleft', '+moveright',
  '+jump', '+duck', '+sprint', '+speed', '+walk', '+use', '+reload',
  '+voicerecord', '+showscores', '+lookatweapon',
  'slot1', 'slot2', 'slot3', 'slot4', 'slot5', 'slot6', 'slot7', 'slot8', 'slot9', 'slot10', 'slot11',
  'lastinv', 'drop', 'switchhands', 'clutch_mode_toggle', 'player_ping',
  'buymenu', 'rebuy', 'sellbackall', 'toggleconsole',
  '-attack', '-attack2', '-forward', '-back', '-left', '-right', '-moveleft', '-moveright',
  '-jump', '-duck', '-sprint', '-speed', '-walk', '-use', '-reload', '-voicerecord', '-showscores',
]

/**
 * 按前缀匹配指令名。
 *
 * **空格当作下划线**：用户可能顺手敲 `cl showfps`，而真实指令是 `cl_showfps`。
 * 这里先把空格换成 `_` 再比，于是 `cl show` 能命中 `cl_showfps`，接受补全后
 * 整段被替换成正确写法。
 *
 * **排序规则**（全量表之后才有意义）：完全相同的排最前 → 名字短的优先 →
 * 字母序。原因很实际：敲 `cl_show` 时字母序会把
 * `cl_show_clan_in_death_notice` 排到 `cl_showfps` 前面，而前者几乎没人用。
 * 没有「常用度」数据可用，名字长度是唯一能自动拿到的相关性代理——通用的
 * 指令名字短，冷门的名字长。
 *
 * 抽成纯函数是为了能测这两条规则——藏在补全回调里的话，只能靠手敲验证。
 */
export function matchCommands(prefix: string): CfgCommand[] {
  // 先判空再换空格：全空白的输入会被换成 `_`，而表里真有 `_record` 这种指令，
  // 于是「光标停在一行空白上」就会弹出一个候选——这个顺序不能反。
  if (!prefix.trim()) return []
  const query = prefix.replace(/\s+/g, '_').trim().toLowerCase()

  const matched = CFG_COMMANDS.filter((c) => c.name.toLowerCase().startsWith(query))
  return matched.sort((a, b) => {
    const aName = a.name.toLowerCase()
    const bName = b.name.toLowerCase()
    if (aName === query || bName === query) return aName === query ? -1 : 1
    if (a.name.length !== b.name.length) return a.name.length - b.name.length
    return aName < bName ? -1 : aName > bName ? 1 : 0
  })
}

/**
 * 按「名字 / 类别 / 中文说明 / 语义同义词 / 精简拼音 / 缩略词与拼写容错」全量模糊检索指令。
 *
 * 详见 `utils/commandFuzzySearch.ts`：
 * - Pass 1：精确名 / 前缀 / 词元 / 口语同义词 / 精简拼音 / 紧凑中文子序列；
 * - Pass 2：低召回时自动触发英文词首缩略词（`crs`）、边界子序列（`clrdsc`）与有界拼写容错（`senstivity`）。
 * - 多词按 AND 组合，且支持无空格中文复合词自动切分（如 `雷达缩放`、`准星颜色`）。
 */
export function searchCommands(query: string, limit = 50): CfgCommand[] {
  return searchCommandsFuzzy(SEARCHABLE_COMMANDS, query, limit)
}
