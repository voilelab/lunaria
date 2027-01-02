import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect, test, type Page } from '@playwright/test'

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
  const card = page.locator('.board img:not([src*="/back-"])')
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

test('從設定頁開啟 GitHub', async ({ page, context }) => {
  const url = 'https://github.com/voilelab/lunaria'
  await context.route(url, (route) => route.fulfill({ body: '' }))
  await page.goto('/#/settings')
  const popup = context.waitForEvent('page')
  await page.getByRole('link', { name: 'GitHub' }).click()
  await expect(await popup).toHaveURL(url)
})

/** 瀏覽器內還沒下載的牌圖數。 */
const missing = (page: Page) => page.evaluate(() => new Promise<number>((done) => {
  indexedDB.open('lunaria').onsuccess = (event) => {
    const db = (event.target as IDBOpenDBRequest).result
    db.transaction('files').objectStore('files').getAll().onsuccess = (e) => {
      done((e.target as IDBRequest<unknown[]>).result.filter((value) => typeof value === 'string').length)
      db.close()
    }
  }
}))

test('牌圖下載失敗時仍能進入，下次啟動補齊', async ({ page }) => {
  await page.route(/\.webp$/, (route) => /back-|sky-/.test(route.request().url()) ? route.continue() : route.abort())
  await page.goto('/#/decks/rws')
  await expect(page.locator('.cards img').first()).toBeAttached()
  expect(await missing(page)).toBeGreaterThan(0)

  // 不能默默複製出沒有圖的牌組
  await page.getByRole('button', { name: '複製牌組' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: '複製', exact: true }).click()
  await expect(dialog.getByRole('alert')).toContainText('牌圖還沒下載完')

  await page.unrouteAll()
  await page.reload()
  await expect.poll(() => missing(page)).toBe(0)

  // 之後不再需要網路上的牌圖
  await page.route(/\/\d\d-.*\.webp/, (route) => route.abort())
  await page.reload()
  const image = page.locator('.cards img').first()
  await expect(image).toHaveAttribute('src', /^blob:/)
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(1)
})

const CARD = /\/\d\d-.*\.webp/

test('背景下載不擋住畫面上的牌圖，並顯示剩餘張數', async ({ page }) => {
  let release = () => {}
  const held = new Promise<void>((done) => { release = done })
  let fetching = 0
  await page.route(CARD, async (route) => {
    if (route.request().resourceType() === 'fetch') {
      fetching++
      await held
    }
    await route.continue()
  })
  await page.goto('/#/decks/rws')
  const last = page.locator('.cards img').last()
  await last.scrollIntoViewIfNeeded()
  await expect.poll(() => last.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(1)
  expect(fetching).toBe(4)

  await page.goto('/#/settings')
  await expect(page.getByText('還有 78 張')).toBeVisible()
  release()
  await expect(page.getByText('牌圖下載中')).toBeHidden()
  expect(await missing(page)).toBe(0)
})

test('牌圖下載失敗後可以重試', async ({ page }) => {
  await page.route(CARD, (route) => route.abort())
  await page.goto('/#/settings')
  await expect(page.getByText('78 張牌圖沒有下載成功')).toBeVisible()
  await page.unrouteAll()
  await page.getByRole('button', { name: '重試' }).click()
  await expect(page.getByText('沒有下載成功')).toBeHidden()
  await expect.poll(() => missing(page)).toBe(0)
})

test('載入時顯示進度，失敗時可以重試', async ({ page }) => {
  let release = () => {}
  const held = new Promise<void>((done) => { release = done })
  await page.route(/\.wasm$/, async (route) => { await held; await route.abort() })
  await page.goto('/')
  await expect(page.getByRole('progressbar', { name: '載入進度' })).toBeVisible()
  release()
  await expect(page.getByRole('alert')).toContainText('無法啟動')
  await page.unrouteAll()
  await page.getByRole('button', { name: '重新載入' }).click()
  await expect(page.getByText('觀測書桌')).toBeVisible()
})

test('可以安裝成 App', async ({ page }) => {
  await page.goto('/')
  const client = await page.context().newCDPSession(page)
  const { url, errors } = await client.send('Page.getAppManifest')
  expect(url).toContain('manifest.webmanifest')
  expect(errors).toEqual([])
  const { icons } = await (await page.request.get(url)).json() as { icons: { src: string }[] }
  for (const { src } of icons) {
    expect((await page.request.get(new URL(src, url).href)).headers()['content-type']).toBe('image/png')
  }
  const { installabilityErrors } = await client.send('Page.getInstallabilityErrors')
  expect(installabilityErrors.filter(({ errorId }) => errorId !== 'in-incognito')).toEqual([])
})

test.describe('手機', () => {
  test.use({ viewport: { width: 390, height: 664 } })

  test('用底部導覽列切換頁面，內容不超出畫面', async ({ page }) => {
    const fits = () => expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await page.goto('/')
    const bar = page.getByRole('navigation', { name: '主選單' })
    for (const name of ['儀式', '儀式日誌', '牌組']) {
      await bar.getByRole('link', { name, exact: true }).click()
      await expect(page.getByRole('heading', { name, exact: true, level: 1 })).toBeVisible()
      await fits()
    }
    for (const name of ['練習統計', '牌陣', '選牌規則', '搜尋', '設定']) {
      await bar.getByRole('button', { name: '更多' }).click()
      await page.getByRole('dialog').getByRole('link', { name }).click()
      await expect(page.getByRole('dialog')).toBeHidden()
      await expect(page.getByRole('heading', { name, exact: true, level: 1 })).toBeVisible()
      await fits()
    }
  })

  test('日誌在列表與內文之間切換', async ({ page }) => {
    await page.goto('/#/journal')
    const list = page.getByRole('navigation', { name: '日誌列表' })
    await expect(page.getByRole('article')).toBeHidden()
    await list.getByRole('link').first().click()
    await expect(page.getByRole('article')).toBeVisible()
    await expect(list).toBeHidden()
    await page.goBack()
    await expect(list).toBeVisible()
    await list.getByRole('link').first().click()
    await page.getByRole('link', { name: '全部日誌' }).click()
    await expect(list).toBeVisible()
  })
})

test('檢查預設內容的更新', async ({ page }) => {
  await page.goto('/#/settings')
  const builtin = page.getByRole('article', { name: 'Lunaria 預設內容' })
  await builtin.getByRole('button', { name: '檢查更新' }).click()
  await expect(builtin).toContainText('已是最新')
  await builtin.getByRole('button', { name: '查看內容' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('更新「Lunaria 預設內容」')
  await expect(dialog.getByRole('listitem')).toHaveCount(0) // 新 Vault 與內建內容完全相同
})
