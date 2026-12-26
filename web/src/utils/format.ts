// FastAdmin 种子/配置中图片路径为 /assets/img/xxx，复用资产实际托管在 /admin/fa-assets/ 下。
export function assetUrl(url: string): string {
  if (!url) return ''
  if (url.startsWith('/assets/')) {
    return '/admin/fa-assets/' + url.slice('/assets/'.length)
  }
  return url
}

export function firstChars(text: string, n = 4): string {
  return Array.from(text || '').slice(0, n).join('')
}

export function normalizeFixedpage(fixedpage?: string): string {
  const raw = (fixedpage || 'dashboard').trim()
  return raw.replace(/^\/+/, '').replace(/^admin\//, '') || 'dashboard'
}

// 只允许站内相对路径，防止登录后开放重定向（如 //evil.com 或 http://...）。
export function safeRedirect(target?: string | null): string {
  if (!target) return '/'
  if (!target.startsWith('/') || target.startsWith('//')) return '/'
  if (target.includes('\\') || /[\u0000-\u001f\u007f]/.test(target)) return '/'
  if (target.startsWith('/login')) return '/'
  return target
}

export function formatDateTime(sec?: number | null): string {
  if (sec === null || sec === undefined || sec <= 0) return ''
  const d = new Date(sec * 1000)
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}
