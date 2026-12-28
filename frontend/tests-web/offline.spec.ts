import { existsSync, readFileSync } from 'node:fs'
import { createServer, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { extname } from 'node:path'
import { fileURLToPath } from 'node:url'
import { expect, test, type Page } from '@playwright/test'

test.use({ serviceWorkers: 'allow' })

const ROOT = fileURLToPath(new URL('../../bin/web', import.meta.url))
const types: Record<string, string> = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.wasm': 'application/wasm' }

// 自己的伺服器，才能關掉或換成新版。與 GitHub Pages 一樣放在子路徑
let server: Server
let base = ''
let replaced: Record<string, string> = {}
let requested: string[] = []

test.beforeEach(async () => {
  replaced = {}
  requested = []
  server = createServer((request, response) => {
    const path = decodeURIComponent(request.url!.split('?')[0]).replace(/^\/lunaria\/$/, '/lunaria/index.html').replace(/^\/lunaria/, '')
    requested.push(path)
    const file = ROOT + path
    if (!(path in replaced) && !existsSync(file)) return void response.writeHead(404).end()
    response.writeHead(200, { 'Content-Type': types[extname(path)] ?? 'application/octet-stream' }).end(replaced[path] ?? readFileSync(file))
  })
  await new Promise<void>((done) => server.listen(0, () => done()))
  base = `http://localhost:${(server.address() as AddressInfo).port}/lunaria/`
})
const stop = () => new Promise<void>((done) => {
  server.close(() => done())
  server.closeAllConnections()
})
test.afterEach(stop)

async function install(page: Page) {
  await page.goto(base)
  await expect(page.getByText('觀測書桌')).toBeVisible()
  await page.evaluate(() => navigator.serviceWorker.ready)
}

test('開過一次後，離線也能開啟並保存紀錄', async ({ page }) => {
  await install(page)
  await stop()

  await page.reload()
  await expect(page.getByText('觀測書桌')).toBeVisible()
  await page.goto(base + '#/rituals/daily-card/start')
  await page.getByLabel('意圖或問題').fill('離線的意圖')
  await page.getByRole('button', { name: '開始儀式' }).click()
  await expect(page.getByRole('heading', { name: '坐好' })).toBeVisible()
  await page.reload()
  await page.goto(base + '#/journal')
  await expect(page.getByText('離線的意圖')).toBeVisible()
})

test('有新版時立即採用，並換掉舊版快取', async ({ page }) => {
  await install(page)
  const caches = () => page.evaluate(() => window.caches.keys())
  await page.evaluate(() => window.caches.open('other')) // 同網域的其他網站
  const [old] = (await caches()).filter((name) => name.startsWith('lunaria-'))

  const publish = (path: string, change: (text: string) => string) => { replaced[path] = change(readFileSync(ROOT + path, 'utf8')) }
  publish('/index.html', (text) => text.replace('<title>Lunaria', '<title>新版'))
  publish('/sw.js', (text) => text.replace('<title>Lunaria', '<title>新版').replace(/VERSION = "\w+"/, 'VERSION = "next"'))
  requested = []
  await page.reload()
  await expect(page).toHaveTitle('新版')
  await expect.poll(caches).toEqual(expect.arrayContaining(['lunaria-next', 'other']))
  await expect.poll(caches).not.toContain(old)
  expect(requested.filter((path) => path.endsWith('.wasm'))).toEqual([]) // 沒變的檔案不重新下載

  await stop()
  await page.reload()
  await expect(page).toHaveTitle('新版')
  await expect(page.getByText('觀測書桌')).toBeVisible()
})
