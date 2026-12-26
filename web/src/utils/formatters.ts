import { formatDateTime } from './format'

export function formatDate(sec?: number | null): string {
  const s = formatDateTime(sec)
  return s ? s.slice(0, 10) : ''
}

export function formatBytes(size?: number | null): string {
  const n = Number(size || 0)
  if (n <= 0) return '0 B'
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(2)} MB`
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`
}

export function statusLabel(status: string): string {
  return status === 'normal' ? '正常' : '隐藏'
}

export function formatFlags(flag?: string | null): string {
  if (!flag) return ''
  return flag
    .split(',')
    .map((f) => f.trim())
    .filter(Boolean)
    .map((f) => ({ hot: '热门', index: '首页', recommend: '推荐' }[f] || f))
    .join(' / ')
}
