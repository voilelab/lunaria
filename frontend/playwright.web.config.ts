import { defineConfig } from '@playwright/test'

// 以靜態檔案執行網頁版，沒有後端
export default defineConfig({
  testDir: 'tests-web',
  forbidOnly: !!process.env.CI,
  reporter: 'list',
  use: { baseURL: 'http://localhost:18100', viewport: { width: 1240, height: 820 }, locale: 'zh-TW', timezoneId: 'Asia/Taipei', trace: 'retain-on-failure', serviceWorkers: 'block' },
  webServer: { command: 'npx vite preview --mode web --port 18100 --strictPort', url: 'http://localhost:18100', reuseExistingServer: false },
})
