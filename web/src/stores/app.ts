import { defineStore } from 'pinia'
import { applySkin, DEFAULT_SKIN, isValidSkin } from '@/layout/skins'
import type { LayoutOptions } from '@/api'
import { getCookie, setCookie } from '@/utils/cookie'

const STORAGE_KEY = 'modra:app'

interface AppState {
  skin: string
  sidebarCollapsed: boolean
  controlSidebarOpen: boolean
  mobileOpen: boolean
  multipleNav: boolean
  multipleTab: boolean
  showSubmenu: boolean
  breadcrumb: boolean
}

function readBoolCookie(name: string): boolean | undefined {
  const value = getCookie(name)
  if (value === '') return undefined
  return value === '1' || value === 'true'
}

export const useAppStore = defineStore('app', {
  state: (): AppState => ({
    skin: DEFAULT_SKIN,
    sidebarCollapsed: false,
    controlSidebarOpen: false,
    mobileOpen: false,
    multipleNav: false,
    multipleTab: true,
    showSubmenu: false,
    breadcrumb: false
  }),
  actions: {
    // 按 init 下发的布局默认值初始化，并套用本地保存的偏好（localStorage + FastAdmin Cookie）。
    applyLayout(layout?: LayoutOptions) {
      let stored: Partial<AppState> = {}
      try {
        stored = JSON.parse(localStorage.getItem(STORAGE_KEY) || '{}') as Partial<AppState>
      } catch {
        stored = {}
      }
      const defaults = layout || { skin: DEFAULT_SKIN, multiple_nav: false, multiple_tab: true, show_submenu: false, breadcrumb: false }
      const cookieSkin = getCookie('adminskin')
      const skin = stored.skin || cookieSkin || defaults.skin || DEFAULT_SKIN
      this.skin = isValidSkin(skin) ? skin : DEFAULT_SKIN
      this.multipleNav = stored.multipleNav ?? readBoolCookie('multiplenav') ?? defaults.multiple_nav
      this.multipleTab = stored.multipleTab ?? readBoolCookie('multipletab') ?? defaults.multiple_tab
      this.showSubmenu = stored.showSubmenu ?? readBoolCookie('show_submenu') ?? defaults.show_submenu
      this.breadcrumb = stored.breadcrumb ?? defaults.breadcrumb
      if (typeof stored.sidebarCollapsed === 'boolean') this.sidebarCollapsed = stored.sidebarCollapsed
      this.persist()
      this.syncBody()
    },
    persist() {
      try {
        localStorage.setItem(
          STORAGE_KEY,
          JSON.stringify({
            skin: this.skin,
            sidebarCollapsed: this.sidebarCollapsed,
            multipleNav: this.multipleNav,
            multipleTab: this.multipleTab,
            showSubmenu: this.showSubmenu,
            breadcrumb: this.breadcrumb
          })
        )
      } catch {
        /* localStorage 不可用时忽略 */
      }
      setCookie('adminskin', this.skin)
      setCookie('multiplenav', this.multipleNav ? '1' : '0')
      setCookie('multipletab', this.multipleTab ? '1' : '0')
      setCookie('show_submenu', this.showSubmenu ? '1' : '0')
    },
    syncBody() {
      if (typeof document === 'undefined') return
      applySkin(this.skin)
      document.body.classList.toggle('sidebar-collapse', this.sidebarCollapsed)
      document.body.classList.toggle('control-sidebar-open', this.controlSidebarOpen)
      document.body.classList.toggle('sidebar-open', this.mobileOpen)
      document.body.classList.toggle('multiplenav', this.multipleNav)
      document.body.classList.toggle('multipletab', this.multipleTab)
    },
    setSkin(name: string) {
      if (!isValidSkin(name)) return
      this.skin = name
      this.persist()
      this.syncBody()
    },
    toggleSidebar() {
      this.sidebarCollapsed = !this.sidebarCollapsed
      this.persist()
      this.syncBody()
    },
    setSidebarCollapsed(value: boolean) {
      this.sidebarCollapsed = value
      this.persist()
      this.syncBody()
    },
    toggleControlSidebar() {
      this.controlSidebarOpen = !this.controlSidebarOpen
      this.syncBody()
    },
    openMobile() {
      this.mobileOpen = true
      this.syncBody()
    },
    closeMobile() {
      this.mobileOpen = false
      this.syncBody()
    },
    setOption(key: 'multipleNav' | 'multipleTab' | 'showSubmenu' | 'breadcrumb' | 'sidebarCollapsed', value: boolean) {
      this[key] = value
      this.persist()
      this.syncBody()
    }
  }
})
