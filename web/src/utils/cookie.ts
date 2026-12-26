export function getCookie(name: string): string {
  if (typeof document === 'undefined') return ''
  const parts = document.cookie ? document.cookie.split('; ') : []
  for (const part of parts) {
    const idx = part.indexOf('=')
    if (idx < 0) continue
    if (part.slice(0, idx) === name) {
      return decodeURIComponent(part.slice(idx + 1))
    }
  }
  return ''
}

export function setCookie(name: string, value: string, days = 365): void {
  if (typeof document === 'undefined') return
  const expires = new Date(Date.now() + days * 24 * 3600 * 1000).toUTCString()
  document.cookie = `${name}=${encodeURIComponent(value)}; expires=${expires}; path=/; SameSite=Lax`
}
