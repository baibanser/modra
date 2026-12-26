// 会话桥：解耦 request.ts 与 Pinia store（避免循环依赖）。
// CSRF 令牌只来自 init/登录后重新 init 的响应，不读取任意响应头。
type UnauthorizedHandler = (message?: string) => void

let csrfToken = ''
let unauthorizedHandler: UnauthorizedHandler | null = null

export const sessionBridge = {
  getCsrf(): string {
    return csrfToken
  },
  setCsrf(token: string): void {
    csrfToken = token || ''
  },
  setUnauthorizedHandler(handler: UnauthorizedHandler | null): void {
    unauthorizedHandler = handler
  },
  triggerUnauthorized(message?: string): void {
    if (unauthorizedHandler) unauthorizedHandler(message)
  }
}
