import { test, expect } from '@playwright/test'
import path from 'node:path'
import fs from 'node:fs'
import { login, openMenu } from './helpers'
import { SKINS, DEFAULT_SKIN } from '../src/layout/skins'

const skinsDir = path.resolve(process.cwd(), '../docs/screenshots/skins')
fs.mkdirSync(skinsDir, { recursive: true })

test.describe('皮肤与布局走查', () => {
  test('18 套皮肤切换与持久化', async ({ page }) => {
    await login(page)
    await page.click('a[title="右侧控制栏"]')
    await expect(page.locator('body')).toHaveClass(/control-sidebar-open/)
    const items = page.locator('.modra-skin')
    await expect(items).toHaveCount(18)
    expect(SKINS).toHaveLength(18)

    for (const skin of SKINS) {
      const item = page.locator(`.modra-skin[title="${skin.label}"]`)
      await item.click()
      await expect(page.locator('#fa-skin-link')).toHaveAttribute('href', `/admin/fa-assets/css/skins/${skin.name}.css`)
      const classes = await page.locator('body').getAttribute('class')
      expect(classes).toContain(skin.name)
      const skinClasses = (classes || '').split(/\s+/).filter((c) => c.startsWith('skin-'))
      expect(skinClasses).toEqual([skin.name])
      expect(await item.evaluate((el) => el.classList.contains('active'))).toBe(true)
      await page.screenshot({ path: path.join(skinsDir, `${skin.name}.png`) })
    }
    // 刷新后保持最后一套皮肤
    const last = SKINS[SKINS.length - 1]
    await page.reload()
    await expect(page.locator('.main-sidebar')).toBeVisible()
    await expect(page.locator('#fa-skin-link')).toHaveAttribute('href', `/admin/fa-assets/css/skins/${last.name}.css`)
    expect(await page.locator('body').getAttribute('class')).toContain(last.name)
    // 恢复默认皮肤
    await page.click('a[title="右侧控制栏"]')
    await page.locator(`.modra-skin[title="${SKINS.find((s) => s.name === DEFAULT_SKIN)?.label}"]`).click()
    await expect(page.locator('#fa-skin-link')).toHaveAttribute('href', `/admin/fa-assets/css/skins/${DEFAULT_SKIN}.css`)
  })

  test('侧栏折叠、多标签右键菜单与菜单搜索', async ({ page }) => {
    await login(page)
    // 折叠
    await page.click('.sidebar-toggle')
    await expect(page.locator('body')).toHaveClass(/sidebar-collapse/)
    await page.click('.sidebar-toggle')
    await expect(page.locator('body')).not.toHaveClass(/sidebar-collapse/)

    // 多标签
    await openMenu(page, '常规管理', '系统配置')
    await expect(page).toHaveURL(/\/admin\/general\/config/)
    await expect(page.locator('.nav-addtabs')).toContainText('系统配置')
    await openMenu(page, '常规管理', '附件管理')
    await expect(page.locator('.nav-addtabs')).toContainText('附件管理')
    await expect(page.locator('.nav-addtabs')).toContainText('系统配置')
    // 关闭系统配置标签
    const configTab = page.locator('.modra-addtabs__item', { hasText: '系统配置' })
    await configTab.locator('.modra-addtabs__close').click()
    await expect(page.locator('.modra-addtabs__item', { hasText: '系统配置' })).toHaveCount(0)
    // 右键菜单
    await page.locator('.modra-addtabs__item', { hasText: '附件管理' }).click({ button: 'right' })
    await expect(page.locator('.modra-tab-context')).toBeVisible()
    await expect(page.locator('.modra-tab-context')).toContainText('刷新当前')
    await page.keyboard.press('Escape')
    await page.mouse.click(700, 600)

    // 菜单搜索（匹配拼音首字母 xtpz）
    const search = page.locator('.sidebar-form input')
    await search.fill('xtpz')
    await expect(page.locator('.modra-menu-search li a').first()).toBeVisible()
    await page.locator('.modra-menu-search li a').first().click()
    await expect(page).toHaveURL(/\/admin\/general\/config/)

    // 多级导航：顶栏一级菜单、侧栏仅显示当前一级菜单的子菜单、页签移到第二导航条
    await page.click('a[title="右侧控制栏"]')
    const multiNav = page.locator('.control-sidebar label', { hasText: '多级导航' }).locator('input[type="checkbox"]')
    await multiNav.check()
    await expect(page.locator('body')).toHaveClass(/multiplenav/)
    await expect(page.locator('.modra-topnav')).toBeVisible()
    await expect(page.locator('.modra-topnav__item.active')).toContainText('常规管理')
    await expect(page.locator('#secondnav')).toBeVisible()
    await expect(page.locator('#secondnav .nav-addtabs')).toContainText('系统配置')
    await expect(page.locator('.sidebar-menu')).toContainText('系统配置')
    await expect(page.locator('.sidebar-menu')).not.toContainText('控制台')
    await page.locator('.modra-topnav__item', { hasText: '权限管理' }).locator('a').click()
    await expect(page).toHaveURL(/\/admin\/auth\/admin/)
    await expect(page.locator('.modra-topnav__item.active')).toContainText('权限管理')
    await expect(page.locator('.sidebar-menu')).toContainText('管理员管理')
    await expect(page.locator('.sidebar-menu')).not.toContainText('系统配置')
    await multiNav.uncheck()
    await expect(page.locator('body')).not.toHaveClass(/multiplenav/)
    await expect(page.locator('#secondnav')).toHaveCount(0)
    await expect(page.locator('.main-header .nav-addtabs')).toContainText('管理员管理')
    await expect(page.locator('.sidebar-menu')).toContainText('控制台')
    await page.click('a[title="右侧控制栏"]')
  })

  test('窄屏（<768px）抽屉侧栏', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    await login(page)
    await page.click('.main-header .sidebar-toggle')
    await expect(page.locator('body')).toHaveClass(/sidebar-open/)
    await expect(page.locator('.modra-sidebar-mask')).toBeVisible()
    await page.locator('.modra-sidebar-mask').click({ position: { x: 350, y: 400 } })
    await expect(page.locator('body')).not.toHaveClass(/sidebar-open/)
  })
})
