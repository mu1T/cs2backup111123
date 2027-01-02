/**
 * 展示层格式化工具。
 * 这些函数被多处复用（按文件备份、编辑器文件列表、快照列表），
 * 抽出来是为了能被单测直接驱动，而不必挂载整个组件。
 */

/** 字节数 → 人类可读体积，例如 657 → "657 B"、1280 → "1.3 KB"。 */
export const formatSize = (bytes: number): string => {
  if (!bytes || bytes <= 0 || !Number.isFinite(bytes)) return '0 B'
  const k = 1024
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.min(Math.floor(Math.log(bytes) / Math.log(k)), sizes.length - 1)
  return `${parseFloat((bytes / Math.pow(k, i)).toFixed(1))} ${sizes[i]}`
}

/**
 * ISO 时间 → 相对日期文案。
 * 今天/昨天/近 30 天用相对说法，更早用绝对日期；无法解析时原样返回。
 */
export const formatDate = (iso: string, now: number = Date.now()): string => {
  if (!iso) return ''
  const d = new Date(iso)
  if (isNaN(d.getTime())) return iso
  const diffDays = Math.floor((now - d.getTime()) / 86400000)
  if (diffDays <= 0) return '今天'
  if (diffDays === 1) return '昨天'
  if (diffDays < 30) return `${diffDays} 天前`
  return d.toLocaleDateString('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit' })
}

/**
 * ISO 时间 → 相对耗时文案（刚刚 / N 分钟前 / N 小时前 / N 天前 / N 年前）。
 * 空值返回 emptyText（默认「从未备份」）；无法解析时原样返回。
 */
export const formatRelativeAge = (
  iso?: string | null,
  now: number = Date.now(),
  emptyText = '从未备份',
): string => {
  const trimmed = (iso || '').trim()
  if (!trimmed) return emptyText
  const d = new Date(trimmed)
  const ts = d.getTime()
  if (Number.isNaN(ts)) return trimmed

  const diffMs = now - ts
  if (diffMs < 60_000) return '刚刚'

  const diffMins = Math.floor(diffMs / 60_000)
  if (diffMins < 60) return `${diffMins} 分钟前`

  const diffHours = Math.floor(diffMs / 3_600_000)
  if (diffHours < 24) return `${diffHours} 小时前`

  const diffDays = Math.floor(diffMs / 86_400_000)
  if (diffDays < 365) return `${diffDays} 天前`

  return `${Math.floor(diffDays / 365)} 年前`
}

/**
 * 计算 ISO 时间距今的整天数（未来时间返回 0，空值或无效时间返回 null）。
 */
export const getAgeDays = (iso?: string | null, now: number = Date.now()): number | null => {
  const trimmed = (iso || '').trim()
  if (!trimmed) return null
  const ts = new Date(trimmed).getTime()
  if (Number.isNaN(ts)) return null
  return Math.max(0, Math.floor((now - ts) / 86_400_000))
}

/**
 * ISO 时间 → 本地精确日期时间字符串（用于 title 悬停和列表展示）。
 */
export const formatLocalDateTime = (iso?: string | null): string => {
  const trimmed = (iso || '').trim()
  if (!trimmed) return ''
  const d = new Date(trimmed)
  if (Number.isNaN(d.getTime())) return trimmed
  return d.toLocaleString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  })
}
