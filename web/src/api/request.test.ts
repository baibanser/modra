import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import request from './request'
import { sessionBridge } from './session'

interface CapturedConfig {
  url?: string
  method?: string
  timeout?: number
  headers: Record<string, unknown> & { get?: (name: string) => unknown }
  params?: Record<string, unknown>
}

let captured: CapturedConfig[] = []
let envelope: Record<string, unknown> = { code: 1, msg: '', data: { ok: true }, url: null, wait: 3 }

function headerOf(config: CapturedConfig, name: string): unknown {
  const h = config.headers
  if (typeof h.get === 'function') return h.get(name)
  return h[name]
}

beforeEach(() => {
  captured = []
  envelope = { code: 1, msg: '', data: { ok: true }, url: null, wait: 3 }
  sessionBridge.setCsrf('')
  sessionBridge.setUnauthorizedHandler(null)
  request.defaults.adapter = (async (config: unknown) => {
    const cfg = config as CapturedConfig
    captured.push(cfg)
    return {
      data: envelope,
      status: 200,
      statusText: 'OK',
      headers: {},
      config
    }
  }) as never
})

afterEach(() => {
  sessionBridge.setUnauthorizedHandler(null)
})

describe('request 拦截器', () => {
  it('写请求携带 X-Csrf-Token 并解包 data', async () => {
    sessionBridge.setCsrf('tok-1')
    const res = await request.post('/unit-write-a', { a: 1 })
    expect(res.data).toEqual({ ok: true })
    const cfg = captured[captured.length - 1]
    expect(headerOf(cfg, 'X-Csrf-Token')).toBe('tok-1')
  })

  it('GET 请求不携带 CSRF，附加防缓存时间戳', async () => {
    sessionBridge.setCsrf('tok-2')
    await request.get('/unit-get-a', { params: { page: 2 } })
    const cfg = captured[captured.length - 1]
    expect(headerOf(cfg, 'X-Csrf-Token')).toBeUndefined()
    expect(cfg.params?.page).toBe(2)
    expect(typeof cfg.params?._t).toBe('number')
  })

  it('未设置令牌时不发送空的 X-Csrf-Token 头', async () => {
    await request.post('/unit-write-b', { b: 2 })
    const cfg = captured[captured.length - 1]
    expect(headerOf(cfg, 'X-Csrf-Token')).toBeUndefined()
  })

  it('1 秒内相同写请求只提交一次', async () => {
    await request.post('/unit-dup-a', { x: 1 })
    await expect(request.post('/unit-dup-a', { x: 1 })).rejects.toThrow('请勿重复提交')
    expect(captured.filter((c) => c.url === '/unit-dup-a')).toHaveLength(1)
  })

  it('FormData 上传放宽超时且不做重复提交拦截', async () => {
    const fd = new FormData()
    fd.append('file', new Blob(['x']), 'a.txt')
    await request.post('/unit-upload-a', fd)
    await request.post('/unit-upload-a', fd)
    const cfgs = captured.filter((c) => c.url === '/unit-upload-a')
    expect(cfgs).toHaveLength(2)
    expect(cfgs[0].timeout).toBe(0)
    expect(cfgs[1].timeout).toBe(0)
  })

  it('主动取消的请求静默 reject，不提示网络异常', async () => {
    request.defaults.adapter = (async () => {
      throw { code: 'ERR_CANCELED' }
    }) as never
    await expect(request.get('/unit-cancel-a')).rejects.toMatchObject({ code: 'ERR_CANCELED' })
  })

  it('普通写请求保持 15s 全局超时', async () => {
    await request.post('/unit-timeout-a', { x: 1 })
    const cfg = captured[captured.length - 1]
    expect(cfg.timeout).toBe(15000)
  })

  it('业务失败 code=0 时按文案 reject 并触发 toast 数据', async () => {
    envelope = { code: 0, msg: '密码错误', data: null, url: null, wait: 3 }
    await expect(request.post('/unit-fail-a', { x: 1 })).rejects.toMatchObject({ message: '密码错误', code: 0 })
  })

  it('未登录结构触发 unauthorized 回调（仅来自 init 的 csrf 不受影响）', async () => {
    let called = false
    let message = ''
    sessionBridge.setUnauthorizedHandler((m) => {
      called = true
      message = m || ''
    })
    envelope = { code: 0, msg: '请先登录', data: null, url: '/admin/login', wait: 3 }
    await expect(request.post('/unit-unauth-a', { x: 1 })).rejects.toMatchObject({ message: '请先登录' })
    expect(called).toBe(true)
    expect(message).toBe('请先登录')
  })

  it('HTTP 403 不触发未登录回调，仅提示令牌失效并 reject', async () => {
    let called = false
    sessionBridge.setUnauthorizedHandler(() => {
      called = true
    })
    request.defaults.adapter = (async () => {
      throw { response: { status: 403, data: {} } }
    }) as never
    await expect(request.post('/unit-403-a', { x: 1 })).rejects.toMatchObject({ status: 403 })
    expect(called).toBe(false)
  })

  it('HTTP 401 触发未登录回调', async () => {
    let called = false
    sessionBridge.setUnauthorizedHandler(() => {
      called = true
    })
    request.defaults.adapter = (async () => {
      throw { response: { status: 401, data: {} } }
    }) as never
    await expect(request.post('/unit-401-a', { x: 1 })).rejects.toMatchObject({ status: 401 })
    expect(called).toBe(true)
  })

  it('字段错误携带 field 供表单定位', async () => {
    envelope = { code: 0, msg: 'username 不能为空', data: { field: 'username' }, url: null, wait: 3 }
    await expect(request.post('/unit-field-a', { x: 1 })).rejects.toMatchObject({
      message: 'username 不能为空',
      field: 'username'
    })
  })
})
