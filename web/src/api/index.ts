import request from './request'

export interface MenuItem {
  id: number
  pid: number
  name: string
  title: string
  icon: string
  url: string
  menutype: string | null
  extend: string
  py: string
  pinyin: string
  children: MenuItem[]
}

export interface AdminInfo {
  id: number
  username: string
  nickname: string
  avatar: string
  email: string
  group_ids?: number[]
}

export interface LayoutOptions {
  skin: string
  multiple_nav: boolean
  multiple_tab: boolean
  show_submenu: boolean
  breadcrumb: boolean
}

export interface UploadOptions {
  maxsize: number
  mimetype: string
  chunking: boolean
  chunksize: number
}

export interface InitData {
  csrf: string
  logged_in: boolean
  admin: AdminInfo | null
  is_super_admin: boolean
  menus: MenuItem[]
  rules: string[]
  site: Record<string, string>
  layout: LayoutOptions
  upload?: UploadOptions
  captcha_enabled: boolean
  app_debug: boolean
}

export interface LoginPayload {
  username: string
  password: string
  captcha?: string
  keeplogin?: number
}

export interface LoginResult {
  url: string
  id: number
  username: string
  avatar: string
}

export interface CaptchaResult {
  id: string
  img: string
}

export function fetchInit(): Promise<InitData> {
  return request.get('/index/init').then((res) => res.data as InitData)
}

export function login(payload: LoginPayload): Promise<LoginResult> {
  return request.post('/index/login', payload).then((res) => res.data as LoginResult)
}

export function fetchCaptcha(): Promise<CaptchaResult> {
  return request.get('/index/captcha').then((res) => res.data as CaptchaResult)
}

export function logout(): Promise<null> {
  return request.post('/index/logout').then((res) => res.data as null)
}

export interface RefreshMenuResult {
  menus: MenuItem[]
  rules: string[]
}

export function refreshMenu(): Promise<RefreshMenuResult> {
  return request.post('/index/refreshmenu').then((res) => res.data as RefreshMenuResult)
}
