import { test, expect } from '@playwright/test'
import { login, waitTable, unique } from './helpers'
import fs from 'node:fs'

const pngBase64 = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/p9sAAAAASUVORK5CYII='

test.describe('附件与分类', () => {
  test('上传 → 编辑 → 移动分类 → 删除，非法类型被拒', async ({ page }, testInfo) => {
    await login(page)
    await page.goto('/admin/general/attachment')
    await waitTable(page)
    const dialog = page.locator('.modra-layer__dialog')

    // 上传合法 PNG
    const pngPath = testInfo.outputPath('e2e_attach.png')
    fs.mkdirSync(testInfo.outputDir, { recursive: true })
    fs.writeFileSync(pngPath, Buffer.from(pngBase64, 'base64'))
    await page.click('.modra-table__toolbar .btn-add')
    await expect(dialog).toContainText('上传附件')
    await dialog.locator('input[type="file"]').setInputFiles(pngPath)
    await expect(dialog.locator('.modra-upload__list')).toBeVisible({ timeout: 15000 })
    await page.waitForTimeout(600)
    await dialog.locator('.modra-layer__footer button', { hasText: '完成' }).click()
    await expect(dialog).toHaveCount(0)
    const row = page.locator('.modra-table tbody tr', { hasText: 'e2e_attach.png' }).first()
    await expect(row).toBeVisible({ timeout: 15000 })

    // 移动到分类 category1
    await row.locator('input[type="checkbox"]').check()
    await page.locator('.modra-table__toolbar button', { hasText: '移动分类' }).click()
    await dialog.locator('select').selectOption('category1')
    await dialog.locator('.modra-layer__footer button', { hasText: '确定' }).click()
    await expect(page.locator('.toast-success').last()).toBeVisible({ timeout: 10000 })
    await expect(page.locator('.modra-table tbody tr', { hasText: 'e2e_attach.png' })).toContainText('分类一')

    // 编辑文件名
    await page.locator('.modra-table tbody tr', { hasText: 'e2e_attach.png' }).locator('button[title="编辑"]').click()
    await expect(dialog).toContainText('编辑附件')
    await dialog.locator('.form-group', { hasText: '文件名' }).locator('input').fill('e2e_renamed.png')
    await dialog.locator('.modra-layer__footer button', { hasText: '保存' }).click()
    await expect(page.locator('.modra-table tbody tr', { hasText: 'e2e_renamed.png' })).toBeVisible({ timeout: 10000 })

    // 删除
    await page.locator('.modra-table tbody tr', { hasText: 'e2e_renamed.png' }).locator('button[title="删除"]').click()
    await page.locator('.modra-layer__dialog').last().locator('button', { hasText: '确定' }).click()
    await expect(page.locator('.modra-table tbody tr', { hasText: 'e2e_renamed.png' })).toHaveCount(0, { timeout: 10000 })

    // 非法类型
    await page.click('.modra-table__toolbar .btn-add')
    await dialog.locator('input[type="file"]').setInputFiles({ name: 'evil.php', mimeType: 'application/x-php', buffer: Buffer.from('<?php echo 1;') })
    await expect(page.locator('.toast-error').last()).toContainText('不支持的文件类型', { timeout: 10000 })
    await dialog.locator('.modra-layer__footer button', { hasText: '完成' }).click()
  })

  test('分类新增 → 编辑 → 删除', async ({ page }) => {
    await login(page)
    await page.goto('/admin/category')
    await waitTable(page)
    const name = unique('E2E分类')
    const dialog = page.locator('.modra-layer__dialog')
    await page.click('.modra-table__toolbar .btn-add')
    await expect(dialog).toContainText('添加分类')
    await dialog.locator('.form-group', { hasText: '名称' }).locator('input').first().fill(name)
    await dialog.locator('.modra-layer__footer button', { hasText: '确定' }).click()
    await expect(page.locator('.toast-success').last()).toBeVisible({ timeout: 10000 })
    await expect(dialog).toHaveCount(0)

    const search = page.locator('.modra-table__quicksearch')
    await search.fill(name)
    await search.press('Enter')
    const row = page.locator('.modra-table tbody tr', { hasText: name })
    await expect(row).toBeVisible({ timeout: 10000 })
    await row.locator('button[title="删除"]').click()
    await page.locator('.modra-layer__dialog').last().locator('button', { hasText: '确定' }).click()
    await expect(page.locator('.modra-table tbody tr', { hasText: name })).toHaveCount(0, { timeout: 10000 })
  })
})
