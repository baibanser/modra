import { defineStore } from 'pinia'
import type { RouteLocationNormalizedLoaded } from 'vue-router'

export interface TabItem {
  path: string
  fullPath: string
  name: string
  title: string
  icon: string
  affix: boolean
  cachedName: string
}

interface TabsState {
  tabs: TabItem[]
  activePath: string
  refreshTicks: Record<string, number>
  loaded: boolean
}

const STORAGE_KEY = 'modra:tabs'

export const useTabsStore = defineStore('tabs', {
  state: (): TabsState => ({
    tabs: [],
    activePath: '',
    refreshTicks: {},
    loaded: false
  }),
  getters: {
    cachedNames(state): string[] {
      return Array.from(new Set(state.tabs.map((t) => t.cachedName).filter(Boolean)))
    }
  },
  actions: {
    load() {
      if (this.loaded) return
      this.loaded = true
      try {
        const raw = sessionStorage.getItem(STORAGE_KEY)
        if (raw) {
          const parsed = JSON.parse(raw) as TabItem[]
          if (Array.isArray(parsed)) {
            this.tabs = parsed.filter((t) => t && typeof t.fullPath === 'string' && typeof t.title === 'string')
          }
        }
      } catch {
        this.tabs = []
      }
    },
    persist() {
      try {
        sessionStorage.setItem(STORAGE_KEY, JSON.stringify(this.tabs))
      } catch {
        /* ignore */
      }
    },
    addRouteTab(route: RouteLocationNormalizedLoaded) {
      this.load()
      if (route.meta.tab === false || !route.meta.title) return
      const fullPath = route.fullPath
      let tab = this.tabs.find((t) => t.fullPath === fullPath)
      if (!tab) {
        tab = {
          path: route.path,
          fullPath,
          name: String(route.name ?? route.path),
          title: String(route.meta.title),
          icon: String(route.meta.icon ?? ''),
          affix: !!route.meta.affix,
          cachedName: String(route.meta.cachedName ?? route.name ?? route.path)
        }
        this.tabs.push(tab)
      } else {
        tab.title = String(route.meta.title)
        tab.icon = String(route.meta.icon ?? tab.icon)
      }
      this.activePath = fullPath
      this.persist()
    },
    activate(fullPath: string) {
      this.activePath = fullPath
    },
    // 关闭标签；返回需要跳转的目标路径（关闭的不是当前标签时返回 null）。
    closeTab(fullPath: string): string | null {
      const index = this.tabs.findIndex((t) => t.fullPath === fullPath)
      if (index < 0) return null
      const tab = this.tabs[index]
      if (tab.affix) return null
      this.tabs.splice(index, 1)
      delete this.refreshTicks[fullPath]
      let next: string | null = null
      if (this.activePath === fullPath) {
        const neighbor = this.tabs[index] || this.tabs[index - 1] || this.tabs[0]
        next = neighbor ? neighbor.fullPath : '/'
        this.activePath = next
      }
      this.persist()
      return next
    },
    closeOthers(fullPath: string) {
      this.tabs = this.tabs.filter((t) => t.affix || t.fullPath === fullPath)
      this.activePath = fullPath
      this.persist()
    },
    closeAll(): string {
      this.tabs = this.tabs.filter((t) => t.affix)
      const next = this.tabs[0]?.fullPath || '/'
      this.activePath = next
      this.persist()
      return next
    },
    refresh(fullPath: string) {
      this.refreshTicks[fullPath] = (this.refreshTicks[fullPath] || 0) + 1
    },
    clear() {
      this.tabs = []
      this.activePath = ''
      this.refreshTicks = {}
      this.loaded = true
      this.persist()
    }
  }
})
