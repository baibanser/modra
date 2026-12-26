import { test, expect } from '@playwright/test'

// 由 captcha project 运行：独立服务（18081）开启 RISEGO_ADMIN_LOGIN_CAPTCHA=true
test('登录验证码图片加载与错误验证码提示', async ({ page }) => {
  await page.goto('/admin/login')
  const img = page.locator('.modra-login__captcha-img')
  await expect(img).toBeVisible()
  await expect(img).toHaveAttribute('src', /^data:image\/png;base64,/)
  await expect.poll(async () => img.evaluate((el) => (el as HTMLImageElement).naturalWidth)).toBeGreaterThan(0)
  await page.fill('input[name="username"]', 'admin')
  await page.fill('input[name="password"]', 'Admin@123456')
  await page.fill('input[name="captcha"]', 'zzzz')
  await page.click('button[type="submit"]')
  await expect(page.locator('#errtips')).toContainText('验证码错误')
  await expect(page).toHaveURL(/\/admin\/login/)
})
