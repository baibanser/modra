import { defineStore } from 'pinia'
import {
  fetchInit,
  login as apiLogin,
  logout as apiLogout,
  refreshMenu as apiRefreshMenu,
  type AdminInfo,
  type InitData,
  type LayoutOptions,
  type LoginPayload,
  type UploadOptions,
  type LoginResult,
  type MenuItem
} from '@/api'
import { sessionBridge } from '@/api/session'

export const defaultLayout: LayoutOptions = {
  skin: 'skin-black-blue',
  multiple_nav: false,
  multiple_tab: true,
  show_submenu: false,
  breadcrumb: false
}

// 与 config/admin.yaml 的 upload 默认值对齐；init 下发后以服务端为准。
export const defaultUpload: UploadOptions = {
  maxsize: 10485760,
  mimetype: 'jpg,png,bmp,jpeg,gif,webp,zip,rar,wav,mp4,mp3,webm',
  chunking: false,
  chunksize: 2097152
}

interface AuthState {
  csrf: string
  admin: AdminInfo | null
  loggedIn: boolean
  isSuperAdmin: boolean
  rules: string[]
  menus: MenuItem[]
  site: Record<string, string>
  layout: LayoutOptions
  upload: UploadOptions
  captchaEnabled: boolean
  appDebug: boolean
  initialized: boolean
}

export const useAuthStore = defineStore('auth', {
  state: (): AuthState => ({
    csrf: '',
    admin: null,
    loggedIn: false,
    isSuperAdmin: false,
    rules: [],
    menus: [],
    site: {},
    layout: { ...defaultLayout },
    upload: { ...defaultUpload },
    captchaEnabled: true,
    appDebug: false,
    initialized: false
  }),
  actions: {
    applyInit(data: InitData) {
      this.csrf = data.csrf || ''
      this.loggedIn = !!data.logged_in
      this.admin = data.admin
      this.isSuperAdmin = !!data.is_super_admin
      this.rules = Array.isArray(data.rules) ? data.rules : []
      this.menus = Array.isArray(data.menus) ? data.menus : []
      this.site = data.site || {}
      this.layout = { ...defaultLayout, ...(data.layout || {}) }
      this.upload = { ...defaultUpload, ...(data.upload || {}) }
      this.captchaEnabled = data.captcha_enabled !== false
      this.appDebug = !!data.app_debug
      this.initialized = true
      sessionBridge.setCsrf(this.csrf)
    },
    async init(force = false): Promise<void> {
      if (this.initialized && !force) return
      const data = await fetchInit()
      this.applyInit(data)
    },
    async login(payload: LoginPayload): Promise<LoginResult> {
      const result = await apiLogin(payload)
      // 登录后会话可能轮换，重新 init 获取最新 csrf、管理员信息、菜单与权限。
      await this.init(true)
      return result
    },
    async logout(): Promise<void> {
      try {
        await apiLogout()
      } finally {
        this.reset()
      }
    },
    async refreshMenu(): Promise<void> {
      const data = await apiRefreshMenu()
      this.menus = data.menus || []
      this.rules = data.rules || []
    },
    hasAuth(node: string): boolean {
      if (this.isSuperAdmin || this.rules.includes('*')) return true
      return this.rules.includes((node || '').toLowerCase())
    },
    reset(): void {
      this.csrf = ''
      this.admin = null
      this.loggedIn = false
      this.isSuperAdmin = false
      this.rules = []
      this.menus = []
      this.layout = { ...defaultLayout }
      this.upload = { ...defaultUpload }
      this.initialized = false
      sessionBridge.setCsrf('')
    }
  }
})
