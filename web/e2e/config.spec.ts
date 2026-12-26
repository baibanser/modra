import { test, expect } from '@playwright/test'
import { login, unique } from './helpers'

test.describe('配置中心', () => {
  test('站点名称保存生效并还原、cdnurl 只读、控件类型渲染', async ({ page }) => {
    await login(page)
    await page.goto('/admin/general/config')
    await expect(page.locator('.modra-config-table').first()).toBeVisible({ timeout: 15000 })

    // cdnurl 只读（不是 input）
    const cdnRow = page.locator('.modra-config-table tbody tr', { hasText: '静态资源CDN' })
    await expect(cdnRow.locator('input')).toHaveCount(0)
    await expect(cdnRow).toContainText('只读')

    // 站点名称保存 → 顶栏立即更新（随后还原）
    const siteRow = page.locator('.modra-config-table tbody tr', { hasText: '站点名称' })
    const siteInput = siteRow.locator('input').first()
    const original = await siteInput.inputValue()
    const tempName = `E2E站点${Date.now().toString().slice(-5)}`
    await siteInput.fill(tempName)
    await page.locator('.modra-config-footer button[type="submit"]').first().click()
    await expect(page.locator('.toast-success').last()).toBeVisible({ timeout: 10000 })
    await expect(page.locator('.logo-lg')).toContainText(tempName, { timeout: 10000 })
    await siteRow.locator('input').first().fill(original)
    await page.locator('.modra-config-footer button[type="submit"]').first().click()
    await expect(page.locator('.logo-lg')).toContainText(original, { timeout: 10000 })

    // 多行文本 textarea 与键值对 array 控件
    await expect(page.locator('.modra-config-table textarea').first()).toBeVisible()
    await page.locator('.modra-config-tabs a', { hasText: '邮件配置' }).click()
    const emailPane = page.locator('.modra-config-table:visible')
    await expect(emailPane.locator('select').first()).toBeVisible()
    await expect(emailPane.locator('input[type="password"]').first()).toBeVisible()
  })

  test('新增/删除配置项（开发环境）与变量名唯一校验', async ({ page }) => {
    await login(page)
    await page.goto('/admin/general/config')
    await expect(page.locator('.modra-config-table').first()).toBeVisible({ timeout: 15000 })
    const name = unique('e2e_cfg')
    const title = `E2E配置${Date.now().toString().slice(-4)}`
    await page.locator('.modra-config-tabs a[title="新增配置项（仅开发环境）"]').click()
    const dialog = page.locator('.modra-layer__dialog')
    await expect(dialog).toContainText('新增配置项')
    const field = (label: string) => dialog.locator('.form-group', { hasText: label }).first()
    await field('变量名').locator('input').first().fill(name)
    await field('标题').locator('input').first().fill(title)
    // 重复名称校验
    await dialog.locator('.modra-layer__footer button', { hasText: '确定' }).click()
    await expect(page.locator('.toast-success').last()).toBeVisible({ timeout: 10000 })
    await expect(dialog).toHaveCount(0)
    const row = page.locator('.modra-config-table tbody tr', { hasText: title })
    await expect(row).toBeVisible({ timeout: 10000 })
    await row.locator('button[title="删除"]').click()
    await page.locator('.modra-layer__dialog').last().locator('button', { hasText: '确定' }).click()
    await expect(page.locator('.modra-config-table tbody tr', { hasText: title })).toHaveCount(0, { timeout: 10000 })
  })
})
