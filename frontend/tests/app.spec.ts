import { appendFileSync, renameSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect, test, type Page } from '@playwright/test'

const vault = fileURLToPath(new URL('../test-results-vault/', import.meta.url))
const loaded = (page: Page) => page.locator('img').evaluateAll((list) => list.every((i) => (i as HTMLImageElement).complete && (i as HTMLImageElement).naturalWidth > 0))

test.beforeEach(({ page }) => {
  page.on('pageerror', (e) => { throw e })
})

test('首頁列出儀式與最近紀錄', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByText('觀測書桌')).toBeVisible()
  await expect(page.getByRole('link', { name: '冥想放空儀式' })).toBeVisible()
  await page.getByRole('link', { name: /一日一牌.*12 \/ 26/ }).click()
  await expect(page.getByText('星星・正位')).toBeVisible()
  await expect(page.getByText('偉特塔羅 · 一張 · 僅正位')).toBeVisible()
  await expect(page.getByText('傍晚散步時')).toBeVisible()
})

test('儀式顯示步驟與綁定的牌組', async ({ page }) => {
  await page.goto('/#/rituals')
  await page.getByRole('link', { name: /一日一牌/ }).click()
  await expect(page.getByRole('heading', { name: '看這張牌' })).toBeVisible()
  await expect(page.getByText('倒數計時 · 02:00')).toBeVisible()
  await page.getByRole('link', { name: '偉特塔羅' }).click()
  await expect(page.getByRole('heading', { name: '偉特塔羅' })).toBeVisible()

  await page.goto('/#/rituals/ritual-1')
  await expect(page.getByText('開始時選擇')).toBeVisible()
})

test('瀏覽牌組與卡牌，圖片可載入', async ({ page }) => {
  await page.goto('/#/decks')
  await page.getByRole('link', { name: '偉特塔羅' }).click()
  await page.getByRole('searchbox').fill('力量')
  await expect(page.locator('.cards button')).toHaveCount(1)
  await expect.poll(() => loaded(page)).toBe(true)
  await page.getByRole('button', { name: '力量' }).click()
  await expect(page.getByRole('dialog')).toContainText('以耐心和溫柔安撫本能')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)
})

test('預覽牌陣', async ({ page }) => {
  await page.goto('/#/spreads')
  await page.getByRole('button', { name: /凱爾特十字/ }).click()
  await expect(page.getByRole('dialog').locator('li')).toHaveCount(10)
})

test('重新掃描後顯示外部修改', async ({ page }) => {
  renameSync(vault + '儀式/基本/冥想放空儀式.md', vault + '儀式/基本/改過檔名.md')
  appendFileSync(vault + '儀式/基本/改過檔名.md', '\n### 觀想提示\n\n- 1:00 外部加入的提示\n')
  writeFileSync(vault + '壞掉.md', '---\nkind: [\n---\n')
  await page.goto('/#/settings')
  await page.getByRole('button', { name: '重新掃描' }).click()
  await expect(page.getByText('壞掉.md')).toBeVisible()
  await page.goto('/#/rituals/ritual-2')
  await expect(page.getByText('外部加入的提示')).toBeVisible()
})

test('只提供 Vault 內的圖片', async ({ request }) => {
  const get = (path: string) => request.get('/vault/' + path)
  const image = await get(encodeURI('牌組/偉特塔羅/牌圖/08-力量.webp'))
  expect(image.headers()['content-type']).toBe('image/webp')
  expect((await get(encodeURI('00-從這裡開始.md'))).status()).toBe(404)
  expect((await get('..%2F..%2Fpackage.json')).status()).toBe(404)
})
