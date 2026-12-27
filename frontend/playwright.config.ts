import { defineConfig } from '@playwright/test'

// 以 server 模式執行真正的 App，再用瀏覽器操作
export default defineConfig({
  testDir: 'tests',
  forbidOnly: !!process.env.CI,
  workers: 1,
  reporter: 'list',
  use: { baseURL: 'http://localhost:18099', viewport: { width: 1240, height: 820 }, locale: 'zh-TW', timezoneId: 'Asia/Taipei', trace: 'retain-on-failure' },
  webServer: {
    command: 'node tests/serve.mjs',
    url: 'http://localhost:18099',
    env: { WAILS_SERVER_PORT: '18099' },
    reuseExistingServer: false,
  },
})
