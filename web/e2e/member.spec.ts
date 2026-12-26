import { test, expect } from '@playwright/test'
import { login, waitTable, unique } from './helpers'

test.describe('会员管理', () => {
  test('列表无新增按钮;调整余额/积分并恢复;查看变动日志', async ({ page }) => {
    await login(page)
    await page.goto('/admin/user/user')
    await waitTable(page)
    await expect(page.locator('.modra-table__toolbar')).not.toContainText('新增')
    await expect(page.locator('.modra-table__toolbar .btn-add')).toHaveCount(0)
    const row = page.locator('.modra-table tbody tr', { hasText: 'admin' }).first()
    await expect(row).toBeVisible()

    // 调整 +10.50 / +2
    const dialog = page.locator('.modra-layer__dialog')
    await row.locator('button[title="调整余额/积分"]').click()
    await expect(dialog).toContainText('调整余额 / 积分')
    await dialog.locator('.form-group', { hasText: '余额变动' }).locator('input').fill('10.50')
    await dialog.locator('.form-group', { hasText: '积分变动' }).locator('input').fill('2')
    await dialog.locator('.form-group', { hasText: '备注' }).locator('textarea').fill('E2E调整')
    await dialog.locator('.modra-layer__footer button', { hasText: '确定调整' }).click()
    await expect(page.locator('.toast-success').last()).toContainText('调整成功', { timeout: 10000 })
    await expect(dialog).toHaveCount(0)

    // 超额扣减被拒
    await row.locator('button[title="调整余额/积分"]').click()
    await dialog.locator('.form-group', { hasText: '余额变动' }).locator('input').fill('-99999')
    await dialog.locator('.modra-layer__footer button', { hasText: '确定调整' }).click()
    await expect(dialog).toContainText('不能为负数', { timeout: 10000 })
    await dialog.locator('.modra-layer__footer button', { hasText: '取消' }).click()

    // 还原 -10.50 / -2
    await row.locator('button[title="调整余额/积分"]').click()
    await dialog.locator('.form-group', { hasText: '余额变动' }).locator('input').fill('-10.50')
    await dialog.locator('.form-group', { hasText: '积分变动' }).locator('input').fill('-2')
    await dialog.locator('.form-group', { hasText: '备注' }).locator('textarea').fill('E2E回退')
    await dialog.locator('.modra-layer__footer button', { hasText: '确定调整' }).click()
    await expect(page.locator('.toast-success').last()).toContainText('调整成功', { timeout: 10000 })
    await expect(dialog).toHaveCount(0)

    // 余额日志弹窗
    await row.locator('button[title="余额日志"]').click()
    const logDialog = page.locator('.modra-layer__dialog').last()
    await expect(logDialog).toContainText('余额变动日志')
    await expect(logDialog.locator('table tbody tr').first()).toBeVisible({ timeout: 10000 })
    await expect(logDialog).toContainText('E2E调整')
    await logDialog.locator('.modra-layer__footer button', { hasText: '关闭' }).click()
  })

  test('会员组与会员规则 CRUD', async ({ page }) => {
    await login(page)
    // 会员组
    await page.goto('/admin/user/group')
    await waitTable(page)
    const gname = unique('E2E会员组')
    const dialog = page.locator('.modra-layer__dialog')
    await page.click('.modra-table__toolbar .btn-add')
    await expect(dialog).toContainText('添加会员组')
    await dialog.locator('.form-group', { hasText: '名称' }).locator('input').first().fill(gname)
    await dialog.locator('.modra-layer__footer button', { hasText: '确定' }).click()
    await expect(page.locator('.toast-success').last()).toBeVisible({ timeout: 10000 })
    const grow = page.locator('.modra-table tbody tr', { hasText: gname })
    await expect(grow).toBeVisible({ timeout: 10000 })
    await grow.locator('button[title="删除"]').click()
    await page.locator('.modra-layer__dialog').last().locator('button', { hasText: '确定' }).click()
    await expect(page.locator('.modra-table tbody tr', { hasText: gname })).toHaveCount(0, { timeout: 10000 })

    // 会员规则
    await page.goto('/admin/user/rule')
    await waitTable(page)
    const title = unique('E2E规则')
    await page.click('.modra-table__toolbar .btn-add')
    await expect(dialog).toContainText('添加会员规则')
    await dialog.locator('.form-group', { hasText: '标题' }).locator('input').first().fill(title)
    await dialog.locator('.form-group', { hasText: '名称' }).locator('input').first().fill(title.toLowerCase())
    await dialog.locator('.modra-layer__footer button', { hasText: '确定' }).click()
    await expect(page.locator('.toast-success').last()).toBeVisible({ timeout: 10000 })
    const rrow = page.locator('.modra-table tbody tr', { hasText: title })
    await expect(rrow).toBeVisible({ timeout: 10000 })
    await rrow.locator('button[title="删除"]').click()
    await page.locator('.modra-layer__dialog').last().locator('button', { hasText: '确定' }).click()
    await expect(page.locator('.modra-table tbody tr', { hasText: title })).toHaveCount(0, { timeout: 10000 })
  })
})
