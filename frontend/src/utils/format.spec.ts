import { describe, it, expect } from 'vitest'
import { formatSize, formatDate, formatRelativeAge, getAgeDays, formatLocalDateTime } from './format'

describe('formatSize', () => {
  it('把 0 与非法值显示为 0 B', () => {
    expect(formatSize(0)).toBe('0 B')
    expect(formatSize(-5)).toBe('0 B')
    expect(formatSize(NaN)).toBe('0 B')
  })

  it('按 1024 进制换算并保留一位小数', () => {
    expect(formatSize(657)).toBe('657 B')
    expect(formatSize(1024)).toBe('1 KB')
    expect(formatSize(1536)).toBe('1.5 KB')
    expect(formatSize(1024 * 1024 * 2.5)).toBe('2.5 MB')
  })
})

describe('formatDate', () => {
  const now = new Date('2026-11-05T12:00:00Z').getTime()
  const daysAgo = (n: number) => new Date(now - n * 86400000).toISOString()

  it('空值与非法日期原样返回', () => {
    expect(formatDate('', now)).toBe('')
    expect(formatDate('不是日期', now)).toBe('不是日期')
  })

  it('今天与昨天用相对说法', () => {
    expect(formatDate(daysAgo(0), now)).toBe('今天')
    expect(formatDate(daysAgo(1), now)).toBe('昨天')
  })

  it('近 30 天用「N 天前」', () => {
    expect(formatDate(daysAgo(2), now)).toBe('2 天前')
    expect(formatDate(daysAgo(29), now)).toBe('29 天前')
  })

  it('超过 30 天回落到绝对日期', () => {
    const result = formatDate(daysAgo(60), now)
    expect(result).not.toContain('天前')
    expect(result).toMatch(/\d{4}/)
  })
})

describe('formatRelativeAge', () => {
  const now = new Date('2026-11-05T12:00:00Z').getTime()
  const ago = (ms: number) => new Date(now - ms).toISOString()

  it('空值返回默认「从未备份」，非法字符串原样返回', () => {
    expect(formatRelativeAge('', now)).toBe('从未备份')
    expect(formatRelativeAge(undefined, now)).toBe('从未备份')
    expect(formatRelativeAge('   ', now, '还没备份过')).toBe('还没备份过')
    expect(formatRelativeAge('bad-date', now)).toBe('bad-date')
  })

  it('1 分钟以内与未来时间返回「刚刚」', () => {
    expect(formatRelativeAge(ago(0), now)).toBe('刚刚')
    expect(formatRelativeAge(ago(59_000), now)).toBe('刚刚')
    expect(formatRelativeAge(new Date(now + 60_000).toISOString(), now)).toBe('刚刚')
  })

  it('分钟、小时、天、年分层格式化', () => {
    expect(formatRelativeAge(ago(60_000), now)).toBe('1 分钟前')
    expect(formatRelativeAge(ago(45 * 60_000), now)).toBe('45 分钟前')
    expect(formatRelativeAge(ago(3 * 3_600_000), now)).toBe('3 小时前')
    expect(formatRelativeAge(ago(2 * 86_400_000), now)).toBe('2 天前')
    expect(formatRelativeAge(ago(400 * 86_400_000), now)).toBe('1 年前')
  })
})

describe('getAgeDays & formatLocalDateTime', () => {
  const now = new Date('2026-11-05T12:00:00Z').getTime()

  it('计算距今天数并对空值/非法值返回 null', () => {
    expect(getAgeDays('', now)).toBeNull()
    expect(getAgeDays('invalid', now)).toBeNull()
    expect(getAgeDays(new Date(now + 3600_000).toISOString(), now)).toBe(0)
    expect(getAgeDays(new Date(now - 15 * 86_400_000).toISOString(), now)).toBe(15)
  })

  it('本地精确时间格式化包含年份与时分', () => {
    expect(formatLocalDateTime('')).toBe('')
    expect(formatLocalDateTime('not-a-date')).toBe('not-a-date')
    const formatted = formatLocalDateTime('2026-11-05T12:34:56Z')
    expect(formatted).toContain('2026')
    expect(formatted).toMatch(/\d{2}:\d{2}/)
  })
})
