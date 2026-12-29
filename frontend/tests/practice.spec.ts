import { mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect, test, type Page } from '@playwright/test'

const vault = fileURLToPath(new URL('../test-results-vault/', import.meta.url))
const next = (page: Page) => page.getByRole('button', { name: '下一步' }).click()

/** 讀取最新的一篇日誌。 */
function latestEntry(title: string) {
  const files = readdirSync(vault + '日誌', { recursive: true, encoding: 'utf8' }).filter((f) => f.endsWith(`${title}.md`)).sort()
  return readFileSync(`${vault}日誌/${files.at(-1)}`, 'utf8')
}

test.beforeEach(({ page }) => {
  page.on('pageerror', (e) => { throw e })
})

test('完整執行一日一牌並寫成日誌', async ({ page }) => {
  await page.goto('/#/rituals/daily-card')
  await page.getByRole('button', { name: '看講解動畫' }).first().click()
  await expect(page.getByText('放鬆肩膀，保持自然呼吸')).toBeVisible()
  await page.getByRole('link', { name: '開始儀式' }).click()

  await expect(page.getByText('偉特塔羅 · 大阿卡納 · 一張 · 僅正位')).toBeVisible()
  await page.getByLabel('意圖或問題').fill('今天想觀察什麼')
  await page.getByLabel('執行前心情').fill('分心')
  await page.getByText('調整這次的設定').click()
  await page.getByLabel('觀想時間（秒）').fill('1')
  await expect(page.getByText('觀想 00:01')).toBeVisible()
  await page.getByRole('button', { name: '開始儀式' }).click()

  await expect(page.getByRole('heading', { name: '坐好' })).toBeVisible()
  await next(page)
  await expect(page.locator('figcaption')).toContainText('放鬆雙腳與腿部')
  await page.getByText('步驟筆記').click()
  await page.getByLabel('步驟筆記').fill('肩膀|很緊\n慢慢放鬆')
  await next(page)
  await next(page)

  // 翻牌前不能繼續
  await expect(page.getByRole('button', { name: '下一步' })).toBeDisabled()
  await page.getByRole('button', { name: '抽牌', exact: true }).click()
  await expect(page.getByText('翻開所有的牌後繼續')).toBeVisible()
  await expect(page.getByRole('button', { name: '下一步' })).toBeDisabled()
  expect(latestEntry('一日一牌')).toContain('| 1 | 指引 | 牌背 |  |  |')
  await page.getByRole('button', { name: '指引，點選翻開' }).click()
  await next(page)

  await expect(page.getByRole('heading', { name: '看這張牌' })).toBeVisible()
  await expect(page.locator('.faces img')).toBeVisible()
  await expect(page.getByText('時間到')).toBeVisible()
  await next(page)
  await page.getByRole('button', { name: '完成儀式' }).click()
  await page.getByLabel('執行後心情').fill('平靜')
  await page.getByLabel('當下感受').fill('留意到水流')
  await page.getByRole('button', { name: '儲存並結束' }).click()

  await expect(page.getByText('分心 → 平靜')).toBeVisible()
  await expect(page.getByText('留意到水流')).toBeVisible()
  const text = latestEntry('一日一牌')
  for (const part of ['status: completed', 'observe_seconds: 1', 'deck_name: 偉特塔羅', '今天想觀察什麼', '肩膀\\|很緊<br>慢慢放鬆 |', '| 看這張牌 | 1 | 完成 |']) expect(text).toContain(part)
  expect(text).not.toContain('lunaria-hidden')
  expect(text).not.toContain('current_step')

  await page.getByLabel('補寫回顧').fill('晚上又想起這張牌')
  await page.getByRole('button', { name: '加入回顧' }).click()
  await expect(page.locator('section', { hasText: '後續回顧' })).toContainText('晚上又想起這張牌')
  await page.getByRole('button', { name: '編輯' }).click()
  await page.getByLabel('天氣').selectOption('起霧')
  await page.getByRole('button', { name: '儲存' }).click()
  await expect(page.locator('.facts')).toContainText('起霧')
  expect(latestEntry('一日一牌')).toContain('weather: 起霧')
})

test('離開後從原本的牌接續', async ({ page }) => {
  await page.goto('/#/rituals/ritual-1/start')
  await expect(page.getByText('請選擇牌組')).toBeVisible()
  await expect(page.getByRole('button', { name: '開始儀式' })).toBeDisabled()
  await page.getByLabel(/^牌組/).selectOption('偉特塔羅')
  await page.getByText('調整這次的設定').click()
  await page.getByLabel('牌陣').selectOption('過去・現在・未來')
  await page.getByRole('button', { name: '開始儀式' }).click()
  await page.getByRole('button', { name: '抽牌', exact: true }).click()
  await page.getByRole('button', { name: '現在，點選翻開' }).click()
  const face = await page.locator('.tarot li strong').textContent()
  const before = latestEntry('塔羅抽牌')

  await page.reload()
  await expect(page.locator('.tarot li strong')).toHaveText(face!)
  await page.getByRole('link', { name: '暫時離開' }).click()
  await page.locator('.active').getByRole('link', { name: '繼續' }).click()
  await expect(page.locator('.tarot li strong')).toHaveText(face!)
  expect(latestEntry('塔羅抽牌').match(/lunaria-hidden.*/)![0]).toBe(before.match(/lunaria-hidden.*/)![0])

  await page.getByRole('button', { name: '全部翻開' }).click()
  await expect(page.locator('.tarot li strong')).toHaveCount(3)
  await page.getByRole('button', { name: '提前結束' }).click()
  await page.getByRole('button', { name: '捨棄這次練習' }).click()
  await page.getByRole('button', { name: '確定捨棄' }).click()
  await expect(page.getByText('尚未結束的練習')).toHaveCount(0)
  expect(readdirSync(vault + '.trash', { recursive: true, encoding: 'utf8' }).some((f) => f.includes('塔羅抽牌'))).toBe(true)
})

test('牌組的逆位預設只在沒有其他設定時採用', async ({ page }) => {
  await page.goto('/#/decks')
  await page.getByRole('button', { name: '新增牌組' }).click()
  await page.getByLabel('牌組名稱').fill('只看正位')
  await page.getByLabel('逆位預設').selectOption('僅正位')
  await page.getByRole('button', { name: '儲存' }).click()
  await expect(page.getByRole('heading', { name: '只看正位' })).toBeVisible()
  const file = vault + '牌組/只看正位/只看正位.md'
  expect(readFileSync(file, 'utf8')).toContain('allow_reversed: false')

  await page.goto('/#/rituals/ritual-1/start')
  await page.getByLabel(/^牌組/).selectOption('只看正位')
  await expect(page.locator('.summary')).toContainText('僅正位（依牌組）')
  await page.getByText('調整這次的設定').click()
  await expect(page.getByLabel('允許逆位')).toContainText('沿用：依牌組')
  await page.getByLabel(/^牌組/).selectOption('偉特塔羅')
  await expect(page.locator('.summary')).toContainText('允許逆位')
  await page.getByLabel(/^牌組/).selectOption('只看正位')
  await page.getByLabel('允許逆位').selectOption('開啟')
  await expect(page.locator('.summary')).toContainText('允許逆位')

  await page.goto('/#/decks')
  await page.getByRole('link', { name: '只看正位' }).click()
  await page.getByRole('button', { name: '編輯資料' }).click()
  await expect(page.getByLabel('逆位預設')).toHaveValue('false')
  await page.getByLabel('逆位預設').selectOption('未指定')
  await page.getByRole('button', { name: '儲存' }).click()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  expect(readFileSync(file, 'utf8')).not.toContain('allow_reversed')
})

test('冥想提示依時間出現，暫停時停住', async ({ page }) => {
  writeFileSync(vault + '儀式/基本/提示測試.md', '---\nschema: 1\nkind: ritual\nid: prompt-test\ntitle: 提示測試\n---\n\n# 提示測試\n\n## 1. 呼吸\n\n<!-- lunaria-step {"kind":"breath","seconds":600,"action":"breathing"} -->\n\n### 觀想提示\n\n- 0:00 感受地面\n- 0:02 回到呼吸\n- 全程放鬆\n')
  await page.goto('/#/settings')
  await page.getByRole('button', { name: '重新掃描' }).click()
  await page.goto('/#/rituals/prompt-test/start')
  await page.getByRole('button', { name: '開始儀式' }).click()
  await expect(page.locator('.prompts')).toContainText('感受地面')
  await expect(page.locator('.prompts')).toContainText('全程放鬆')
  await page.getByRole('button', { name: '暫停', exact: true }).click()
  await expect(page.locator('figcaption')).toHaveText('放鬆，保持自然呼吸')
  const clock = await page.getByRole('timer').textContent()
  await page.waitForTimeout(1500)
  await expect(page.getByRole('timer')).toHaveText(clock!)
  await page.getByRole('button', { name: '繼續計時' }).click()
  await expect(page.locator('.prompts')).toContainText('回到呼吸')
  await expect(page.locator('.prompts')).not.toContainText('感受地面')
  await page.getByRole('button', { name: '完成儀式' }).click()
  await page.getByRole('button', { name: '儲存並結束' }).click()
  await expect(page.locator('.facts')).toContainText('提前結束')
  expect(latestEntry('提示測試')).toContain('paused: true')
})

const builtin = fileURLToPath(new URL('../../starter/motions/', import.meta.url))

test('內建動畫都能播放，自訂動畫寫錯時改用內建版本', async ({ page }) => {
  const actions = readdirSync(builtin).map((f) => JSON.parse(readFileSync(builtin + f, 'utf8')).id as string)
  const steps = actions.map((a) => `## ${a}\n\n<!-- lunaria-step {"kind":"text","action":"${a}","direction":"west","point":"solar"} -->\n`).join('\n')
  writeFileSync(vault + '儀式/基本/動畫測試.md', `---\nschema: 1\nkind: ritual\nid: motion-test\ntitle: 動畫測試\n---\n\n# 動畫測試\n\n${steps}`)
  mkdirSync(vault + '動畫', { recursive: true })
  const star = vault + '動畫/五芒星.json'
  writeFileSync(star, readFileSync(builtin + '五芒星.json', 'utf8').replace('"lunge"', '"dance"'))
  await page.goto('/#/settings')
  await page.getByRole('button', { name: '重新掃描' }).click()
  await page.goto('/#/rituals/motion-test')
  await expect(page.getByRole('button', { name: '看講解動畫' })).toHaveCount(actions.length)
  for (const [i, action] of actions.entries()) {
    await page.locator('li').nth(i).getByRole('button', { name: '看講解動畫' }).click()
    await expect(page.locator('figcaption')).not.toBeEmpty()
    if (action === 'star') await expect(page.getByText('已改用內建版本')).toContainText('dance')
    else await expect(page.getByRole('alert')).toHaveCount(0)
    await page.locator('li').nth(i).getByRole('button', { name: '收起動畫' }).click()
  }
})
