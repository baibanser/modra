import { beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { defaultUpload, useAuthStore } from './auth'
import { sessionBridge } from '@/api/session'

describe('auth store', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    sessionBridge.setCsrf('')
  })

  it('applyInit 写入 csrf/管理员/权限并同步会话桥', () => {
    const store = useAuthStore()
    store.applyInit({
      csrf: 'csrf-123',
      logged_in: true,
      admin: { id: 1, username: 'admin', nickname: 'Admin', avatar: '', email: '' },
      is_super_admin: false,
      menus: [],
      rules: ['auth/admin/index', 'Dashboard/Index'.toLowerCase()],
      site: { fixedpage: 'dashboard' },
      layout: { skin: 'skin-black-blue', multiple_nav: false, multiple_tab: true, show_submenu: false, breadcrumb: false },
      upload: { maxsize: 2048, mimetype: 'png', chunking: true, chunksize: 512 },
      captcha_enabled: true,
      app_debug: false
    })
    expect(store.upload).toEqual({ maxsize: 2048, mimetype: 'png', chunking: true, chunksize: 512 })
    expect(store.initialized).toBe(true)
    expect(store.loggedIn).toBe(true)
    expect(store.csrf).toBe('csrf-123')
    expect(sessionBridge.getCsrf()).toBe('csrf-123')
    expect(store.hasAuth('auth/admin/index')).toBe(true)
    expect(store.hasAuth('auth/admin/add')).toBe(false)
  })

  it('超管放行全部节点，rules 含 * 同样放行', () => {
    const store = useAuthStore()
    store.isSuperAdmin = true
    expect(store.hasAuth('anything')).toBe(true)
    store.isSuperAdmin = false
    store.rules = ['*']
    expect(store.hasAuth('anything')).toBe(true)
    store.rules = []
    expect(store.hasAuth('anything')).toBe(false)
  })

  it('reset 清理登录态与 csrf', () => {
    const store = useAuthStore()
    store.rules = ['auth/admin/index']
    store.loggedIn = true
    store.initialized = true
    sessionBridge.setCsrf('abc')
    store.reset()
    expect(store.loggedIn).toBe(false)
    expect(store.rules).toEqual([])
    expect(store.initialized).toBe(false)
    expect(store.csrf).toBe('')
    expect(sessionBridge.getCsrf()).toBe('')
    expect(store.upload).toEqual(defaultUpload)
  })
})
