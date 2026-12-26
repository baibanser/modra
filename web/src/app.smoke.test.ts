import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import App from './App.vue'
import router, { resetDynamicRoutes } from './router'
import request from './api/request'
import { useAuthStore } from './stores/auth'
import { useAppStore } from './stores/app'
import FaUpload from './components/FaUpload/index.vue'
import type { InitData } from './api'

function initData(overrides: Partial<InitData> = {}): InitData {
  return {
    csrf: 'csrf-smoke',
    logged_in: false,
    admin: null,
    is_super_admin: false,
    menus: [],
    rules: [],
    site: { fixedpage: 'dashboard', name: 'Modra Test' },
    layout: { skin: 'skin-black-blue', multiple_nav: false, multiple_tab: true, show_submenu: false, breadcrumb: false },
    captcha_enabled: false,
    app_debug: false,
    ...overrides
  }
}

function installAdapter(getInit: () => InitData) {
  request.defaults.adapter = (async (config: { url?: string }) => {
    const url = config.url || ''
    let data: unknown = null
    if (url === '/index/init') data = getInit()
    if (url === '/index/captcha') data = { id: 's1', img: 'data:image/png;base64,AA==' }
    return {
      data: { code: 1, msg: '', data, url: null, wait: 3 },
      status: 200,
      statusText: 'OK',
      headers: {},
      config
    }
  }) as never
}

beforeEach(() => {
  resetDynamicRoutes()
  document.body.className = ''
})

describe('app smoke', () => {
  it('未登录访问受保护地址会进入登录页', async () => {
    const current = initData()
    installAdapter(() => current)
    const pinia = createPinia()
    setActivePinia(pinia)
    const wrapper = mount(App, { global: { plugins: [pinia, router] } })
    await router.push('/dashboard')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/login')
    expect(router.currentRoute.value.query.url).toBe('/dashboard')
    expect(wrapper.text()).toContain('登 录')
    expect(wrapper.text()).toContain('保持会话')
    expect(wrapper.find('input[name="username"]').exists()).toBe(true)
    expect(wrapper.find('input[name="password"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('登录后渲染后台布局、动态路由与皮肤切换', async () => {
    document.head.innerHTML = '<link id="fa-skin-link" rel="stylesheet" href="/admin/fa-assets/css/skins/skin-black-blue.css">'
    const data = initData({
      logged_in: true,
      is_super_admin: true,
      admin: { id: 1, username: 'admin', nickname: 'Admin', avatar: '/assets/img/avatar.png', email: 'a@example.com' },
      rules: ['*'],
      menus: [
        {
          id: 1, pid: 0, name: 'dashboard', title: '控制台', icon: 'fa fa-dashboard fa-fw',
          url: '', menutype: null, extend: '', py: 'kzt', pinyin: 'kongzhitai', children: []
        }
      ]
    })
    installAdapter(() => data)
    const pinia = createPinia()
    setActivePinia(pinia)
    const auth = useAuthStore(pinia)
    auth.applyInit(data)
    const appStore = useAppStore(pinia)
    appStore.applyLayout(auth.layout)

    const wrapper = mount(App, { global: { plugins: [pinia, router] } })
    await router.push('/dashboard')
    await flushPromises()
    await vi.waitFor(() => {
      expect(wrapper.text()).toContain('控制台')
    }, { timeout: 3000 })

    expect(router.currentRoute.value.path).toBe('/dashboard')
    expect(wrapper.find('.main-header').exists()).toBe(true)
    expect(wrapper.find('.main-sidebar').exists()).toBe(true)
    expect(wrapper.find('.sidebar-menu').text()).toContain('控制台')
    expect(wrapper.find('.nav-addtabs').text()).toContain('控制台')
    expect(wrapper.find('.control-sidebar .modra-skins').findAll('.modra-skin')).toHaveLength(18)

    appStore.setSkin('skin-green')
    expect(document.body.classList.contains('skin-green')).toBe(true)
    const link = document.getElementById('fa-skin-link')
    expect(link?.getAttribute('href')).toContain('skin-green.css')
    wrapper.unmount()
  })
})

describe('FaUpload 使用 init 下发的上传配置', () => {
  it('按服务端 mimetype / maxsize / chunksize 校验并分片', async () => {
    const pinia = createPinia()
    setActivePinia(pinia)
    const auth = useAuthStore(pinia)
    auth.applyInit({
      ...initData(),
      upload: { maxsize: 10, mimetype: 'txt,png', chunking: true, chunksize: 4 }
    })
    const calls: FormData[] = []
    request.defaults.adapter = (async (config: { data?: unknown }) => {
      calls.push(config.data as FormData)
      return {
        data: { code: 1, msg: '', data: { url: '/uploads/a.txt' }, url: null, wait: 3 },
        status: 200, statusText: 'OK', headers: {}, config
      }
    }) as never

    const wrapper = mount(FaUpload, { global: { plugins: [pinia] } })
    const input = wrapper.find('input[type="file"]')
    expect(input.attributes('accept')).toBe('.txt,.png')

    // 超出 maxsize 的文件在前端被拦截，不发起请求
    Object.defineProperty(input.element, 'files', {
      value: [new File(['12345678901'], 'big.txt', { type: 'text/plain' })],
      configurable: true
    })
    await input.trigger('change')
    await flushPromises()
    expect(calls).toHaveLength(0)

    // 文件超过 chunksize 时按 chunksize 分片，末次为 merge
    Object.defineProperty(input.element, 'files', {
      value: [new File(['123456789'], 'a.txt', { type: 'text/plain' })],
      configurable: true
    })
    await input.trigger('change')
    await flushPromises()
    expect(calls).toHaveLength(4)
    expect(calls.slice(0, 3).map((fd) => (fd.get('file') as Blob).size)).toEqual([4, 4, 1])
    expect(calls[3].get('action')).toBe('merge')
    wrapper.unmount()
  })

  it('分片失败时调用 clean 清理临时分片', async () => {
    const pinia = createPinia()
    setActivePinia(pinia)
    const auth = useAuthStore(pinia)
    auth.applyInit({
      ...initData(),
      upload: { maxsize: 100, mimetype: 'txt', chunking: true, chunksize: 4 }
    })
    const calls: FormData[] = []
    request.defaults.adapter = (async (config: { data?: unknown }) => {
      calls.push(config.data as FormData)
      if (calls.length === 2) throw { response: { status: 500, data: {} } }
      return {
        data: { code: 1, msg: '', data: { url: '/uploads/a.txt' }, url: null, wait: 3 },
        status: 200, statusText: 'OK', headers: {}, config
      }
    }) as never

    const wrapper = mount(FaUpload, { global: { plugins: [pinia] } })
    const input = wrapper.find('input[type="file"]')
    Object.defineProperty(input.element, 'files', {
      value: [new File(['123456789'], 'a.txt', { type: 'text/plain' })],
      configurable: true
    })
    await input.trigger('change')
    await flushPromises()
    const clean = calls[calls.length - 1]
    expect(clean.get('action')).toBe('clean')
    expect(clean.get('chunkid')).toBe(calls[0].get('chunkid'))
    wrapper.unmount()
  })
})
