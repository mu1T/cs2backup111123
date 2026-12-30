import type { CrosshairState, ViewmodelConfig, ViewmodelLoadResult } from '../types'

/**
 * 账号卡片上的三条摘要：画质、准星与持枪视角。
 *
 * 拼字符串的活在这一层做完，卡片只收一个对象。
 * 新增一条摘要信息 = 这里加字段 + 卡片加一行，父视图不用动。
 */

/** 画质摘要条。 */
export interface VideoSummary {
  /** 例如「1920×1080」。空串表示没读到配置。 */
  resolutionText: string
  /** 例如「144 Hz」。空串表示未知。 */
  refreshRateText: string
  /** cs2_video.txt 是否被设为只读（防游戏重置画质）。 */
  readOnly: boolean
  /** 默认预设的名字；null 表示还没设默认预设。 */
  defaultPresetName: string | null
  /** 当前画质是否与默认预设一致。 */
  defaultPresetApplied: boolean
  /** 正在读取画质设置。 */
  loading: boolean
}

/** 准星摘要条。 */
export interface CrosshairSummary {
  /** 例如「静态十字 · 长 7 · 粗 2 · 间距 4」。空串表示没读到。 */
  text: string
  /** 当前准星对应的分享码，空串表示尚未读取。 */
  shareCode: string
  /** 显示开关的人话描述。 */
  toggleLabel: string
  /** 显示开关是否处于关闭状态，供徽标换色用。 */
  toggleOff: boolean
}

/** 持枪视角摘要条。 */
export interface ViewmodelSummary {
  /** 例如「FOV 68 · X 2.5 Y 0 Z -1.5 · 右手」。空串表示尚未读取。 */
  text: string
  /** 生效来源标签，例如「来自 autoexec.cfg」「来自本地配置」「引擎默认」。 */
  sourceLabel: string
  /** 是否由 autoexec.cfg 覆盖生效，供徽标换色用。 */
  fromAutoexec: boolean
  /** 正在读取持枪视角设置。 */
  loading: boolean
}

/** 账号核心配置总览摘要条（灵敏度 / 雷达缩放 / 已绑定按键数 + 配置体检健康状态）。 */
export interface OverviewSummary {
  /** 例如「1.25」。空串表示尚未读取。 */
  sensitivityText: string
  /** 例如「0.45」。空串表示尚未读取。 */
  radarScaleText: string
  /** 非 <unbound> 的已绑定按键数量。 */
  boundKeyCount: number
  /** autoexec.cfg 存在但启动项缺少 +exec autoexec.cfg。 */
  autoexecMissingLaunch: boolean
  /** 正在读取配置总览。 */
  loading: boolean
  /** 配置体检是否已返回结果。 */
  doctorLoaded?: boolean
  /** 配置体检结果是否完全健康（无警告且无建议）。 */
  doctorHealthy?: boolean
  /** 配置体检警告数。 */
  doctorWarningCount?: number
  /** 配置体检建议数。 */
  doctorSuggestionCount?: number
}

export interface AccountSummary {
  video: VideoSummary
  crosshair: CrosshairSummary
  viewmodel: ViewmodelSummary
  overview?: OverviewSummary
}

export function emptyAccountSummary(): AccountSummary {
  return {
    video: {
      resolutionText: '',
      refreshRateText: '',
      readOnly: false,
      defaultPresetName: null,
      defaultPresetApplied: false,
      loading: false,
    },
    crosshair: { text: '', shareCode: '', toggleLabel: '', toggleOff: false },
    viewmodel: { text: '', sourceLabel: '', fromAutoexec: false, loading: false },
    overview: {
      sensitivityText: '',
      radarScaleText: '',
      boundKeyCount: 0,
      autoexecMissingLaunch: false,
      loading: false,
      doctorLoaded: false,
      doctorHealthy: true,
      doctorWarningCount: 0,
      doctorSuggestionCount: 0,
    },
  }
}

/**
 * 把 autoexec.cfg 里 `crosshair` 的原始值翻成人话。
 *
 * 三态：没写 = 跟随游戏内设置，0/false = 已关闭，其余 = 已开启。
 */
export function describeCrosshairToggle(raw: string): { label: string; off: boolean } {
  const v = (raw || '').trim().toLowerCase()
  if (!v) return { label: '跟随游戏内设置', off: false }
  if (v === '0' || v === 'false') return { label: '已关闭', off: true }
  return { label: '已开启', off: false }
}

function formatCompactNumber(value: number): string {
  if (!Number.isFinite(value)) return '0'
  const rounded = Math.round(value * 100) / 100
  return String(rounded === 0 ? 0 : rounded)
}

/**
 * 格式化持枪视角摘要文案，例如「FOV 68 · X 2.5 Y 0 Z -1.5 · 右手」。
 */
export function formatViewmodelSummary(vm: ViewmodelConfig | null | undefined): string {
  if (!vm) return ''
  const fov = formatCompactNumber(vm.fov)
  const x = formatCompactNumber(vm.offset_x)
  const y = formatCompactNumber(vm.offset_y)
  const z = formatCompactNumber(vm.offset_z)
  const hand = vm.left_handed ? '左手' : '右手'
  return `FOV ${fov} · X ${x} Y ${y} Z ${z} · ${hand}`
}

export interface CrosshairSourceInfo {
  /** 面向用户的来源文案：'来自 autoexec.cfg' | '来自游戏内 .vcfg' | '引擎默认' | '' */
  label: string
  /** 语义分类，供徽标配色使用。 */
  kind: 'autoexec' | 'vcfg' | 'default' | ''
  /** 是否由 autoexec.cfg 覆盖生效。 */
  fromAutoexec: boolean
}

/**
 * 将后端四层准星读取结果翻译为面向用户的生效来源标签。
 */
export function describeCrosshairSource(
  state: Pick<CrosshairState, 'source' | 'from_autoexec' | 'sources'> | null | undefined,
): CrosshairSourceInfo {
  if (!state) return { label: '', kind: '', fromAutoexec: false }
  if (state.from_autoexec || state.source === 'autoexec') {
    return { label: '来自 autoexec.cfg', kind: 'autoexec', fromAutoexec: true }
  }
  if (state.source === 'user_convars' || state.source === 'machine_convars') {
    return { label: '来自游戏内 .vcfg', kind: 'vcfg', fromAutoexec: false }
  }
  const sourceValues = Object.values(state.sources || {})
  if (sourceValues.some((src) => src === 'autoexec')) {
    return { label: '来自 autoexec.cfg', kind: 'autoexec', fromAutoexec: true }
  }
  if (sourceValues.some((src) => src === 'user_convars' || src === 'machine_convars')) {
    return { label: '来自游戏内 .vcfg', kind: 'vcfg', fromAutoexec: false }
  }
  return { label: '游戏默认', kind: 'default', fromAutoexec: false }
}

/**
 * 将后端三层聚合读取结果翻译为面向用户的生效来源标签。
 */
export function describeViewmodelSource(
  result: Pick<ViewmodelLoadResult, 'from_autoexec' | 'sources'> | null | undefined,
): { label: string; fromAutoexec: boolean } {
  if (!result) return { label: '', fromAutoexec: false }
  if (result.from_autoexec) {
    return { label: '来自 autoexec.cfg', fromAutoexec: true }
  }
  const sourceValues = Object.values(result.sources || {})
  if (sourceValues.some((src) => src === 'user_convars' || src === 'machine_convars')) {
    return { label: '来自本地配置', fromAutoexec: false }
  }
  return { label: '游戏默认', fromAutoexec: false }
}
