import { defineComponent, h, type Component } from 'vue'
import type { RouteRecordRaw } from 'vue-router'
import type { MenuItem } from '@/api'

export type ViewResolver = (name: string) => Component

// 菜单 name -> 路由路径（/auth/admin -> /auth/admin；去掉末尾 /index）。
export function menuPath(name: string): string {
  const clean = (name || '').trim().replace(/^\/+/, '').replace(/\/index$/, '')
  return '/' + clean
}

// 取菜单子树中的第一个叶子路径（父菜单点击/重定向目标）。
export function firstLeafPath(menu: MenuItem): string {
  const children = menu.children || []
  if (!children.length) return menuPath(menu.name)
  return firstLeafPath(children[0])
}

// cachedName 用作 keep-alive include 的组件名（必须是合法且稳定的组件名）。
export function cachedNameOf(name: string): string {
  return 'menu-' + name.replace(/[^a-zA-Z0-9]/g, '-')
}

function leafRoute(menu: MenuItem, resolve: ViewResolver, fixedpage: string): RouteRecordRaw {
  const cachedName = cachedNameOf(menu.name)
  const view = resolve(menu.name)
  const wrapper = defineComponent({
    name: cachedName,
    setup() {
      return () => h(view)
    }
  })
  return {
    path: menuPath(menu.name),
    name: cachedName,
    component: wrapper,
    meta: {
      title: menu.title,
      icon: menu.icon,
      menuName: menu.name,
      affix: menu.name === fixedpage,
      cachedName,
      tab: true
    }
  }
}

// 把后端菜单树展开为 Layout 子路由：
// 父菜单生成重定向到第一个叶子；叶子生成带命名包装组件的路由（支持 keep-alive include）。
export function buildMenuRoutes(menus: MenuItem[], resolve: ViewResolver, fixedpage = 'dashboard'): RouteRecordRaw[] {
  const out: RouteRecordRaw[] = []
  const walk = (menu: MenuItem) => {
    const children = menu.children || []
    if (children.length) {
      const path = menuPath(menu.name)
      out.push({
        path,
        name: `parent-${menu.name.replace(/[^a-zA-Z0-9]/g, '-')}`,
        redirect: firstLeafPath(menu),
        meta: { title: menu.title, tab: false }
      })
      children.forEach(walk)
      return
    }
    out.push(leafRoute(menu, resolve, fixedpage))
  }
  menus.forEach(walk)
  return out
}

// 在菜单树中查找指定 name 的祖先 path 列表（用于侧栏展开）。
export function findMenuChain(menus: MenuItem[], targetName: string, chain: string[] = []): string[] {
  for (const menu of menus) {
    if (menu.name === targetName) return [...chain, menu.name]
    if (menu.children?.length) {
      const found = findMenuChain(menu.children, targetName, [...chain, menu.name])
      if (found.length) return found
    }
  }
  return []
}

export interface FlatMenu {
  menu: MenuItem
  path: string
}

// 扁平化叶子菜单（侧栏搜索用）。
export function flattenMenus(menus: MenuItem[]): FlatMenu[] {
  const out: FlatMenu[] = []
  const walk = (items: MenuItem[]) => {
    for (const item of items) {
      if (item.children?.length) walk(item.children)
      else out.push({ menu: item, path: menuPath(item.name) })
    }
  }
  walk(menus)
  return out
}
