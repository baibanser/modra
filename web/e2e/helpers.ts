import { expect, type Page } from '@playwright/test'

export const ADMIN_USER = 'admin'
export const ADMIN_PASS = 'Admin@123456'

export function unique(prefix: string): string {
  return `${prefix}_${Date.now().toString(36)}_${Math.floor(Math.random() * 100000)}`
}

export async function login(page: Page, username = ADMIN_USER, password = ADMIN_PASS): Promise<void> {
  if (!page.url().includes('/login')) {
    await page.goto('/admin/login')
  }
  await page.fill('input[name="username"]', username)
  await page.fill('input[name="password"]', password)
  await page.click('button[type="submit"]')
  await expect(page.locator('.main-sidebar')).toBeVisible({ timeout: 20000 })
  await page.waitForLoadState('networkidle').catch(() => {})
}

export async function logout(page: Page): Promise<void> {
  await page.goto('/admin/dashboard')
  await page.click('.user-menu .dropdown-toggle')
  await page.click('text=退出登录')
  await expect(page.locator('input[name="username"]')).toBeVisible({ timeout: 15000 })
}

export async function openMenu(page: Page, groupTitle: string, childTitle: string): Promise<void> {
  // 多级导航（layout.multiple_nav=true）时一级分组在顶栏 TopNav，先点顶栏分组让其子菜单进入侧栏。
  const topLink = page.locator('.modra-topnav a', { hasText: groupTitle }).first()
  if ((await topLink.count()) > 0) {
    await topLink.click()
  }
  const group = page.locator('.sidebar-menu > li.treeview', { hasText: groupTitle }).first()
  if ((await group.count()) > 0) {
    const isOpen = await group.evaluate((el) => el.classList.contains('menu-open'))
    if (!isOpen) await group.locator('> a').click()
  }
  const link = page.locator('.sidebar-menu a', { hasText: childTitle }).first()
  await link.click()
  await page.waitForLoadState('networkidle').catch(() => {})
}

export async function waitTable(page: Page): Promise<void> {
  await expect(page.locator('.modra-table table tbody tr').first()).toBeVisible({ timeout: 15000 })
}

export function shortUser(prefix = 'e2e'): string {
  return `${prefix}${Date.now().toString(36).slice(-6)}${Math.floor(Math.random() * 90 + 10)}`
}
