import { test, expect } from '@playwright/test'
import { login, waitTable, unique, shortUser } from './helpers'

test.describe('权限管理页面', () => {
  test('管理员新增 → 编辑 → 删除，且无批量操作按钮', async ({ page }) => {
    await login(page)
    await page.goto('/admin/auth/admin')
    await waitTable(page)
    await expect(page.locator('.modra-table__toolbar')).not.toContainText('批量')

    const username = shortUser('e2eadm')
    const dialog = page.locator('.modra-layer__dialog')
    const field = (label: string) => dialog.locator('.form-group', { hasText: label }).locator('input').first()

    await page.click('.modra-table__toolbar .btn-add')
    await expect(dialog).toContainText('添加管理员')
    await dialog.locator('.modra-group-checks input[type="checkbox"]').first().check()
    await field('用户名').fill(username)
    await field('邮箱').fill(`${username}@example.com`)
    await field('昵称').fill('E2E管理员')
    await field('密码').fill('E2eAdmin@123')
    await dialog.locator('.modra-layer__footer button', { hasText: '确定' }).click()
    await expect(page.locator('.toast-success').last()).toBeVisible({ timeout: 10000 })
    await expect(dialog).toHaveCount(0)

    // 快速搜索刚创建的管理员
    const search = page.locator('.modra-table__quicksearch')
    await search.fill(username)
    await search.press('Enter')
    const row = page.locator('.modra-table tbody tr', { hasText: username })
    await expect(row).toBeVisible({ timeout: 10000 })

    // 编辑
    await row.locator('button[title="编辑"]').click()
    await expect(dialog).toContainText('编辑管理员')
    await field('昵称').fill('E2E管理员改')
    await dialog.locator('.modra-layer__footer button', { hasText: '确定' }).click()
    await expect(page.locator('.modra-table tbody tr', { hasText: 'E2E管理员改' })).toBeVisible({ timeout: 10000 })

    // 删除
    await page.locator('.modra-table tbody tr', { hasText: username }).locator('button[title="删除"]').click()
    await page.locator('.modra-layer__dialog').last().locator('button', { hasText: '确定' }).click()
    await expect(page.locator('.modra-table tbody tr', { hasText: username })).toHaveCount(0, { timeout: 10000 })
  })

  test('角色组新增（权限树勾选）→ 删除', async ({ page }) => {
    await login(page)
    await page.goto('/admin/auth/group')
    await waitTable(page)
    await expect(page.locator('.modra-table__toolbar')).not.toContainText('批量')
    const name = unique('E2E角色组')
    const dialog = page.locator('.modra-layer__dialog')
    await page.click('.modra-table__toolbar .btn-add')
    await expect(dialog).toContainText('添加角色组')
    await dialog.locator('.form-group', { hasText: '名称' }).locator('input').first().fill(name)
    // 勾选权限树中的 控制台 节点
    const node = dialog.locator('.modra-tree__label', { hasText: '控制台' }).first()
    await node.locator('input[type="checkbox"]').check()
    await dialog.locator('.modra-layer__footer button', { hasText: '确定' }).click()
    await expect(page.locator('.toast-success').last()).toBeVisible({ timeout: 10000 })
    await expect(dialog).toHaveCount(0)
    const row = page.locator('.modra-table tbody tr', { hasText: name })
    await expect(row).toBeVisible({ timeout: 10000 })
    await row.locator('button[title="删除"]').click()
    await page.locator('.modra-layer__dialog').last().locator('button', { hasText: '确定' }).click()
    await expect(page.locator('.modra-table tbody tr', { hasText: name })).toHaveCount(0, { timeout: 10000 })
  })

  test('菜单规则页树表与图标选择器弹窗可打开', async ({ page }) => {
    await login(page)
    await page.goto('/admin/auth/rule')
    await waitTable(page)
    await expect(page.locator('.modra-table__toolbar')).toContainText('更多')
    await page.click('.modra-table__toolbar .btn-add')
    const dialog = page.locator('.modra-layer__dialog')
    await expect(dialog).toContainText('添加规则')
    await dialog.locator('button', { hasText: '选择图标' }).click()
    const iconDialog = page.locator('.modra-layer__dialog').last()
    await expect(iconDialog).toContainText('选择图标')
    await iconDialog.locator('.modra-iconpicker__search input').fill('dashboard')
    await expect(iconDialog.locator('.modra-iconpicker__item').first()).toBeVisible()
    await iconDialog.locator('.modra-layer__close').click()
    await dialog.locator('.modra-layer__close').click()
  })
})
