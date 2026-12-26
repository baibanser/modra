import { test, expect } from '@playwright/test'
import { login } from './helpers'
import fs from 'node:fs'
import path from 'node:path'

const outDir = path.resolve(process.cwd(), process.env.SCREENSHOT_DIR || '../docs/screenshots/after')
fs.mkdirSync(outDir, { recursive: true })

async function snap(page: import('@playwright/test').Page, name: string) {
  await page.waitForTimeout(300)
  await page.screenshot({ path: path.join(outDir, name), fullPage: false })
}

test.describe('关键页面截图', () => {
  test('8 个关键页面', async ({ browser }) => {
    const baseURL = process.env.SCREENSHOT_BASE_URL || 'http://127.0.0.1:18080'
    const captchaURL = process.env.SCREENSHOT_CAPTCHA_URL || 'http://127.0.0.1:18081'

    // 1. 登录页（使用开启验证码的实例以展示验证码行）
    const ctx1 = await browser.newContext({ viewport: { width: 1440, height: 900 }, baseURL: captchaURL })
    const loginPage = await ctx1.newPage()
    await loginPage.goto('/admin/login')
    await expect(loginPage.locator('.modra-login__captcha-img')).toHaveAttribute('src', /^data:image\/png;base64,/, { timeout: 15000 })
    await snap(loginPage, '01-login.png')
    await ctx1.close()

    // 2-8. 登录后的管理页面
    const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 }, baseURL })
    const page = await ctx.newPage()
    await login(page)

    await expect(page.locator('.modra-dashboard .sm-st').first()).toBeVisible({ timeout: 15000 })
    await page.waitForTimeout(1200)
    await snap(page, '02-dashboard.png')

    await page.goto('/admin/auth/admin')
    await expect(page.locator('.modra-table tbody tr').first()).toBeVisible({ timeout: 15000 })
    await snap(page, '03-auth-admin.png')

    await page.click('.modra-table__toolbar .btn-add')
    await expect(page.locator('.modra-layer__dialog')).toBeVisible()
    await snap(page, '04-auth-admin-add.png')
    await page.click('.modra-layer__close')

    await page.goto('/admin/auth/rule')
    await expect(page.locator('.modra-table tbody tr').first()).toBeVisible({ timeout: 15000 })
    await snap(page, '05-auth-rule.png')

    await page.goto('/admin/general/config')
    await expect(page.locator('.modra-config-table').first()).toBeVisible({ timeout: 15000 })
    await snap(page, '06-general-config.png')

    await page.goto('/admin/general/attachment')
    await expect(page.locator('.modra-table tbody tr').first()).toBeVisible({ timeout: 15000 })
    await snap(page, '07-general-attachment.png')

    await page.goto('/admin/user/user')
    await expect(page.locator('.modra-table tbody tr').first()).toBeVisible({ timeout: 15000 })
    await page.locator('.modra-table tbody tr').first().locator('button[title="编辑"]').click()
    await expect(page.locator('.modra-layer__dialog')).toBeVisible()
    await snap(page, '08-user-edit.png')
    await page.click('.modra-layer__close')
    await ctx.close()
  })
})
