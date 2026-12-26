import { describe, expect, it } from 'vitest'
import { defineComponent } from 'vue'
import type { MenuItem } from '@/api'
import { buildMenuRoutes, cachedNameOf, findMenuChain, firstLeafPath, flattenMenus, menuPath } from './menuRoute'
import { normalizeFixedpage, safeRedirect } from './format'

function menu(partial: Partial<MenuItem> & { name: string; title: string }): MenuItem {
  return {
    id: 1,
    pid: 0,
    icon: '',
    url: '',
    menutype: null,
    extend: '',
    py: '',
    pinyin: '',
    children: [],
    ...partial
  }
}

const fixture: MenuItem[] = [
  menu({ id: 1, name: 'dashboard', title: 'Dashboard', icon: 'fa fa-dashboard fa-fw' }),
  menu({
    id: 2,
    name: 'general',
    title: 'General',
    icon: 'fa fa-cogs fa-fw',
    children: [
      menu({ id: 6, pid: 2, name: 'general/config', title: 'Config', icon: 'fa fa-cog fa-fw' }),
      menu({ id: 7, pid: 2, name: 'general/attachment', title: 'Attachment' })
    ]
  })
]

describe('menuRoute', () => {
  it('生成叶子路由与父级重定向，dashboard 作为固定标签', () => {
    const Dummy = defineComponent({ template: '<div />' })
    const routes = buildMenuRoutes(fixture, () => Dummy, 'dashboard')

    const dashboard = routes.find((r) => r.path === '/dashboard')
    expect(dashboard).toBeTruthy()
    expect(dashboard?.name).toBe(cachedNameOf('dashboard'))
    expect(dashboard?.name).toBe('menu-dashboard')
    expect(dashboard?.meta?.affix).toBe(true)
    expect(dashboard?.meta?.title).toBe('Dashboard')

    const parent = routes.find((r) => r.path === '/general')
    expect(parent?.redirect).toBe('/general/config')

    const config = routes.find((r) => r.path === '/general/config')
    expect(config?.meta?.cachedName).toBe(cachedNameOf('general/config'))
    expect(config?.meta?.affix).toBe(false)
    expect(routes).toHaveLength(4)
  })

  it('路径/首叶子/链/扁平化工具函数', () => {
    expect(menuPath('auth/admin')).toBe('/auth/admin')
    expect(menuPath('/auth/admin/index')).toBe('/auth/admin')
    expect(menuPath('dashboard')).toBe('/dashboard')
    expect(firstLeafPath(fixture[1])).toBe('/general/config')
    expect(findMenuChain(fixture, 'general/config')).toEqual(['general', 'general/config'])
    expect(findMenuChain(fixture, 'not-exist')).toEqual([])
    expect(flattenMenus(fixture).map((f) => f.path)).toEqual(['/dashboard', '/general/config', '/general/attachment'])
  })

  it('登录后跳转只允许站内路径', () => {
    expect(safeRedirect('/general/config')).toBe('/general/config')
    expect(safeRedirect('//evil.com')).toBe('/')
    expect(safeRedirect('/\\evil.com')).toBe('/')
    expect(safeRedirect('/foo\\bar')).toBe('/')
    expect(safeRedirect('/foo\u0000bar')).toBe('/')
    expect(safeRedirect('/login?url=/dashboard')).toBe('/')
    expect(safeRedirect('https://evil.com')).toBe('/')
    expect(safeRedirect('')).toBe('/')
    expect(normalizeFixedpage('/dashboard')).toBe('dashboard')
    expect(normalizeFixedpage('')).toBe('dashboard')
  })
})
