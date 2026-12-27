import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect, test } from '@playwright/test'

const vault = fileURLToPath(new URL('../test-results-vault/', import.meta.url))
const read = (path: string) => readFileSync(vault + path, 'utf8')

test.beforeEach(({ page }) => {
  page.on('pageerror', (e) => { throw e })
})

test('編輯卡牌筆記，複製牌組並設定啟用範圍', async ({ page }) => {
  await page.goto('/#/decks')
  await page.getByRole('link', { name: '偉特塔羅' }).click()
  await page.getByRole('button', { name: '複製牌組' }).click()
  await page.getByLabel('牌組名稱').fill('練習用')
  await page.getByRole('button', { name: '複製', exact: true }).click()
  await expect(page.getByRole('heading', { name: '練習用' })).toBeVisible()

  await page.getByRole('button', { name: '星星', exact: true }).click()
  await expect(page.getByRole('dialog').getByRole('heading', { name: '星星', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '編輯牌義與筆記' }).click()
  await page.getByLabel('我的筆記').fill('水聲\n\n## 夜晚')
  await page.getByRole('button', { name: '儲存' }).click()
  await expect(page.getByRole('dialog')).toContainText('水聲')
  await page.getByRole('button', { name: '關閉' }).click()
  const card = readdirSync(vault + '牌組/練習用', { recursive: true, encoding: 'utf8' }).find((f) => f.endsWith('星星.md'))!
  expect(read(`牌組/練習用/${card}`)).toContain('\n## 我的筆記\n\n水聲\n\n\\## 夜晚\n')

  await page.getByRole('button', { name: '設定啟用範圍' }).click()
  await page.getByRole('button', { name: '全不選' }).click()
  await expect(page.getByRole('button', { name: '儲存' })).toBeDisabled()
  await page.getByRole('button', { name: /^星星/ }).click()
  await page.getByRole('button', { name: '儲存' }).click()
  await expect(page.locator('.cards .off')).toHaveCount(77)

  await page.getByRole('button', { name: '刪除' }).click()
  await page.getByRole('button', { name: '確定刪除' }).click()
  await expect(page.getByRole('link', { name: '練習用' })).toHaveCount(0)
})

test('建立牌陣，拖曳牌位與背景圖', async ({ page }) => {
  await page.goto('/#/spreads')
  await page.getByRole('link', { name: '新增牌陣' }).click()
  await page.getByLabel('牌陣名稱').fill('兩張')
  await page.getByRole('button', { name: '加入牌位' }).click()
  const slot = page.getByRole('button', { name: /^牌位 2/ })
  const board = (await page.locator('.board').boundingBox())!
  const box = (await slot.boundingBox())!
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
  await page.mouse.down()
  await page.mouse.move(board.x + board.width * 0.8, board.y + board.height * 0.3, { steps: 4 })
  await page.mouse.up()
  await expect(page.getByLabel('X')).toHaveValue(/^(79|80)/)
  await slot.press('ArrowRight')
  await page.getByLabel('名稱', { exact: true }).fill('結果')
  await page.locator('input[type=file]').setInputFiles({ name: '08-力量.webp', mimeType: 'image/webp', buffer: readFileSync(vault + '牌組/偉特塔羅/牌圖/08-力量.webp') })
  await expect(page.locator('.picker img')).toBeVisible()

  // 離開前確認
  await page.getByRole('link', { name: '取消' }).click()
  await page.getByRole('button', { name: '繼續編輯' }).click()
  await page.getByRole('button', { name: '儲存' }).click()
  await page.getByRole('button', { name: /兩張/ }).click()
  await expect(page.getByRole('dialog').locator('li')).toHaveCount(2)
  const text = read('牌陣/兩張.md')
  expect(text).toContain('| 2 | 結果 | 8')
  expect(text).toContain('background:')
  expect(existsSync(vault + '牌陣/背景/08-力量.webp')).toBe(true)
})

test('新增選牌規則並用在新的儀式', async ({ page }) => {
  await page.goto('/#/rules')
  await page.getByRole('button', { name: '新增規則' }).click()
  await page.getByLabel('規則名稱').fill('日月')
  await page.getByLabel('太陽').check()
  await page.getByLabel('月亮').check()
  await page.getByRole('button', { name: '儲存' }).click()
  await expect(page.locator('section', { hasText: '日月' })).toContainText('月亮、太陽')

  await page.goto('/#/rituals/new')
  await page.getByLabel('儀式名稱').fill('日月冥想')
  await page.getByLabel('步驟標題').fill('抽一張')
  await page.getByLabel('種類').selectOption('塔羅抽牌')
  await page.getByLabel('選牌規則').selectOption('日月')
  await page.getByLabel('牌陣').selectOption('一張')
  await page.getByLabel('使用牌組').selectOption('偉特塔羅')
  await page.getByRole('button', { name: '加入步驟' }).click()
  await page.getByLabel('步驟標題').fill('靜坐')
  await page.getByLabel('種類').selectOption('倒數計時')
  await page.getByLabel('時間（秒）').fill('90')
  await page.getByLabel('觀想提示').fill('0:30 想著光\n全程放鬆')
  await page.getByRole('button', { name: '第 2 步往上移' }).click()
  await page.getByRole('button', { name: '儲存' }).click()

  await expect(page.locator('ol h2')).toHaveText(['靜坐', '抽一張'])
  await expect(page.getByText('倒數計時 · 01:30')).toBeVisible()
  expect(read('儀式/自訂/日月冥想.md')).toContain('### 觀想提示\n\n- 0:30 想著光\n- 全程放鬆\n')
  await page.getByRole('link', { name: '開始儀式' }).click()
  await expect(page.getByText('可抽的牌 · 2 張')).toBeVisible()
})

test('修改儀式只動到改過的步驟', async ({ page }) => {
  const path = '儀式/日常練習/日課/睡前回顧.md'
  const before = read(path)
  await page.goto('/#/rituals/daily-evening')
  await page.getByRole('link', { name: '編輯', exact: true }).click()
  await page.getByRole('button', { name: /^1\. / }).click()
  await page.getByLabel('說明').fill('換成自己的說明')
  await page.getByRole('button', { name: '儲存' }).click()
  await expect(page.getByText('換成自己的說明')).toBeVisible()
  const after = read(path)
  expect(after.slice(after.indexOf('\n## 2. '))).toBe(before.slice(before.indexOf('\n## 2. ')))
})

test('全域與儀式偏好依序套用', async ({ page }) => {
  await page.goto('/#/settings')
  await page.getByRole('button', { name: '全域偏好' }).click()
  await page.getByLabel('計時結束響鈴').selectOption('開啟')
  await page.getByRole('button', { name: '儲存' }).click()
  await expect(page.getByRole('dialog')).toHaveCount(0)

  await page.goto('/#/rituals/ritual-2')
  await page.getByRole('button', { name: '練習偏好' }).click()
  await expect(page.getByLabel('計時結束響鈴').locator('option').first()).toHaveText('沿用：開啟')
  await page.getByLabel('計時結束響鈴').selectOption('關閉')
  await page.getByRole('button', { name: '儲存' }).click()
  await page.getByRole('link', { name: '開始儀式' }).click()
  await page.getByText('調整這次的設定').click()
  await expect(page.getByLabel('計時結束響鈴').locator('option').first()).toHaveText('沿用：關閉')
})

test('補登紀錄後可在月曆、搜尋與統計看到', async ({ page }) => {
  await page.goto('/#/journal')
  await page.getByRole('button', { name: '補登紀錄' }).click()
  await page.getByLabel('名稱', { exact: true }).fill('河邊散步')
  await page.getByLabel('日期').fill('2026-02-03')
  await page.getByLabel('練習時間').fill('25')
  await page.getByLabel('執行紀錄').fill('沿著河走，聽見水鳥')
  await page.getByRole('button', { name: '儲存' }).click()
  await expect(page.getByRole('heading', { name: '2026 年 2 月' })).toBeVisible()
  await expect(page.locator('.facts')).toContainText('25:00')
  await page.getByRole('button', { name: '2026-02-04，0 筆' }).click()
  await expect(page.getByText('這天沒有紀錄')).toBeVisible()

  await page.goto('/#/search')
  await page.getByRole('searchbox').fill('水鳥 沿著')
  await page.getByRole('link', { name: /河邊散步/ }).click()
  await expect(page.getByText('聽見水鳥')).toBeVisible()

  await page.goto('/#/stats')
  await page.getByRole('button', { name: '自訂' }).click()
  await page.getByLabel('開始日期').fill('2026-02-01')
  await page.getByLabel('結束日期').fill('2026-02-28')
  await expect(page.locator('dl')).toContainText('1 次')
  await expect(page.locator('dl')).toContainText('25 分')
  await page.getByRole('button', { name: '2026-02-03，1 筆' }).click()
  await expect(page.getByRole('heading', { name: '河邊散步' })).toBeVisible()
})
