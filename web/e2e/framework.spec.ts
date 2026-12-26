import { test, expect } from '@playwright/test'
import { login, openMenu } from './helpers'

test.describe('后台框架', () => {
  test('仪表盘卡片与图表渲染', async ({ page }) => {
    await login(page)
    await expect(page.locator('.modra-dashboard .sm-st')).toHaveCount(4)
    await expect(page.locator('.modra-dashboard__chart canvas').first()).toBeVisible({ timeout: 15000 })
    await expect(page.locator('.modra-dashboard')).toContainText('数据库统计')
    await page.locator('#echart').click()
    await expect(page.locator('.modra-dashboard .sm-st').first()).toBeVisible()
  })

  test('菜单导航、多标签与页面关键元素', async ({ page }) => {
    await login(page)
    await openMenu(page, '常规管理', '系统配置')
    await expect(page.locator('.modra-config-tabs')).toBeVisible()
    await openMenu(page, '权限管理', '管理员管理')
    await expect(page.locator('.modra-table__toolbar .btn-add')).toBeVisible()
    // 管理员/角色组列表无批量操作按钮
    await expect(page.locator('.modra-table__toolbar')).not.toContainText('批量')
    await openMenu(page, '权限管理', '角色组')
    await expect(page.locator('.modra-table tbody tr').first()).toBeVisible()
    await expect(page.locator('.modra-table__toolbar')).not.toContainText('批量')
    // 规则树与配置页
    await openMenu(page, '权限管理', '菜单规则')
    await expect(page.locator('.modra-table tbody tr').first()).toBeVisible()
    await expect(page.locator('.modra-table__toolbar')).toContainText('更多')
    // 多标签保留
    await expect(page.locator('.nav-addtabs')).toContainText('系统配置')
    await expect(page.locator('.nav-addtabs')).toContainText('菜单规则')
  })

  test('列显示切换与客户端导出菜单', async ({ page }) => {
    await login(page)
    await openMenu(page, '权限管理', '管理员管理')
    await expect(page.locator('.modra-table tbody tr').first()).toBeVisible()
    // 列显示下拉
    await page.click('.modra-table__tools button[title="显示/隐藏列"]')
    await expect(page.locator('.modra-colpick')).toBeVisible()
    await expect(page.locator('.modra-colpick .checkbox').first()).toBeVisible()
    await page.mouse.click(700, 600)
    // 导出下拉
    await page.click('.modra-export .dropdown-toggle')
    await expect(page.locator('.modra-export .dropdown-menu')).toBeVisible()
    await expect(page.locator('.modra-export .dropdown-menu')).toContainText('Excel (xlsx)')
    await expect(page.locator('.modra-export .dropdown-menu')).toContainText('CSV')
  })
})
