import { describe, expect, it } from 'vitest'
import { formatBytes, formatDate, formatFlags, statusLabel } from './formatters'

describe('formatters', () => {
  it('formatBytes 单位换算', () => {
    expect(formatBytes(0)).toBe('0 B')
    expect(formatBytes(512)).toBe('512 B')
    expect(formatBytes(2048)).toBe('2.0 KB')
    expect(formatBytes(5 * 1024 * 1024)).toBe('5.00 MB')
  })
  it('状态/标志文案', () => {
    expect(statusLabel('normal')).toBe('正常')
    expect(statusLabel('hidden')).toBe('隐藏')
    expect(formatFlags('hot,index,recommend')).toBe('热门 / 首页 / 推荐')
    expect(formatFlags('')).toBe('')
  })
  it('formatDate 截取日期', () => {
    const ts = Math.floor(new Date(2026, 0, 2, 10, 20, 30).getTime() / 1000)
    expect(formatDate(ts)).toBe('2026-01-02')
    expect(formatDate(null)).toBe('')
  })
})
