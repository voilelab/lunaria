import { createHash } from 'node:crypto'
import { expect, test, type BrowserContext, type Page } from '@playwright/test'

interface Stored { name: string; data: Buffer; rev: string }

// Dropbox 的 content_hash，測試檔案都小於 4 MB
const hash = (data: Buffer) => {
  const sha = (d: Buffer) => createHash('sha256').update(d).digest()
  return sha(data.length ? sha(data) : data).toString('hex')
}

/** 假的 Dropbox，包含登入頁。 */
class Dropbox {
  files = new Map<string, Stored>()
  tokens = new Set<string>()
  revoked: string[] = []
  logins = 0
  lists = 0
  isDenied = false
  private rev = 0
  private challenge = ''

  put(path: string, text: string | Buffer) {
    this.files.set(path.toLowerCase(), { name: path, data: Buffer.from(text as string), rev: String(++this.rev).padStart(9, '0') })
  }
  remove(path: string) { this.files.delete(path.toLowerCase()) }
  text(path: string) { return this.files.get(path.toLowerCase())?.data.toString() }

  async install(context: BrowserContext) {
    const headers = { 'access-control-allow-origin': '*' }
    await context.route('https://www.dropbox.com/oauth2/authorize?*', (route) => {
      const query = new URL(route.request().url()).searchParams
      expect(query.get('code_challenge_method')).toBe('S256')
      expect(query.get('scope')).toBe('files.metadata.read files.content.read files.content.write')
      this.challenge = query.get('code_challenge')!
      this.logins++
      const back = new URL(query.get('redirect_uri')!)
      back.searchParams.set('state', query.get('state')!)
      if (this.isDenied) back.searchParams.set('error', 'access_denied')
      else back.searchParams.set('code', 'the-code')
      return route.fulfill({ status: 302, headers: { location: back.href } })
    })
    await context.route(/^https:\/\/(api|content)\.dropboxapi\.com\//, async (route) => {
      const request = route.request()
      const json = (body: unknown, status = 200) => route.fulfill({ status, headers, json: body })
      const endpoint = new URL(request.url()).pathname
      if (endpoint === '/oauth2/token') {
        const form = new URLSearchParams(request.postData()!)
        expect(createHash('sha256').update(form.get('code_verifier')!).digest('base64url')).toBe(this.challenge)
        expect(form.get('code')).toBe('the-code')
        const token = `token-${this.logins}`
        this.tokens.add(token)
        return json({ access_token: token, account_id: 'dbid:1' })
      }
      const token = request.headers().authorization?.replace('Bearer ', '')
      if (!this.tokens.has(token!)) return json({ error_summary: 'expired_access_token/' }, 401)
      const arg = JSON.parse(request.headers()['dropbox-api-arg'] ?? request.postData() ?? 'null')
      const path = arg?.path?.slice(1) ?? ''
      const old = this.files.get(path.toLowerCase())
      const conflict = () => json({ error_summary: 'path/conflict/file/' }, 409)
      switch (endpoint.slice(2)) {
        case '/auth/token/revoke':
          this.tokens.delete(token!)
          this.revoked.push(token!)
          return json(null)
        case '/files/list_folder':
          this.lists++
          return json({
            entries: [...this.files.values()].map((f) => ({ '.tag': 'file', name: f.name.split('/').at(-1), path_lower: '/' + f.name.toLowerCase(), rev: f.rev, content_hash: hash(f.data) })),
            cursor: 'x', has_more: false,
          })
        case '/files/download':
          return old ? route.fulfill({ headers, body: old.data }) : json({ error_summary: 'path/not_found/' }, 409)
        case '/files/upload':
          if (old?.rev !== arg.mode.update) return conflict()
          this.put(path, request.postDataBuffer() ?? Buffer.alloc(0))
          return json({})
        case '/files/delete_v2':
          if (old?.rev !== arg.parent_rev) return conflict()
          this.remove(path)
          return json({})
      }
      throw new Error(`未知的端點 ${endpoint}`)
    })
  }
}

let dropbox: Dropbox
test.beforeEach(async ({ context, page }) => {
  page.on('pageerror', (e) => { throw e })
  dropbox = new Dropbox()
  await dropbox.install(context)
})

const section = (page: Page) => page.getByRole('region', { name: '雲端同步' })
const click = (page: Page, name: string) => section(page).getByRole('button', { name }).click()

async function connect(page: Page) {
  await page.goto('/#/settings')
  await click(page, '連線到 Dropbox')
  await expect(section(page)).toContainText('上次同步', { timeout: 30_000 })
}

const ENTRY = '日誌/2026/12/2026-12-26 073000 一日一牌.md'
const RITUAL = '儀式/日常練習/日課/睡前回顧.md'

test('連線後上傳整個 Vault，之後雙向同步', async ({ page }) => {
  await connect(page)
  await expect(page).toHaveURL(/\/#\/settings$/) // 授權碼不留在網址
  expect(await page.evaluate(() => JSON.stringify({ ...sessionStorage, ...localStorage }))).not.toMatch(/token-|verifier/)
  await expect(section(page).getByRole('status')).toContainText('上傳')
  expect(dropbox.text(ENTRY)).toContain('一日一牌')
  expect([...dropbox.files.keys()].filter((p) => p.endsWith('.webp'))).toHaveLength(78)

  await click(page, '立即同步')
  await expect(section(page).getByRole('status')).toContainText('兩邊的內容已經一致')
  expect(dropbox.logins).toBe(1)

  // 雲端的修改與刪除
  dropbox.put(RITUAL, dropbox.text(RITUAL)!.replace(/^title: .*$/m, 'title: 雲端改名'))
  dropbox.remove(ENTRY)
  await click(page, '立即同步')
  await expect(section(page).getByRole('status')).toContainText('下載 1 個檔案、移到 .trash 1 個檔案')
  await page.goto('/#/rituals')
  await expect(page.getByText('雲端改名').first()).toBeVisible()

  // 重新開啟後再登入一次，紀錄仍在
  await page.goto('/#/settings')
  await page.reload()
  await click(page, '立即同步')
  await expect(section(page).getByRole('status')).toContainText('兩邊的內容已經一致')
  expect(dropbox.logins).toBe(2)
})

test('新裝置以雲端為準，衝突時逐檔選擇', async ({ page, browser }) => {
  await connect(page)
  dropbox.put(RITUAL, dropbox.text(RITUAL)!.replace(/^title: .*$/m, 'title: 雲端改名'))
  const uploads = dropbox.files.size

  const context = await browser.newContext()
  await dropbox.install(context)
  const other = await context.newPage()
  await connect(other)
  await expect(section(other).getByRole('status')).toHaveText('下載 1 個檔案。')
  await expect(section(other).getByRole('combobox')).toHaveCount(0)
  expect(dropbox.files.size).toBe(uploads)
  await context.close()

  // 兩邊都改同一篇
  await page.goto('/#/journal')
  await page.getByRole('navigation', { name: '日誌列表' }).getByRole('link').first().click()
  await page.evaluate(() => { location.hash = '#/settings' })
  const before = dropbox.text(ENTRY)!
  dropbox.put(ENTRY, before + '\n雲端的字\n')
  await page.evaluate(async (path) => {
    const fs = (globalThis as unknown as { fs: Record<string, (...args: unknown[]) => void> }).fs
    const run = (name: string, ...args: unknown[]) => new Promise<number>((done, fail) => fs[name](...args, (e: Error | null, v: number) => e ? fail(e) : done(v)))
    const fd = await run('open', '/Lunaria-Vault/' + path, 1 | 0o2000, 0) // 附加在最後
    const text = new TextEncoder().encode('\n本機的字\n')
    await run('write', fd, text, 0, text.length, null)
    await run('close', fd)
  }, ENTRY)
  await click(page, '立即同步')
  await expect(section(page)).toContainText('有 1 個檔案兩邊都改過')
  expect(dropbox.text(ENTRY)).toContain('雲端的字')
  await section(page).getByLabel(ENTRY).selectOption('保留這台的')
  await click(page, '套用選擇並同步')
  await expect(section(page).getByRole('status')).toHaveText('上傳 1 個檔案。')
  expect(dropbox.text(ENTRY)).toContain('本機的字')
  expect(dropbox.text(ENTRY)).not.toContain('雲端的字')
})

test('大量刪除先詢問，也能中斷連線', async ({ page }) => {
  await connect(page)
  for (const path of [...dropbox.files.keys()].filter((p) => p.endsWith('.webp'))) dropbox.files.delete(path)
  await click(page, '立即同步')
  await expect(section(page).getByRole('alert')).toContainText('78 個檔案會移到 .trash')
  await click(page, '確定刪除並同步')
  await expect(section(page).getByRole('status')).toContainText('移到 .trash 78 個檔案')

  await click(page, '中斷連線')
  await expect(section(page).getByRole('status')).toContainText('已中斷連線')
  await expect(section(page).getByRole('button', { name: '連線到 Dropbox' })).toBeVisible()
  expect(dropbox.revoked).toEqual(['token-1'])
  expect(dropbox.files.size).toBeGreaterThan(0)
})

test('授權過期時重新登入，拒絕時說明', async ({ page }) => {
  await connect(page)
  dropbox.tokens.clear()
  await click(page, '立即同步')
  await expect.poll(() => dropbox.logins).toBe(2)
  await expect(section(page).getByRole('status')).toContainText('兩邊的內容已經一致')

  dropbox.tokens.clear()
  dropbox.isDenied = true
  await click(page, '立即同步')
  await expect(section(page).getByRole('alert')).toHaveText('已取消連線')
  await expect(page).toHaveURL(/\/#\/settings$/)
})

const notice = (page: Page) => page.getByRole('complementary', { name: '同步提醒' })
const go = (page: Page, hash: string) => page.evaluate((h) => { location.hash = h }, hash)

async function addReview(page: Page, text: string) {
  await page.getByLabel('補寫回顧').fill(text)
  await page.getByRole('button', { name: '加入回顧' }).click()
}

test('自動上傳修改、檢查雲端，編輯時暫停', async ({ page }) => {
  test.setTimeout(90_000)
  await page.clock.install()
  await connect(page)
  await go(page, '#/journal')
  await page.getByRole('navigation', { name: '日誌列表' }).getByRole('link', { name: /一日一牌/ }).click()
  await addReview(page, '自動上傳的字')
  await expect.poll(() => dropbox.text(ENTRY), { timeout: 15_000 }).toContain('自動上傳的字')

  // 編輯時不更動內容，結束後才同步
  await page.getByRole('button', { name: '編輯', exact: true }).click()
  await page.getByLabel('意圖').fill('還沒存的意圖')
  dropbox.put(ENTRY, dropbox.text(ENTRY)!.replace('傍晚散步時', '雲端的字'))
  const lists = dropbox.lists
  await page.clock.fastForward(400_000)
  await page.waitForTimeout(2_500)
  expect(dropbox.lists).toBe(lists)
  await expect(page.getByLabel('意圖')).toHaveValue('還沒存的意圖')
  await page.getByRole('button', { name: '取消' }).click()
  await expect(page.getByText('雲端的字')).toBeVisible({ timeout: 15_000 })

  // 更新畫面不會引發下一次同步
  const settled = dropbox.lists
  await page.waitForTimeout(8_000)
  expect(dropbox.lists).toBe(settled)

  // 關閉後不再同步
  await go(page, '#/settings')
  await section(page).getByLabel('自動同步').uncheck()
  await page.clock.fastForward(400_000)
  await page.waitForTimeout(2_500)
  expect(dropbox.lists).toBe(settled)
})

test('自動同步不會自己跳轉登入，衝突時提醒', async ({ page }) => {
  test.setTimeout(60_000)
  await page.clock.install()
  await connect(page)
  await go(page, '#/')
  await expect(notice(page)).toHaveCount(0)
  dropbox.tokens.clear()
  await page.clock.fastForward(400_000)
  await expect(notice(page)).toContainText('登入 Dropbox', { timeout: 15_000 })
  expect(dropbox.logins).toBe(1)

  // 重新開啟後也只提醒
  await page.reload()
  await notice(page).getByRole('button', { name: '登入' }).click()
  await expect.poll(() => dropbox.logins).toBe(2)
  await expect(section(page).getByRole('status')).toContainText('兩邊的內容已經一致')

  await go(page, '#/journal')
  await page.getByRole('navigation', { name: '日誌列表' }).getByRole('link', { name: /一日一牌/ }).click()
  dropbox.put(ENTRY, dropbox.text(ENTRY)! + '\n雲端的字\n')
  await addReview(page, '本機的字')
  await expect(notice(page)).toContainText('有 1 個檔案兩邊都改過', { timeout: 15_000 })
  await notice(page).getByRole('link', { name: '前往設定' }).click()
  await expect(section(page).getByLabel(ENTRY)).toBeVisible()
})

test('不接受不是自己發起的登入', async ({ page }) => {
  await page.goto('/?code=stolen&state=x')
  await expect(section(page).getByRole('alert')).toContainText('登入資訊不符')
  await expect(section(page).getByRole('button', { name: '連線到 Dropbox' })).toBeVisible()
})

test('只能連到允許的網域', async ({ page }) => {
  await page.goto('/#/settings')
  await expect(section(page)).toBeVisible()
  expect(await page.evaluate(() => fetch('https://example.com/').then(() => 'ok', () => 'blocked'))).toBe('blocked')
})
