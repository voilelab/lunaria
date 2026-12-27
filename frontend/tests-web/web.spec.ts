import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect, test } from '@playwright/test'

const back = fileURLToPath(new URL('../src/assets/back.webp', import.meta.url))

test.beforeEach(({ page }) => {
  page.on('pageerror', (e) => { throw e })
})

test('抽牌紀錄在重新載入後仍在', async ({ page }) => {
  await page.goto('/#/rituals/daily-card/start')
  await page.getByLabel('意圖或問題').fill('網頁版的意圖')
  await page.getByRole('button', { name: '開始儀式' }).click()
  for (const step of ['坐好', '', '']) {
    if (step) await expect(page.getByRole('heading', { name: step })).toBeVisible()
    await page.getByRole('button', { name: '下一步' }).click()
  }
  await page.getByRole('button', { name: '抽牌', exact: true }).click()
  await page.getByRole('button', { name: '指引，點選翻開' }).click()
  const card = page.locator('.board img[src^="blob:"]')
  await expect.poll(() => card.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0)

  await page.reload()
  await expect(card).toBeVisible()
  await page.goto('/#/journal')
  await expect(page.getByText('網頁版的意圖')).toBeVisible()
})

test('從檔案加入牌圖', async ({ page }) => {
  await page.goto('/#/decks/rws')
  const chooser = page.waitForEvent('filechooser')
  await page.getByRole('button', { name: /加入.*(牌|圖)/ }).click()
  await (await chooser).setFiles({ name: '新的牌.webp', mimeType: 'image/webp', buffer: readFileSync(back) })
  await expect(page.getByRole('button', { name: '新的牌' })).toBeVisible()
  await page.reload()
  await expect(page.getByRole('button', { name: '新的牌' })).toBeVisible()
})

test('同時只有一個分頁能使用', async ({ page, context }) => {
  await page.goto('/')
  await expect(page.getByText('觀測書桌')).toBeVisible()
  const other = await context.newPage()
  await other.goto('/')
  await expect(other.getByText('已在另一個分頁開啟')).toBeVisible()
  await page.close()
  await expect(other.getByText('觀測書桌')).toBeVisible()
})
