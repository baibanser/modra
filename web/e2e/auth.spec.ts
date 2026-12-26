import { test, expect } from '@playwright/test'
import { ADMIN_PASS, ADMIN_USER, login } from './helpers'

test.describe('登录与会话', () => {
  test('登录页元素与错误密码提示', async ({ page }) => {
    await page.goto('/admin/login')
    await expect(page.locator('.login-screen .well')).toBeVisible()
    await expect(page.locator('.glyphicon-user')).toBeVisible()
    await expect(page.locator('.glyphicon-lock')).toBeVisible()
    await page.fill('input[name="username"]', ADMIN_USER)
    await page.fill('input[name="password"]', 'wrong-password')
    await page.click('button[type="submit"]')
    await expect(page.locator('#errtips')).toContainText('密码错误')
    await expect(page).toHaveURL(/\/admin\/login/)
  })

  test('成功登录进入仪表盘，退出后受保护页跳登录且 Toast 位于右上', async ({ page }) => {
    await login(page)
    await expect(page).toHaveURL(/\/admin\/dashboard/)
    await expect(page.locator('.modra-dashboard .sm-st')).toHaveCount(4)
    // 退出
    await page.click('.user-menu .dropdown-toggle')
    await page.click('text=退出登录')
    await expect(page.locator('input[name="username"]')).toBeVisible()
    await expect(page.locator('#toast-container')).toHaveClass(/toast-top-right/)
    // 退出后访问受保护页
    await page.goto('/admin/auth/admin')
    await expect(page).toHaveURL(/\/admin\/login\?url=/)
    await expect(page.locator('input[name="username"]')).toBeVisible()
  })

  test('登录后的 url 参数只允许站内路径（开放重定向防护）', async ({ page }) => {
    await page.goto('/admin/login?url=//evil.example.com/steal')
    await page.fill('input[name="username"]', ADMIN_USER)
    await page.fill('input[name="password"]', ADMIN_PASS)
    await page.click('button[type="submit"]')
    await expect(page.locator('.main-sidebar')).toBeVisible()
    await expect(page).toHaveURL(/^http:\/\/127\.0\.0\.1:18080\/admin\//)
    expect(new URL(page.url()).host).toBe('127.0.0.1:18080')
    await expect(page).toHaveURL(/\/admin\/dashboard$/)
  })
})
