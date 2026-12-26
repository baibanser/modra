import axios, { type AxiosError, type AxiosResponse, type InternalAxiosRequestConfig } from 'axios'
import { sessionBridge } from './session'
import { toast } from '@/utils/toast'

// 后台接口统一前缀 /admin/api；Cookie 会话 + X-Csrf-Token（令牌只来自 init/登录后 init 响应）。
export class ApiError extends Error {
  code?: number
  field?: string
  data?: unknown
  status?: number

  constructor(message: string, opts: Partial<ApiError> = {}) {
    super(message)
    this.name = 'ApiError'
    this.code = opts.code
    this.field = opts.field
    this.data = opts.data
    this.status = opts.status
  }
}

const request = axios.create({
  baseURL: '/admin/api',
  timeout: 15000,
  withCredentials: true,
  headers: {
    'X-Requested-With': 'XMLHttpRequest'
  }
})

const lastSubmit = new Map<string, number>()

request.interceptors.request.use((config: InternalAxiosRequestConfig) => {
  const method = (config.method || 'get').toLowerCase()
  const headers = config.headers as unknown as Record<string, string | undefined>
  if (method === 'get' || method === 'head' || method === 'options') {
    // GET 附加时间戳防缓存；业务查询参数不受影响。
    config.params = { ...(config.params || {}), _t: Date.now() }
    return config
  }
  const token = sessionBridge.getCsrf()
  if (token) {
    if (typeof (config.headers as { set?: unknown }).set === 'function') {
      ;(config.headers as unknown as { set: (k: string, v: string) => void }).set('X-Csrf-Token', token)
    } else {
      headers['X-Csrf-Token'] = token
    }
  }
  // FormData（文件/分片上传）不做重复提交拦截，由上传组件的 loading 状态控制；
  // 放宽客户端超时（设为 0 由服务端限时），避免慢网大文件上传被全局 15s 超时中断。
  if (typeof FormData !== 'undefined' && config.data instanceof FormData) {
    config.timeout = 0
    return config
  }
  // 同一请求（方法+URL+参数）1 秒内只允许提交一次，避免重复点击。
  const signature = `${method}:${config.url}:${JSON.stringify(config.data ?? {})}`
  const now = Date.now()
  const prev = lastSubmit.get(signature)
  if (prev && now - prev < 1000) {
    return Promise.reject(new ApiError('请勿重复提交', { status: 0 }))
  }
  lastSubmit.set(signature, now)
  if (lastSubmit.size > 100) {
    for (const [key, ts] of lastSubmit) {
      if (now - ts > 5000) lastSubmit.delete(key)
    }
  }
  return config
})

request.interceptors.response.use(
  (response: AxiosResponse) => {
    const body = response.data
    if (body && typeof body === 'object' && 'code' in body) {
      const envelope = body as { code: number; msg?: string; data?: unknown; url?: string | null }
      if (envelope.code === 1) {
        response.data = envelope.data
        return response
      }
      const message = envelope.msg || '操作失败'
      const field =
        envelope.data && typeof envelope.data === 'object' && 'field' in (envelope.data as object)
          ? String((envelope.data as { field?: unknown }).field || '')
          : undefined
      const err = new ApiError(message, { code: 0, field, data: envelope.data })
      if (message === '请先登录' || envelope.url === '/admin/login') {
        sessionBridge.triggerUnauthorized(message)
      } else {
        toast.error(message)
      }
      return Promise.reject(err)
    }
    return response
  },
  (error: AxiosError) => {
    if (error instanceof ApiError) return Promise.reject(error)
    // 主动取消（如表格刷新/竞态中止旧请求）静默 reject，不弹错误提示。
    if ((error as { code?: string })?.code === 'ERR_CANCELED') return Promise.reject(error)
    if (error.response) {
      const status = error.response.status
      if (status === 401) {
        const message = '登录状态已失效，请重新登录'
        sessionBridge.triggerUnauthorized(message)
        return Promise.reject(new ApiError(message, { status }))
      }
      if (status === 403) {
        // 403 通常是 CSRF 令牌失效/被拒绝（见 RiseGo middleware.CSRF），不能据此清空登录态强制登出。
        const message = '请求被拒绝（令牌可能已失效），请刷新页面后重试'
        toast.error(message)
        return Promise.reject(new ApiError(message, { status }))
      }
      let message = '操作失败'
      if (status === 429) message = '请求过于频繁，请稍后再试'
      else if (status >= 500) message = '服务器内部错误'
      toast.error(message)
      return Promise.reject(new ApiError(message, { status }))
    }
    const message = error.code === 'ECONNABORTED' ? '请求超时，请稍后再试' : '网络异常，请检查网络连接'
    toast.error(message)
    return Promise.reject(new ApiError(message, { status: 0 }))
  }
)

export default request
