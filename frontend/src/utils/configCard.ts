import type { BindingEntry, ConfigProfile } from '../types'
import {
  calculateMouseMetrics,
  formatBindKeyLabel,
  formatBoolDisplay,
  formatNumericDisplay,
  resolveOverviewViewmodel,
} from './configOverview'

export interface ConfigCardInput {
  playerName: string
  accountId?: string
  hideAccountId?: boolean
  dpi: number
  profile: ConfigProfile | null | undefined
  videoResolutionText?: string
  videoRefreshRateText?: string
  crosshairShareCode?: string
  crosshairSummary?: string
  scriptCount?: number
  generatedDate?: string
}

export interface ConfigCardKeybindHighlight {
  id: string
  label: string
  keys: string[]
}

export interface ConfigCardData {
  playerName: string
  accountIdText: string
  generatedDate: string
  resolution: string
  refreshRate: string
  fpsMax: string
  dpi: number
  sensitivity: string
  edpi: string
  cmPer360: string
  zoomSens: string
  mYaw: string
  isCustomMYaw: boolean
  crosshairCode: string
  crosshairSummary: string
  viewmodel: {
    fov: string
    x: string
    y: string
    z: string
    hand: string
    summary: string
  }
  radar: {
    hudScale: string
    mapScale: string
    centered: string
    rotate: string
  }
  audio: {
    volume: string
    voipVolume: string
    eq: string
    perspective: string
  }
  keybinds: ConfigCardKeybindHighlight[]
  boundKeyTotal: number
  customScriptCount: number
}

const HEADPHONE_EQ_SHORT: Record<string, string> = {
  '0': '自然',
  '1': '清脆',
  '2': '柔和',
}

interface HighlightBindingRule {
  id: string
  label: string
  match: (actionLower: string) => boolean
}

const HIGHLIGHT_BINDING_RULES: HighlightBindingRule[] = [
  { id: 'jump', label: '跳跃', match: (a) => a === '+jump' || a.includes('+jump') },
  { id: 'duck', label: '下蹲', match: (a) => a === '+duck' || a.includes('+duck') },
  { id: 'sprint', label: '静步', match: (a) => a === '+sprint' || a === '+speed' },
  { id: 'knife', label: '切刀', match: (a) => a === 'slot3' || a.includes('weapon_knife') },
  { id: 'flash', label: '闪光弹', match: (a) => a === 'slot7' || a.includes('weapon_flashbang') },
  { id: 'smoke', label: '烟雾弹', match: (a) => a === 'slot8' || a.includes('weapon_smokegrenade') },
  { id: 'he', label: '高爆手雷', match: (a) => a === 'slot6' || a.includes('weapon_hegrenade') },
  {
    id: 'molotov',
    label: '燃烧瓶',
    match: (a) => a === 'slot10' || a.includes('weapon_molotov') || a.includes('weapon_incgrenade'),
  },
  { id: 'voice', label: '队内语音', match: (a) => a === '+voicerecord' },
  { id: 'inspect', label: '检视武器', match: (a) => a === '+lookatweapon' },
  { id: 'switchhands', label: '切换左右手', match: (a) => a === 'switchhands' },
  { id: 'drop', label: '丢弃武器', match: (a) => a === 'drop' },
]

function todayDateString(): string {
  const now = new Date()
  const y = now.getFullYear()
  const m = String(now.getMonth() + 1).padStart(2, '0')
  const d = String(now.getDate()).padStart(2, '0')
  return `${y}-${m}-${d}`
}

function readConvarValue(profile: ConfigProfile | null | undefined, key: string, fallback: string): string {
  const raw = profile?.convars?.[key]?.value
  if (raw === undefined || raw === null || String(raw).trim() === '') return fallback
  return String(raw).trim()
}

function extractKeybindHighlights(bindingsMap: Record<string, BindingEntry> | undefined): ConfigCardKeybindHighlight[] {
  const entries = Object.values(bindingsMap ?? {}).filter((b) => !b.is_unbound && b.action?.trim())
  const results: ConfigCardKeybindHighlight[] = []

  for (const rule of HIGHLIGHT_BINDING_RULES) {
    const matchedKeys: string[] = []
    for (const b of entries) {
      const actionLower = b.action.trim().toLowerCase()
      if (!rule.match(actionLower)) continue
      const display = formatBindKeyLabel(b.raw_key || b.key)
      const shortLabel = display.label
      if (!matchedKeys.includes(shortLabel)) {
        matchedKeys.push(shortLabel)
      }
    }
    if (matchedKeys.length > 0) {
      results.push({
        id: rule.id,
        label: rule.label,
        keys: matchedKeys.slice(0, 3),
      })
    }
  }
  return results
}

/** 组装「我的 CS2 配置名片」结构化数据（用于文本清单、Markdown 导出及 Canvas 卡片渲染）。 */
export function buildConfigCardData(input: ConfigCardInput): ConfigCardData {
  const profile = input.profile
  const metrics = calculateMouseMetrics(profile, input.dpi)
  const vm = resolveOverviewViewmodel(profile)

  const fpsRaw = readConvarValue(profile, 'fps_max', '400')
  const fpsNum = Number(fpsRaw)
  const fpsMax = Number.isFinite(fpsNum) && fpsNum === 0 ? '不限制' : `${formatNumericDisplay(fpsRaw, 0)} FPS`

  const hudScale = formatNumericDisplay(readConvarValue(profile, 'cl_hud_radar_scale', '1'), 2)
  const mapScale = formatNumericDisplay(readConvarValue(profile, 'cl_radar_scale', '0.7'), 2)
  const centered = formatBoolDisplay(readConvarValue(profile, 'cl_radar_always_centered', '1'))
  const rotate = formatBoolDisplay(readConvarValue(profile, 'cl_radar_rotate', '1'))

  const volume = formatNumericDisplay(readConvarValue(profile, 'volume', '1'), 2)
  const voipVolume = formatNumericDisplay(readConvarValue(profile, 'snd_voipvolume', '1'), 2)
  const eqRaw = readConvarValue(profile, 'snd_headphone_eq', '0')
  const eq = HEADPHONE_EQ_SHORT[eqRaw] ?? eqRaw
  const perspective = formatBoolDisplay(
    readConvarValue(profile, 'snd_steamaudio_enable_perspective_correction', '1'),
  )

  const vmFov = formatNumericDisplay(vm.fov, 1)
  const vmX = formatNumericDisplay(vm.offsetX, 2)
  const vmY = formatNumericDisplay(vm.offsetY, 2)
  const vmZ = formatNumericDisplay(vm.offsetZ, 2)
  const vmHand = vm.leftHanded ? '左手' : '右手'

  const boundKeyTotal = Object.values(profile?.bindings ?? {}).filter((b) => !b.is_unbound).length
  const hideId = input.hideAccountId !== false
  const accountIdText = !hideId && input.accountId?.trim() ? input.accountId.trim() : ''

  return {
    playerName: input.playerName?.trim() || 'CS2 玩家',
    accountIdText,
    generatedDate: input.generatedDate?.trim() || todayDateString(),
    resolution: input.videoResolutionText?.trim() || '未检测到',
    refreshRate: input.videoRefreshRateText?.trim() || '自动',
    fpsMax,
    dpi: metrics.dpi,
    sensitivity: formatNumericDisplay(metrics.sensitivity, 4),
    edpi: formatNumericDisplay(metrics.edpi, 1),
    cmPer360: metrics.cmPer360 > 0 ? `${metrics.cmPer360.toFixed(1)} cm` : '-',
    zoomSens: formatNumericDisplay(metrics.zoomSensitivityRatio, 3),
    mYaw: formatNumericDisplay(metrics.mYaw, 5),
    isCustomMYaw: metrics.isCustomMYaw,
    crosshairCode: input.crosshairShareCode?.trim() || '未读取到分享码',
    crosshairSummary: input.crosshairSummary?.trim() || '',
    viewmodel: {
      fov: vmFov,
      x: vmX,
      y: vmY,
      z: vmZ,
      hand: vmHand,
      summary: `FOV ${vmFov} · X ${vmX} / Y ${vmY} / Z ${vmZ} · ${vmHand}`,
    },
    radar: {
      hudScale,
      mapScale,
      centered,
      rotate,
    },
    audio: {
      volume,
      voipVolume,
      eq,
      perspective,
    },
    keybinds: extractKeybindHighlights(profile?.bindings),
    boundKeyTotal,
    customScriptCount: Math.max(0, input.scriptCount ?? 0),
  }
}

/** 生成可一键复制发群的纯文本或 Markdown 配置名片清单。 */
export function formatConfigCardText(
  data: ConfigCardData,
  format: 'plain' | 'markdown' = 'plain',
): string {
  const idSuffix = data.accountIdText ? ` (SteamID: ${data.accountIdText})` : ''

  if (format === 'markdown') {
    const lines: string[] = [
      `# ${data.playerName} 的 CS2 配置名片${idSuffix}`,
      '',
      `| 项目 | 参数 |`,
      `| :--- | :--- |`,
      `| 画面分辨率 | ${data.resolution} · ${data.refreshRate} · 上限 ${data.fpsMax} |`,
      `| 鼠标灵敏度 | **${data.edpi} eDPI** (${data.dpi} DPI × ${data.sensitivity}) · 360° ${data.cmPer360} · 开镜 ${data.zoomSens}${data.isCustomMYaw ? ` · m_yaw ${data.mYaw}` : ''} |`,
      `| 准星分享码 | \`${data.crosshairCode}\`${data.crosshairSummary ? ` (${data.crosshairSummary})` : ''} |`,
      `| 持枪视角 | ${data.viewmodel.summary} |`,
      `| 雷达设置 | 框体 ${data.radar.hudScale} · 缩放 ${data.radar.mapScale} · 居中${data.radar.centered} · 旋转${data.radar.rotate} |`,
      `| 音频设置 | 主音量 ${data.audio.volume} · 语音 ${data.audio.voipVolume} · 均衡器 ${data.audio.eq} · 透视校正${data.audio.perspective} |`,
    ]
    if (data.keybinds.length > 0) {
      lines.push('', '## 核心按键')
      for (const kb of data.keybinds) {
        lines.push(`- **${kb.label}**: ${kb.keys.map((k) => `\`${k}\``).join(' / ')}`)
      }
    }
    const footerParts = [`已绑定 ${data.boundKeyTotal} 个按键`]
    if (data.customScriptCount > 0) {
      footerParts.push(`${data.customScriptCount} 个自定义脚本`)
    }
    footerParts.push(`导出日期 ${data.generatedDate}`)
    lines.push('', `> ${footerParts.join(' · ')}`)
    return lines.join('\n')
  }

  // Plain chat-friendly Chinese checklist
  const lines: string[] = [
    `【${data.playerName} 的 CS2 配置名片】${idSuffix}`,
    `画面：${data.resolution} | 刷新率 ${data.refreshRate} | 帧率上限 ${data.fpsMax}`,
    `手感：${data.edpi} eDPI (${data.dpi} DPI × ${data.sensitivity}) | 360° ${data.cmPer360} | 开镜 ${data.zoomSens}${data.isCustomMYaw ? ` | m_yaw ${data.mYaw}` : ''}`,
    `准星码：${data.crosshairCode}${data.crosshairSummary ? ` (${data.crosshairSummary})` : ''}`,
    `持枪：${data.viewmodel.summary}`,
    `雷达：大小 ${data.radar.hudScale} / 缩放 ${data.radar.mapScale} / 居中${data.radar.centered} / 旋转${data.radar.rotate}`,
    `音频：主音量 ${data.audio.volume} / 语音 ${data.audio.voipVolume} / EQ ${data.audio.eq} / 透视校正${data.audio.perspective}`,
  ]
  if (data.keybinds.length > 0) {
    lines.push('常用键位：')
    const pairs = data.keybinds.map((kb) => `${kb.label}[${kb.keys.join('/')}]`)
    for (let i = 0; i < pairs.length; i += 3) {
      lines.push(`  ${pairs.slice(i, i + 3).join('  ·  ')}`)
    }
  }
  const metaParts = [`共 ${data.boundKeyTotal} 个绑定按键`]
  if (data.customScriptCount > 0) {
    metaParts.push(`${data.customScriptCount} 个自定义脚本`)
  }
  metaParts.push(data.generatedDate)
  lines.push(`—— ${metaParts.join(' · ')}`)
  return lines.join('\n')
}

export const CONFIG_CARD_WIDTH = 1200
export const CONFIG_CARD_HEIGHT = 760
const CARD_RENDER_SCALE = 2

const FONT_SANS = '"Microsoft YaHei UI", "PingFang SC", "Segoe UI", system-ui, sans-serif'
const FONT_MONO = '"Cascadia Code", "JetBrains Mono", "Consolas", monospace'

function drawRoundedRect(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  r: number,
): void {
  const radius = Math.min(r, w / 2, h / 2)
  ctx.beginPath()
  ctx.moveTo(x + radius, y)
  ctx.arcTo(x + w, y, x + w, y + h, radius)
  ctx.arcTo(x + w, y + h, x, y + h, radius)
  ctx.arcTo(x, y + h, x, y, radius)
  ctx.arcTo(x, y, x + w, y, radius)
  ctx.closePath()
}

function truncateTextToWidth(
  ctx: CanvasRenderingContext2D,
  text: string,
  maxWidth: number,
): string {
  if (!text) return ''
  if (ctx.measureText(text).width <= maxWidth) return text
  const ellipsis = '…'
  let lo = 0
  let hi = text.length
  while (lo < hi) {
    const mid = Math.ceil((lo + hi) / 2)
    if (ctx.measureText(text.slice(0, mid) + ellipsis).width <= maxWidth) {
      lo = mid
    } else {
      hi = mid - 1
    }
  }
  return text.slice(0, Math.max(0, lo)) + ellipsis
}

function fillCardPanel(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  r = 14,
  fill = 'rgba(255, 255, 255, 0.042)',
  stroke = 'rgba(255, 255, 255, 0.085)',
): void {
  drawRoundedRect(ctx, x, y, w, h, r)
  ctx.fillStyle = fill
  ctx.fill()
  ctx.lineWidth = 1
  ctx.strokeStyle = stroke
  ctx.stroke()
}

/**
 * 将「我的 CS2 配置名片」绘制到指定 HTMLCanvasElement（2× Retina 清晰度，零外部依赖）。
 * 支持直接预览、导出 PNG base64 及写入剪贴板。
 */
export function renderConfigCardCanvas(
  canvas: HTMLCanvasElement,
  data: ConfigCardData,
): void {
  const ctx = canvas.getContext('2d')
  if (!ctx) return

  const W = CONFIG_CARD_WIDTH
  const H = CONFIG_CARD_HEIGHT
  canvas.width = W * CARD_RENDER_SCALE
  canvas.height = H * CARD_RENDER_SCALE

  ctx.save()
  ctx.scale(CARD_RENDER_SCALE, CARD_RENDER_SCALE)

  // 1. Background gradient (deep slate esports theme)
  const bg = ctx.createLinearGradient(0, 0, W, H)
  bg.addColorStop(0, '#11151f')
  bg.addColorStop(0.55, '#171d2b')
  bg.addColorStop(1, '#101521')
  ctx.fillStyle = bg
  ctx.fillRect(0, 0, W, H)

  // Subtle ambient radial glows
  const glow1 = ctx.createRadialGradient(180, 60, 20, 180, 60, 420)
  glow1.addColorStop(0, 'rgba(59, 130, 246, 0.16)')
  glow1.addColorStop(1, 'rgba(59, 130, 246, 0)')
  ctx.fillStyle = glow1
  ctx.fillRect(0, 0, W, H)

  const glow2 = ctx.createRadialGradient(W - 140, H - 80, 20, W - 140, H - 80, 380)
  glow2.addColorStop(0, 'rgba(14, 165, 233, 0.12)')
  glow2.addColorStop(1, 'rgba(14, 165, 233, 0)')
  ctx.fillStyle = glow2
  ctx.fillRect(0, 0, W, H)

  // Top accent bar
  const accentBar = ctx.createLinearGradient(0, 0, W, 0)
  accentBar.addColorStop(0, '#3b82f6')
  accentBar.addColorStop(0.5, '#38bdf8')
  accentBar.addColorStop(1, '#2dd4bf')
  ctx.fillStyle = accentBar
  ctx.fillRect(0, 0, W, 5)

  // Outer card frame border
  drawRoundedRect(ctx, 1, 1, W - 2, H - 2, 16)
  ctx.strokeStyle = 'rgba(255, 255, 255, 0.09)'
  ctx.lineWidth = 1
  ctx.stroke()

  const pad = 44

  // 2. Header
  ctx.fillStyle = '#60a5fa'
  ctx.font = `700 13px ${FONT_MONO}`
  ctx.fillText('CS2 CONFIG CARD', pad, 48)

  ctx.fillStyle = '#f8fafc'
  ctx.font = `700 34px ${FONT_SANS}`
  const nameMaxW = W - pad * 2 - 280
  const displayName = truncateTextToWidth(ctx, data.playerName, nameMaxW)
  ctx.fillText(displayName, pad, 92)

  if (data.accountIdText) {
    const nameW = ctx.measureText(displayName).width
    const pillX = pad + nameW + 16
    const pillText = `SteamID ${data.accountIdText}`
    ctx.font = `600 13px ${FONT_MONO}`
    const pillW = ctx.measureText(pillText).width + 22
    if (pillX + pillW < W - pad - 180) {
      fillCardPanel(ctx, pillX, 68, pillW, 28, 14, 'rgba(96, 165, 250, 0.14)', 'rgba(96, 165, 250, 0.35)')
      ctx.fillStyle = '#93c5fd'
      ctx.fillText(pillText, pillX + 11, 86)
    }
  }

  // Right date & badge
  ctx.textAlign = 'right'
  ctx.fillStyle = '#94a3b8'
  ctx.font = `600 13px ${FONT_MONO}`
  ctx.fillText(data.generatedDate, W - pad, 56)
  ctx.fillStyle = '#cbd5e1'
  ctx.font = `500 14px ${FONT_SANS}`
  ctx.fillText('我的 CS2 竞技配置名片', W - pad, 84)
  ctx.textAlign = 'left'

  // 3. Top Row: 2 Wide Hero Panels (Mouse Feel + Display/Crosshair)
  const topY = 122
  const gap = 20
  const halfW = (W - pad * 2 - gap) / 2
  const heroH = 194

  // Hero Left: 鼠标手感 & 灵敏度
  fillCardPanel(ctx, pad, topY, halfW, heroH, 16, 'rgba(30, 41, 59, 0.62)', 'rgba(96, 165, 250, 0.25)')
  ctx.fillStyle = '#93c5fd'
  ctx.font = `600 13px ${FONT_SANS}`
  ctx.fillText('鼠标灵敏度 · 核心手感', pad + 24, topY + 32)

  ctx.fillStyle = '#f8fafc'
  ctx.font = `700 46px ${FONT_MONO}`
  ctx.fillText(data.edpi, pad + 24, topY + 90)
  const edpiW = ctx.measureText(data.edpi).width
  ctx.fillStyle = '#60a5fa'
  ctx.font = `700 18px ${FONT_MONO}`
  ctx.fillText('eDPI', pad + 24 + edpiW + 10, topY + 86)

  // Sub-stats strip inside Mouse hero
  const mouseSubY = topY + 124
  const mouseSubItems = [
    { label: 'DPI × 灵敏度', value: `${data.dpi} × ${data.sensitivity}` },
    { label: '360° 移动距离', value: data.cmPer360 },
    { label: '开镜倍率', value: data.zoomSens },
  ]
  const subColW = (halfW - 48) / 3
  mouseSubItems.forEach((item, idx) => {
    const sx = pad + 24 + idx * subColW
    ctx.fillStyle = '#94a3b8'
    ctx.font = `500 12px ${FONT_SANS}`
    ctx.fillText(item.label, sx, mouseSubY)
    ctx.fillStyle = '#e2e8f0'
    ctx.font = `600 16px ${FONT_MONO}`
    ctx.fillText(truncateTextToWidth(ctx, item.value, subColW - 10), sx, mouseSubY + 26)
  })
  if (data.isCustomMYaw) {
    ctx.fillStyle = '#fbbf24'
    ctx.font = `500 12px ${FONT_MONO}`
    ctx.fillText(`自定义 m_yaw = ${data.mYaw}`, pad + 24, topY + heroH - 16)
  }

  // Hero Right: 画面分辨率 + 准星分享码
  const rightX = pad + halfW + gap
  fillCardPanel(ctx, rightX, topY, halfW, heroH, 16, 'rgba(30, 41, 59, 0.56)', 'rgba(255, 255, 255, 0.09)')

  ctx.fillStyle = '#94a3b8'
  ctx.font = `600 13px ${FONT_SANS}`
  ctx.fillText('画面与帧率', rightX + 24, topY + 32)

  ctx.fillStyle = '#f8fafc'
  ctx.font = `700 22px ${FONT_SANS}`
  ctx.fillText(truncateTextToWidth(ctx, data.resolution, halfW - 190), rightX + 24, topY + 66)

  ctx.textAlign = 'right'
  ctx.fillStyle = '#38bdf8'
  ctx.font = `600 15px ${FONT_MONO}`
  ctx.fillText(`${data.refreshRate} · ${data.fpsMax}`, rightX + halfW - 24, topY + 64)
  ctx.textAlign = 'left'

  // Divider inside right hero
  ctx.strokeStyle = 'rgba(255, 255, 255, 0.08)'
  ctx.beginPath()
  ctx.moveTo(rightX + 24, topY + 86)
  ctx.lineTo(rightX + halfW - 24, topY + 86)
  ctx.stroke()

  ctx.fillStyle = '#94a3b8'
  ctx.font = `600 13px ${FONT_SANS}`
  ctx.fillText('准星分享码', rightX + 24, topY + 114)

  // Code box for crosshair share code
  fillCardPanel(
    ctx,
    rightX + 24,
    topY + 126,
    halfW - 48,
    40,
    8,
    'rgba(15, 23, 42, 0.78)',
    'rgba(56, 189, 248, 0.32)',
  )
  ctx.fillStyle = '#e0f2fe'
  ctx.font = `600 15px ${FONT_MONO}`
  ctx.fillText(
    truncateTextToWidth(ctx, data.crosshairCode, halfW - 72),
    rightX + 36,
    topY + 151,
  )
  if (data.crosshairSummary) {
    ctx.fillStyle = '#94a3b8'
    ctx.font = `500 12px ${FONT_SANS}`
    ctx.fillText(
      truncateTextToWidth(ctx, data.crosshairSummary, halfW - 48),
      rightX + 24,
      topY + 184,
    )
  }

  // 4. Middle Row: Viewmodel + Radar + Audio (3 equal cards)
  const midY = topY + heroH + 20
  const midH = 148
  const thirdW = (W - pad * 2 - gap * 2) / 3

  // Card 1: 持枪视角
  fillCardPanel(ctx, pad, midY, thirdW, midH, 14)
  ctx.fillStyle = '#93c5fd'
  ctx.font = `600 13px ${FONT_SANS}`
  ctx.fillText('持枪视角', pad + 20, midY + 30)

  ctx.fillStyle = '#f8fafc'
  ctx.font = `700 26px ${FONT_MONO}`
  ctx.fillText(`FOV ${data.viewmodel.fov}`, pad + 20, midY + 68)
  ctx.textAlign = 'right'
  ctx.fillStyle = '#38bdf8'
  ctx.font = `600 14px ${FONT_SANS}`
  ctx.fillText(data.viewmodel.hand, pad + thirdW - 20, midY + 65)
  ctx.textAlign = 'left'

  ctx.fillStyle = '#cbd5e1'
  ctx.font = `600 15px ${FONT_MONO}`
  ctx.fillText(`X ${data.viewmodel.x}  /  Y ${data.viewmodel.y}  /  Z ${data.viewmodel.z}`, pad + 20, midY + 106)
  ctx.fillStyle = '#64748b'
  ctx.font = `500 12px ${FONT_SANS}`
  ctx.fillText('viewmodel_offset 三轴偏移', pad + 20, midY + 128)

  // Card 2: 雷达设置
  const mid2X = pad + thirdW + gap
  fillCardPanel(ctx, mid2X, midY, thirdW, midH, 14)
  ctx.fillStyle = '#93c5fd'
  ctx.font = `600 13px ${FONT_SANS}`
  ctx.fillText('雷达与小地图', mid2X + 20, midY + 30)

  const radarRows = [
    ['雷达框体大小', data.radar.hudScale],
    ['地图缩放比例', data.radar.mapScale],
    ['居中 / 旋转', `${data.radar.centered} · ${data.radar.rotate}`],
  ]
  radarRows.forEach(([k, v], i) => {
    const ry = midY + 62 + i * 28
    ctx.fillStyle = '#94a3b8'
    ctx.font = `500 13px ${FONT_SANS}`
    ctx.fillText(k, mid2X + 20, ry)
    ctx.textAlign = 'right'
    ctx.fillStyle = '#f1f5f9'
    ctx.font = `600 14px ${FONT_MONO}`
    ctx.fillText(v, mid2X + thirdW - 20, ry)
    ctx.textAlign = 'left'
  })

  // Card 3: 音频设置
  const mid3X = pad + (thirdW + gap) * 2
  fillCardPanel(ctx, mid3X, midY, thirdW, midH, 14)
  ctx.fillStyle = '#93c5fd'
  ctx.font = `600 13px ${FONT_SANS}`
  ctx.fillText('音频与听声辨位', mid3X + 20, midY + 30)

  const audioRows = [
    ['主音量 / 队友语音', `${data.audio.volume} / ${data.audio.voipVolume}`],
    ['耳机均衡器 (EQ)', data.audio.eq],
    ['声学透视校正', data.audio.perspective],
  ]
  audioRows.forEach(([k, v], i) => {
    const ry = midY + 62 + i * 28
    ctx.fillStyle = '#94a3b8'
    ctx.font = `500 13px ${FONT_SANS}`
    ctx.fillText(k, mid3X + 20, ry)
    ctx.textAlign = 'right'
    ctx.fillStyle = '#f1f5f9'
    ctx.font = `600 14px ${FONT_MONO}`
    ctx.fillText(v, mid3X + thirdW - 20, ry)
    ctx.textAlign = 'left'
  })

  // 5. Bottom Panel: 核心竞技按键 (4-column clean keycap badge grid)
  const botY = midY + midH + 20
  const botH = 196
  const fullW = W - pad * 2
  fillCardPanel(ctx, pad, botY, fullW, botH, 14)

  ctx.fillStyle = '#93c5fd'
  ctx.font = `600 13px ${FONT_SANS}`
  ctx.fillText('核心竞技按键', pad + 20, botY + 30)

  ctx.textAlign = 'right'
  ctx.fillStyle = '#94a3b8'
  ctx.font = `500 12px ${FONT_SANS}`
  const bindMeta =
    data.customScriptCount > 0
      ? `已绑定 ${data.boundKeyTotal} 个按键 · ${data.customScriptCount} 个自定义脚本`
      : `已绑定 ${data.boundKeyTotal} 个按键`
  ctx.fillText(bindMeta, pad + fullW - 20, botY + 30)
  ctx.textAlign = 'left'

  if (data.keybinds.length === 0) {
    ctx.fillStyle = '#64748b'
    ctx.font = `500 14px ${FONT_SANS}`
    ctx.fillText('暂未读取到核心按键绑定', pad + 20, botY + 84)
  } else {
    const cols = 4
    const innerPad = 20
    const cellGapX = 14
    const cellGapY = 12
    const cellW = (fullW - innerPad * 2 - cellGapX * (cols - 1)) / cols
    const cellH = 42
    const visible = data.keybinds.slice(0, 12)

    visible.forEach((kb, idx) => {
      const col = idx % cols
      const row = Math.floor(idx / cols)
      const cx = pad + innerPad + col * (cellW + cellGapX)
      const cy = botY + 46 + row * (cellH + cellGapY)

      fillCardPanel(
        ctx,
        cx,
        cy,
        cellW,
        cellH,
        8,
        'rgba(15, 23, 42, 0.56)',
        'rgba(255, 255, 255, 0.07)',
      )

      ctx.fillStyle = '#94a3b8'
      ctx.font = `500 13px ${FONT_SANS}`
      ctx.fillText(kb.label, cx + 12, cy + 26)

      const keyStr = kb.keys.join(' / ')
      ctx.textAlign = 'right'
      ctx.fillStyle = '#e0f2fe'
      ctx.font = `600 13px ${FONT_MONO}`
      ctx.fillText(truncateTextToWidth(ctx, keyStr, cellW - 96), cx + cellW - 12, cy + 26)
      ctx.textAlign = 'left'
    })
  }

  // 6. Subtle Footer
  const footY = H - 24
  ctx.fillStyle = '#64748b'
  ctx.font = `500 12px ${FONT_SANS}`
  ctx.fillText('由 CS2 配置备份与同步工具导出 · 仅含公开参数', pad, footY)

  ctx.textAlign = 'right'
  ctx.fillStyle = '#475569'
  ctx.font = `600 12px ${FONT_MONO}`
  ctx.fillText('CS2 Config Backup & Sync', W - pad, footY)
  ctx.textAlign = 'left'

  ctx.restore()
}
