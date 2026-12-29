import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { dirname } from 'node:path'
import { fileURLToPath } from 'node:url'
import { expect, test } from '@playwright/test'

const vault = fileURLToPath(new URL('../test-results-vault/', import.meta.url))
const source = fileURLToPath(new URL('../test-results-pack/', import.meta.url)) // 與 serve.mjs 相同
const write = (path: string, text: string) => {
  mkdirSync(dirname(path), { recursive: true })
  writeFileSync(path, text)
}
const ritual = (id: string, title: string, text: string) => `---\nschema: 1\nkind: ritual\nid: ${id}\ntitle: ${title}\nseries_id: example\n---\n\n# ${title}\n\n## 1. 呼吸\n\n${text}\n`
const manifest = (version: string) => JSON.stringify({ schema: 1, id: 'example', title: '範例課程', version, requires: [{ kind: 'deck', id: 'nope', title: '練習牌組' }] })

const checkButton = /^(檢查|查看)更新$/ // 背景檢查先發現更新時文字不同

test.beforeEach(({ page }) => {
  page.on('pageerror', (e) => { throw e })
})

test('匯入內容包，更新時保留自己的修改', async ({ page }) => {
  rmSync(source, { recursive: true, force: true })
  write(source + 'lunaria-pack.json', manifest('1.0'))
  write(source + '儀式/範例課程/晨間.md', ritual('example-a', '晨間', '慢慢吸氣'))
  write(source + '儀式/範例課程/夜間.md', ritual('example-b', '夜間', '慢慢吐氣'))
  write(source + '壞掉.md', '---\nkind: [\n---\n')

  await page.goto('/#/settings')
  const section = page.getByRole('region', { name: '內容包' })
  await section.getByRole('button', { name: '匯入內容包' }).click()
  const article = section.getByRole('article', { name: '範例課程' })
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('無法匯入「範例課程」')
  await expect(dialog).toContainText('壞掉.md')

  rmSync(source + '壞掉.md')
  await dialog.getByRole('button', { name: '重新檢查' }).click()
  await expect(dialog.getByRole('region', { name: '新增' }).getByRole('listitem')).toHaveCount(2)
  await expect(dialog).toContainText('缺少「練習牌組」')
  await dialog.getByRole('button', { name: '匯入', exact: true }).click()
  await expect(section).toContainText('已匯入「範例課程」')
  await expect(section).toContainText('版本 1.0')

  await article.getByRole('button', { name: checkButton }).click()
  await expect(section).toContainText('已是最新')

  write(vault + '儀式/範例課程/晨間.md', ritual('example-a', '晨間', '我的說明'))
  write(source + '儀式/範例課程/晨間.md', ritual('example-a', '晨間', '新的說明'))
  rmSync(source + '儀式/範例課程/夜間.md')
  write(source + 'lunaria-pack.json', manifest('1.1'))
  await article.getByRole('button', { name: checkButton }).click()
  await expect(dialog).toContainText('版本 1.0 → 1.1')
  await expect(dialog.getByRole('region', { name: '移除' })).toContainText('夜間')
  const conflict = dialog.getByRole('group', { name: '晨間' })
  await expect(conflict.locator('pre')).toHaveText(['我的說明', '新的說明'])
  await expect(conflict.getByLabel('保留我的')).toBeChecked()
  await dialog.getByRole('button', { name: '套用更新' }).click()
  await expect(section).toContainText('已更新「範例課程」')
  expect(readFileSync(vault + '儀式/範例課程/晨間.md', 'utf8')).toContain('我的說明')

  // 刪除後不會加回來，但可以還原
  rmSync(vault + '儀式/範例課程/晨間.md')
  await article.getByRole('button', { name: checkButton }).click()
  await expect(section).toContainText('已是最新')
  await section.getByRole('button', { name: '查看內容' }).click()
  await dialog.getByLabel('不在 Vault 裡，加進來').check()
  await dialog.getByRole('button', { name: '套用更新' }).click()
  await expect(dialog).toHaveCount(0)
  await page.goto('/#/rituals/example-a')
  await expect(page.getByText('新的說明')).toBeVisible()
})

test('匯入整副牌組，圖片衝突時並列比較', async ({ page }) => {
  rmSync(source, { recursive: true, force: true })
  write(source + 'lunaria-pack.json', JSON.stringify({ schema: 1, id: 'example-deck', title: '範例牌組包' }))
  const folder = '牌組/範例牌組/'
  write(source + folder + '範例牌組.md', '---\nschema: 1\nkind: deck\nid: example-deck\ntitle: 範例牌組\n---\n\n# 範例牌組\n')
  mkdirSync(source + folder + '牌圖', { recursive: true })
  const sample = (name: string) => readFileSync(vault + '牌組/偉特塔羅/牌圖/' + name)
  for (let i = 0; i < 9; i++) {
    write(source + `${folder}${i}.md`, `---\nschema: 1\nkind: card\nid: example-card-${i}\ntitle: 範例牌${i}\ndeck_id: example-deck\ncard_key: example-card-${i}\ndeck_order: ${i}\n---\n\n# 範例牌${i}\n\n![](牌圖/${i}.webp)\n`)
    writeFileSync(source + `${folder}牌圖/${i}.webp`, sample('00-愚者.webp'))
  }

  await page.goto('/#/settings')
  const section = page.getByRole('region', { name: '內容包' })
  await section.getByRole('button', { name: '匯入內容包' }).click()
  const dialog = page.getByRole('dialog')
  const added = dialog.getByRole('region', { name: '新增' })
  await expect(added).toContainText('範例牌組')
  await expect(added.getByText('範例牌0')).toBeHidden() // 整副牌收合
  await added.getByText('卡牌 9 個').click()
  await expect(added.getByText('範例牌0')).toBeVisible()
  await dialog.getByRole('button', { name: '匯入', exact: true }).click()
  await expect(section).toContainText('已匯入「範例牌組包」')

  writeFileSync(vault + `${folder}牌圖/0.webp`, sample('01-魔術師.webp'))
  writeFileSync(source + `${folder}牌圖/0.webp`, sample('17-星星.webp'))
  await section.getByRole('article', { name: '範例牌組包' }).getByRole('button', { name: checkButton }).click()
  const conflict = dialog.getByRole('group', { name: '0.webp' })
  for (const name of ['我的0.webp', '新版0.webp']) {
    await expect.poll(() => conflict.getByAltText(name).evaluate((e: HTMLImageElement) => e.naturalWidth)).toBeGreaterThan(0)
  }
  await conflict.getByLabel('採用新版').check()
  await dialog.getByRole('button', { name: '套用更新' }).click()
  await expect(section).toContainText('已更新「範例牌組包」')
  expect(readFileSync(vault + `${folder}牌圖/0.webp`).equals(sample('17-星星.webp'))).toBe(true)

  await page.goto('/#/decks/example-deck')
  await expect(page.locator('img').first()).toBeVisible()
})

test('兩個內容包有相同內容時，由先匯入的管理，也能接手', async ({ page }) => {
  await page.goto('/#/settings')
  const section = page.getByRole('region', { name: '內容包', exact: true })
  const dialog = page.getByRole('dialog')
  const path = '儀式/共用/共用儀式.md'
  const importPack = async (id: string, title: string, text: string) => {
    rmSync(source, { recursive: true, force: true })
    write(source + 'lunaria-pack.json', JSON.stringify({ schema: 1, id, title }))
    write(source + path, ritual('example-shared', '共用儀式', text))
    await section.getByRole('button', { name: '匯入內容包' }).click()
    await expect(dialog).toContainText(`匯入「${title}」`)
  }
  await importPack('first', '先匯入', '甲的說明')
  await dialog.getByRole('button', { name: '匯入', exact: true }).click()
  await expect(section).toContainText('已匯入「先匯入」')

  await importPack('later', '後匯入', '乙的說明')
  const owned = dialog.getByRole('region', { name: '由其他內容包管理' })
  await expect(owned).toContainText('由「先匯入」管理，內容不同')
  await owned.getByLabel('改由這包管理').check()
  await dialog.getByRole('button', { name: '匯入', exact: true }).click()
  await expect(section).toContainText('已匯入「後匯入」')
  expect(readFileSync(vault + path, 'utf8')).toContain('乙的說明')
})

test('預設內容也是內容包，刪除後可以還原', async ({ page }) => {
  await page.goto('/#/settings')
  const builtin = page.getByRole('region', { name: '內容包', exact: true }).getByRole('article', { name: 'Lunaria 預設內容' })
  const dialog = page.getByRole('dialog')
  const path = vault + '牌陣/六芒星牌陣.md'
  const original = readFileSync(path, 'utf8')
  await expect(builtin).toContainText('隨 Lunaria 提供')
  await expect(builtin.getByRole('button', { name: /來源/ })).toHaveCount(0)

  rmSync(path)
  await builtin.getByRole('button', { name: checkButton }).click()
  await expect(builtin).toContainText('已是最新')
  await builtin.getByRole('button', { name: '查看內容' }).click()
  await dialog.getByRole('listitem').filter({ hasText: '六芒星牌陣' }).getByLabel('不在 Vault 裡，加進來').check()
  await dialog.getByRole('button', { name: '套用更新' }).click()
  await expect(dialog).toHaveCount(0)
  expect(readFileSync(path, 'utf8')).toBe(original)
})

test('有更新時顯示標記，可以逐項取消、略過與停止追蹤', async ({ page }) => {
  rmSync(source, { recursive: true, force: true })
  write(source + 'lunaria-pack.json', JSON.stringify({ schema: 1, id: 'notify', title: '提示課程' }))
  const folder = '儀式/提示課程/'
  write(source + folder + '甲.md', ritual('notify-a', '甲儀式', '一'))
  await page.goto('/#/settings')
  const section = page.getByRole('region', { name: '內容包', exact: true })
  const article = section.getByRole('article', { name: '提示課程' })
  const dialog = page.getByRole('dialog')
  const dot = page.locator('header').getByRole('img', { name: '有更新' })
  await section.getByRole('button', { name: '匯入內容包' }).click()
  await dialog.getByRole('button', { name: '匯入', exact: true }).click()
  await expect(article).toBeVisible()
  await expect(article).not.toContainText('有更新')

  write(source + folder + '甲.md', ritual('notify-a', '甲儀式', '二'))
  write(source + folder + '乙.md', ritual('notify-b', '乙儀式', '一'))
  write(source + folder + '丙.md', ritual('notify-c', '丙儀式', '一'))
  await page.reload()
  await expect(dot).toBeVisible()
  await article.getByRole('button', { name: '查看更新' }).click()
  await dialog.getByRole('listitem').filter({ hasText: '甲儀式' }).getByLabel('更新').uncheck()
  await dialog.getByRole('listitem').filter({ hasText: '乙儀式' }).getByLabel('新增').uncheck()
  await dialog.getByRole('button', { name: '套用更新' }).click()
  await expect(section).toContainText('已更新「提示課程」')
  await expect(article).not.toContainText('有更新')
  expect(readFileSync(vault + folder + '甲.md', 'utf8')).toContain('一')
  expect(existsSync(vault + folder + '乙.md')).toBe(false)
  expect(existsSync(vault + folder + '丙.md')).toBe(true)

  write(source + folder + '丙.md', ritual('notify-c', '丙儀式', '二'))
  await page.reload()
  await article.getByRole('button', { name: '查看更新' }).click()
  await dialog.getByRole('button', { name: '略過這一版' }).click()
  await expect(section).toContainText('已略過「提示課程」這一版')
  await expect(article.getByRole('button', { name: '檢查更新' })).toBeVisible()

  write(source + folder + '丙.md', ritual('notify-c', '丙儀式', '三'))
  await page.reload()
  await expect(article).toContainText('有更新')
  await article.getByRole('button', { name: '停止追蹤' }).click()
  await expect(article).toContainText('已停止追蹤')
  await expect(article).not.toContainText('有更新')
  await article.getByRole('button', { name: '重新追蹤' }).click()
  await expect(article).toContainText('有更新')
  await article.getByRole('button', { name: '停止追蹤' }).click() // 不影響其他測試
})

test('取消牌組時一併取消卡牌與圖片', async ({ page }) => {
  rmSync(source, { recursive: true, force: true })
  write(source + 'lunaria-pack.json', JSON.stringify({ schema: 1, id: 'linked', title: '牽連牌組包' }))
  const folder = '牌組/牽連牌組/'
  write(source + folder + '牌組.md', '---\nschema: 1\nkind: deck\nid: linked-deck\ntitle: 牽連牌組\n---\n')
  for (const i of [1, 2]) {
    write(source + `${folder}${i}.md`, `---\nschema: 1\nkind: card\nid: linked-${i}\ntitle: 牽連牌${i}\ndeck_id: linked-deck\ncard_key: linked-${i}\n---\n\n![](${i}.webp)\n`)
    writeFileSync(source + `${folder}${i}.webp`, readFileSync(vault + '牌組/偉特塔羅/牌圖/00-愚者.webp'))
  }
  await page.goto('/#/settings')
  const section = page.getByRole('region', { name: '內容包', exact: true })
  await section.getByRole('button', { name: '匯入內容包' }).click()
  const boxes = page.getByRole('dialog').getByRole('region', { name: '新增' }).getByRole('checkbox')
  await expect(boxes).toHaveCount(5)
  const deck = page.getByRole('dialog').getByRole('listitem').filter({ hasText: '牽連牌組' }).getByRole('checkbox')
  await deck.uncheck()
  for (const box of await boxes.all()) await expect(box).not.toBeChecked()
  await deck.check()
  for (const box of await boxes.all()) await expect(box).toBeChecked()
  await page.getByRole('dialog').getByRole('button', { name: '取消' }).click()
})

test('兩邊改了卡牌的不同段落時自動合併', async ({ page }) => {
  rmSync(source, { recursive: true, force: true })
  write(source + 'lunaria-pack.json', JSON.stringify({ schema: 1, id: 'merge', title: '合併牌組包' }))
  const folder = '牌組/合併牌組/'
  const card = (upright: string, notes: string) => `---\nschema: 1\nkind: card\nid: merge-1\ntitle: 合併牌\ndeck_id: merge-deck\ncard_key: merge-1\n---\n\n# 合併牌\n\n## 正位\n\n${upright}\n\n## 我的筆記\n${notes}`
  write(source + folder + '牌組.md', '---\nschema: 1\nkind: deck\nid: merge-deck\ntitle: 合併牌組\n---\n')
  write(source + folder + '1.md', card('舊牌義', ''))
  await page.goto('/#/settings')
  const section = page.getByRole('region', { name: '內容包', exact: true })
  const dialog = page.getByRole('dialog')
  await section.getByRole('button', { name: '匯入內容包' }).click()
  await dialog.getByRole('button', { name: '匯入', exact: true }).click()
  await expect(section).toContainText('已匯入「合併牌組包」')

  write(vault + folder + '1.md', card('舊牌義', '\n我的心得\n'))
  write(source + folder + '1.md', card('新牌義', ''))
  await section.getByRole('article', { name: '合併牌組包' }).getByRole('button', { name: checkButton }).click()
  const merged = dialog.getByRole('region', { name: '自動合併' })
  await expect(merged.getByLabel('合併', { exact: true })).toBeChecked()
  await merged.getByText('看會改變的段落').click()
  await expect(merged.locator('pre')).toHaveText(['舊牌義', '新牌義'])
  await dialog.getByRole('button', { name: '套用更新' }).click()
  await expect(section).toContainText('已更新「合併牌組包」')
  expect(readFileSync(vault + folder + '1.md', 'utf8')).toBe(card('新牌義', '\n我的心得\n'))
})
