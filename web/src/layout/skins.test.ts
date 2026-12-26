import { describe, expect, it } from 'vitest'
import { applySkin, DEFAULT_SKIN, isValidSkin, SKINS, SKIN_NAMES } from './skins'

describe('skins', () => {
  it('提供 18 套唯一皮肤（不含 _all-skins）', () => {
    expect(SKINS).toHaveLength(18)
    expect(new Set(SKIN_NAMES).size).toBe(18)
    expect(SKIN_NAMES).not.toContain('_all-skins')
    expect(isValidSkin(DEFAULT_SKIN)).toBe(true)
    expect(isValidSkin('skin-not-exists')).toBe(false)
  })

  it('切换皮肤只替换 link href 与 body skin-* 类', () => {
    document.head.innerHTML = '<link id="fa-skin-link" rel="stylesheet" href="/admin/fa-assets/css/skins/skin-black-blue.css">'
    document.body.className = 'hold-transition sidebar-mini skin-black-blue'

    applySkin('skin-green')

    const link = document.getElementById('fa-skin-link') as HTMLLinkElement
    expect(link.getAttribute('href')).toBe('/admin/fa-assets/css/skins/skin-green.css')
    expect(document.body.classList.contains('skin-green')).toBe(true)
    expect(document.body.classList.contains('skin-black-blue')).toBe(false)
    expect(document.body.classList.contains('sidebar-mini')).toBe(true)
    expect(document.body.classList.contains('hold-transition')).toBe(true)
  })

  it('非法皮肤名回退默认皮肤', () => {
    document.head.innerHTML = '<link id="fa-skin-link" rel="stylesheet" href="/x.css">'
    document.body.className = ''
    applySkin('skin-evil')
    const link = document.getElementById('fa-skin-link') as HTMLLinkElement
    expect(link.getAttribute('href')).toBe(`/admin/fa-assets/css/skins/${DEFAULT_SKIN}.css`)
    expect(document.body.classList.contains(DEFAULT_SKIN)).toBe(true)
  })
})
