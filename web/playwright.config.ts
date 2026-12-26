import { defineConfig, devices } from '@playwright/test'

const e2eDSN = process.env.E2E_DSN || 'postgres://root@localhost:5432/modra_e2e?sslmode=disable'
const secret = process.env.ADMIN_KEEP_LOGIN_SECRET || '01234567890123456789012345678901'

const commonEnv = {
  RISEGO_DATABASE_DSN: e2eDSN,
  ADMIN_SESSION_INSECURE: 'true',
  ADMIN_KEEP_LOGIN_SECRET: secret,
  RISEGO_LOG_LEVEL: 'warn'
}

export default defineConfig({
  testDir: './e2e',
  timeout: 45_000,
  expect: { timeout: 8_000 },
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [['list']],
  outputDir: 'test-results',
  use: {
    ...devices['Desktop Chrome'],
    viewport: { width: 1440, height: 900 },
    baseURL: 'http://127.0.0.1:18080',
    channel: process.env.PW_CHANNEL || 'chrome',
    launchOptions: { args: ['--no-sandbox', '--disable-gpu', '--disable-dev-shm-usage'] },
    locale: 'zh-CN',
    timezoneId: 'Asia/Shanghai',
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure'
  },
  projects: [
    {
      name: 'main',
      testIgnore: [/captcha\.spec\.ts/, /screenshots\.spec\.ts/]
    },
    {
      name: 'captcha',
      testMatch: /captcha\.spec\.ts/,
      use: { baseURL: 'http://127.0.0.1:18081' }
    },
    {
      name: 'screenshots',
      testMatch: /screenshots\.spec\.ts/
    }
  ],
  webServer: [
    {
      command: `cd .. && env RISEGO_APP_ADDR=:18080 RISEGO_DATABASE_DSN='${e2eDSN}' ADMIN_SESSION_INSECURE=true ADMIN_KEEP_LOGIN_SECRET='${secret}' RISEGO_ADMIN_LAYOUT_MULTIPLENAV=true RISEGO_ADMIN_LAYOUT_MULTIPLETAB=true RISEGO_ADMIN_LOGIN_CAPTCHA=false RISEGO_ADMIN_LOGIN_RATEACCOUNT=1000 RISEGO_ADMIN_LOGIN_RATEIP=1000 APP_DEBUG=true RISEGO_LOG_LEVEL=warn go run . serve`,
      url: 'http://127.0.0.1:18080/api/v1/healthz',
      reuseExistingServer: !process.env.CI,
      timeout: 120_000,
      stdout: 'ignore',
      stderr: 'pipe'
    },
    {
      command: `cd .. && env RISEGO_APP_ADDR=:18081 RISEGO_DATABASE_DSN='${e2eDSN}' ADMIN_SESSION_INSECURE=true ADMIN_KEEP_LOGIN_SECRET='${secret}' RISEGO_ADMIN_LAYOUT_MULTIPLENAV=true RISEGO_ADMIN_LAYOUT_MULTIPLETAB=true RISEGO_ADMIN_LOGIN_RATEACCOUNT=1000 RISEGO_ADMIN_LOGIN_RATEIP=1000 RISEGO_LOG_LEVEL=warn go run . serve`,
      url: 'http://127.0.0.1:18081/api/v1/healthz',
      reuseExistingServer: !process.env.CI,
      timeout: 120_000,
      stdout: 'ignore',
      stderr: 'pipe'
    }
  ]
})
