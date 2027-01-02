import { mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { expect, test as base, type Page } from '@playwright/test'

// 使用一般設定檔：Chromium 153 在無痕環境從 IndexedDB 讀回資料夾時會崩潰
const test = base.extend({
  context: async ({ playwright, launchOptions, baseURL, viewport, locale, timezoneId }, use) => {
    const profile = await mkdtemp(join(tmpdir(), 'lunaria-')) // 語系不是 UTF-8 時，路徑有中文會打不開
    const context = await playwright.chromium.launchPersistentContext(profile, { ...launchOptions, baseURL, viewport, locale, timezoneId })
    await use(context)
    await context.close()
    await rm(profile, { recursive: true, force: true })
  },
})

// 選資料夾的對話框無法自動操作，改用瀏覽器內建的檔案系統（OPFS）代替，讀寫介面相同
test.beforeEach(async ({ page }) => {
  page.on('pageerror', (e) => { throw e })
  await page.addInitScript(() => {
    const w = window as unknown as Record<string, unknown>
    w.showDirectoryPicker = async () => {
      const root = await navigator.storage.getDirectory()
      return root.getDirectoryHandle(sessionStorage.getItem('pick') ?? '文件', { create: true })
    }
    // 模擬重新開啟瀏覽器後要再次授權
    const ask = () => sessionStorage.getItem('permission') ?? 'granted'
    FileSystemHandle.prototype.queryPermission = async () => ask() as PermissionState
    FileSystemHandle.prototype.requestPermission = async () => {
      if (ask() === 'prompt') sessionStorage.setItem('permission', sessionStorage.getItem('answer') ?? 'granted')
      return ask() as PermissionState
    }
  })
})

/** 列出資料夾內所有檔案。 */
const files = (page: Page) => page.evaluate(async () => {
  const out: string[] = []
  const walk = async (dir: FileSystemDirectoryHandle, prefix: string) => {
    for await (const [name, handle] of dir.entries()) {
      if (handle.kind === 'directory') await walk(handle as FileSystemDirectoryHandle, `${prefix}${name}/`)
      else out.push(prefix + name)
    }
  }
  await walk(await navigator.storage.getDirectory(), '')
  return out
})

const writeFile = (page: Page, path: string, text: string) => page.evaluate(async ([path, text]) => {
  const parts = path!.split('/')
  let dir = await navigator.storage.getDirectory()
  for (const part of parts.slice(0, -1)) dir = await dir.getDirectoryHandle(part, { create: true })
  const out = await (await dir.getFileHandle(parts.at(-1)!, { create: true })).createWritable()
  await out.write(text!)
  await out.close()
}, [path, text])

const readFile = (page: Page, path: string) => page.evaluate(async (path) => {
  const parts = path.split('/')
  let dir = await navigator.storage.getDirectory()
  for (const part of parts.slice(0, -1)) dir = await dir.getDirectoryHandle(part)
  return (await (await dir.getFileHandle(parts.at(-1)!)).getFile()).text()
}, path)

async function createInFolder(page: Page) {
  await page.goto('/#/settings')
  await page.getByRole('button', { name: '建立新的 Vault' }).click()
  await expect(page.getByText('直接讀寫這台電腦上的資料夾')).toBeVisible()
}

const ritual = (id: string, title: string) => `---\nschema: 1\nkind: ritual\nid: ${id}\ntitle: ${title}\nseries_id: example\n---\n\n# ${title}\n\n## 1. 呼吸\n\n慢慢吸氣\n`

test('在資料夾建立 Vault 並直接讀寫', async ({ page }) => {
  await createInFolder(page)
  await page.goto('/#/rituals/ritual-2/start')
  await page.getByLabel('意圖或問題').fill('寫進資料夾')
  await page.getByRole('button', { name: '開始儀式' }).click()
  await expect(page).toHaveURL(/session/)
  const list = await files(page)
  expect(list.filter((f) => /\.(safefs-tmp|lunaria-vault)-/.test(f))).toEqual([])
  const entries = await Promise.all(list.filter((f) => f.includes('/日誌/')).map((f) => readFile(page, f)))
  expect(entries.some((text) => text.includes('寫進資料夾'))).toBe(true)

  // 外部修改，重新載入後仍開啟同一個資料夾
  await writeFile(page, '文件/Lunaria-Vault/儀式/外部.md', ritual('outside', '外部加入的儀式'))
  await page.goto('/#/settings')
  await page.getByRole('button', { name: '重新掃描' }).click()
  await page.goto('/#/rituals')
  await expect(page.getByText('外部加入的儀式')).toBeVisible()
  await page.reload()
  await expect(page.getByText('外部加入的儀式')).toBeVisible()

  await page.goto('/#/decks/rws')
  const image = page.locator('.cards img').first()
  await expect(image).toHaveAttribute('src', /^blob:/)
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(1)

  // 刪除時移到資料夾內的 .trash
  await page.goto('/#/rituals/outside')
  await page.getByRole('button', { name: '刪除', exact: true }).click()
  await page.getByRole('button', { name: '確定刪除' }).click()
  await expect.poll(async () => (await files(page)).filter((f) => f.includes('外部')).map((f) => f.includes('/.trash/'))).toEqual([true])

  await page.goto('/#/settings')
  await page.getByRole('button', { name: '改用瀏覽器內的 Vault' }).click()
  await expect(page.getByText('資料只存在這個瀏覽器')).toBeVisible()
})

test('重新開啟後要再次授權', async ({ page }) => {
  await createInFolder(page)
  await page.evaluate(() => { sessionStorage.setItem('permission', 'prompt'); sessionStorage.setItem('answer', 'prompt') })
  await page.reload()
  const allow = page.getByRole('button', { name: '允許存取「文件」' })
  await allow.click()
  await expect(page.getByRole('alert')).toContainText('沒有取得資料夾的存取權限')
  await page.evaluate(() => sessionStorage.setItem('answer', 'granted'))
  await allow.click()
  await expect(page.getByText('直接讀寫這台電腦上的資料夾')).toBeVisible()

  await page.evaluate(() => { sessionStorage.setItem('permission', 'prompt'); sessionStorage.setItem('answer', 'prompt') })
  await page.reload()
  await page.getByRole('button', { name: '使用瀏覽器內的 Vault' }).click()
  await expect(page.getByText('資料只存在這個瀏覽器')).toBeVisible()
})

test('從資料夾匯入內容包', async ({ page }) => {
  await page.goto('/#/settings')
  await writeFile(page, '課程/lunaria-pack.json', JSON.stringify({ schema: 1, id: 'example', title: '範例課程', version: '1.0' }))
  await writeFile(page, '課程/儀式/範例課程/晨間.md', ritual('example-a', '晨間'))
  await page.evaluate(() => sessionStorage.setItem('pick', '課程'))
  const section = page.getByRole('region', { name: '內容包' })
  await section.getByRole('button', { name: '匯入內容包' }).click()
  await section.getByRole('button', { name: '選擇資料夾' }).click()
  await page.getByRole('dialog').getByRole('button', { name: '匯入', exact: true }).click()
  await expect(section).toContainText('已匯入「範例課程」')
  await page.reload()
  await section.getByRole('article', { name: '範例課程' }).getByRole('button', { name: '檢查更新' }).click()
  await expect(section).toContainText('已是最新')
})

test('不支援的瀏覽器不顯示選資料夾', async ({ page }) => {
  await page.addInitScript(() => { delete window.showDirectoryPicker })
  await page.goto('/#/settings')
  await expect(page.getByText('用電腦版的 Chrome 或 Edge')).toBeVisible()
  await expect(page.getByRole('button', { name: /Vault/ })).toHaveCount(0)
  await expect(page.getByRole('article', { name: 'Lunaria 預設內容' }).getByRole('button', { name: '檢查更新' })).toBeVisible()
  await page.getByRole('button', { name: '匯入內容包' }).click()
  await expect(page.getByRole('button', { name: '上傳 zip' })).toBeVisible()
  await expect(page.getByRole('button', { name: '選擇資料夾' })).toHaveCount(0)
})
