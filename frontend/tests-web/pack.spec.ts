import { crc32 } from 'node:zlib'
import { expect, test, type Page } from '@playwright/test'

test.beforeEach(({ page }) => {
  page.on('pageerror', (e) => { throw e })
})

/** 產生不壓縮的 zip。 */
function zip(files: Record<string, string>): Buffer {
  const parts: Buffer[] = [], index: Buffer[] = []
  let offset = 0
  for (const [path, text] of Object.entries(files)) {
    const name = Buffer.from(path), data = Buffer.from(text)
    const common = Buffer.alloc(26)
    common.writeUInt16LE(20, 0)
    common.writeUInt16LE(0x800, 2) // 檔名為 UTF-8
    common.writeUInt32LE(crc32(data), 10)
    common.writeUInt32LE(data.length, 14)
    common.writeUInt32LE(data.length, 18)
    common.writeUInt16LE(name.length, 22)
    const entry = Buffer.alloc(14)
    entry.writeUInt32LE(offset, 10)
    index.push(Buffer.from('PK\x01\x02\x14\0'), common, entry, name)
    const local = [Buffer.from('PK\x03\x04'), common, name, data]
    parts.push(...local)
    offset += local.reduce((sum, b) => sum + b.length, 0)
  }
  const central = Buffer.concat(index)
  const end = Buffer.alloc(22)
  end.write('PK\x05\x06')
  end.writeUInt16LE(Object.keys(files).length, 8)
  end.writeUInt16LE(Object.keys(files).length, 10)
  end.writeUInt32LE(central.length, 12)
  end.writeUInt32LE(offset, 16)
  return Buffer.concat([...parts, central, end])
}

const ritual = (text: string) => `---\nschema: 1\nkind: ritual\nid: remote-a\ntitle: 晨間\nseries_id: example\n---\n\n# 晨間\n\n## 1. 呼吸\n\n${text}\n`
const pack = (version: string, text: string) => ({
  'lunaria-pack.json': JSON.stringify({ schema: 1, id: 'example', title: '範例課程', version }),
  '儀式/範例課程/晨間.md': ritual(text),
})

async function openDialog(page: Page) {
  await page.goto('/#/settings')
  const section = page.getByRole('region', { name: '內容包' })
  await section.getByRole('button', { name: '匯入內容包' }).click()
  return { section, dialog: page.getByRole('dialog'), article: section.getByRole('article', { name: '範例課程' }) }
}

test('上傳 zip 匯入與更新內容包', async ({ page }) => {
  const { section, dialog, article } = await openDialog(page)
  const upload = async (name: string, buffer: Buffer) => {
    const chooser = page.waitForEvent('filechooser')
    await dialog.getByRole('button', { name: '上傳 zip' }).click()
    await (await chooser).setFiles({ name, mimeType: 'application/zip', buffer })
  }
  await upload('壞掉.zip', Buffer.from('不是 zip'))
  await expect(dialog.getByRole('alert')).toContainText('這不是 zip 檔')

  // 模擬選取後檔案已不存在
  await page.evaluate(() => {
    const original = File.prototype.arrayBuffer
    File.prototype.arrayBuffer = () => {
      File.prototype.arrayBuffer = original
      return Promise.reject(new DOMException('', 'NotFoundError'))
    }
  })
  await upload('不見了.zip', zip(pack('1.0', '慢慢吸氣')))
  await expect(dialog.getByRole('alert')).toContainText('無法讀取「不見了.zip」')

  const nested = Object.fromEntries(Object.entries(pack('1.0', '慢慢吸氣')).map(([path, text]) => [`課程-main/${path}`, text]))
  await upload('課程.zip', zip(nested))
  await expect(dialog).toContainText('版本 1.0 · 課程.zip')
  await dialog.getByRole('button', { name: '匯入', exact: true }).click()
  await expect(section).toContainText('已匯入「範例課程」')
  await expect(article.getByRole('button', { name: '檢查更新' })).toHaveCount(0)

  await article.getByRole('button', { name: '選擇來源' }).click()
  await upload('課程.zip', zip(pack('1.1', '慢慢吐氣')))
  await dialog.getByRole('button', { name: '套用更新' }).click()
  await expect(article).toContainText('版本 1.1')
  await page.reload()
  await page.goto('/#/rituals/remote-a')
  await expect(page.getByText('慢慢吐氣')).toBeVisible()
})

test('從 GitHub 匯入內容包，有新 commit 時提示', async ({ page }) => {
  let commit = 'a'.repeat(40)
  let files: Record<string, string> = pack('1.0', '慢慢吸氣')
  let downloads = 0
  const headers = { 'Access-Control-Allow-Origin': '*' }
  await page.route('https://api.github.com/repos/example/course/**', (route) => {
    const path = new URL(route.request().url()).pathname
    if (path.endsWith('/commits/HEAD')) return route.fulfill({ headers, body: commit })
    expect(path).toContain('/git/trees/' + commit)
    return route.fulfill({ headers, json: { tree: Object.entries(files).map(([path, text]) => ({ path, mode: '100644', type: 'blob', size: Buffer.byteLength(text) })) } })
  })
  await page.route('https://raw.githubusercontent.com/example/course/**', (route) => {
    downloads++
    const path = decodeURIComponent(new URL(route.request().url()).pathname).replace(`/example/course/${commit}/`, '')
    return route.fulfill(path in files ? { headers, body: files[path] } : { headers, status: 404 })
  })

  const { section, dialog, article } = await openDialog(page)
  const address = dialog.getByLabel('網址')
  const fetchPack = dialog.getByRole('button', { name: '從網址取得' })
  await address.fill('https://example.com/pack.zip') // CSP 不允許
  await fetchPack.click()
  await expect(dialog.getByRole('alert')).toContainText('先下載 zip 再上傳')
  await address.fill('github.com/example/course')
  await fetchPack.click()
  await dialog.getByRole('button', { name: '匯入', exact: true }).click()
  await expect(article).toContainText('https://github.com/example/course')

  // 沒有新 commit 時不下載檔案
  const before = downloads
  const checked = page.waitForResponse(/commits\/HEAD/)
  await page.reload()
  await checked
  await expect(article.getByRole('button', { name: '檢查更新' })).toBeVisible()
  expect(downloads).toBe(before)

  commit = 'b'.repeat(40)
  files = pack('1.1', '慢慢吐氣')
  await page.reload()
  await article.getByRole('button', { name: '查看更新' }).click()
  await dialog.getByRole('button', { name: '套用更新' }).click()
  await expect(section).toContainText('已更新「範例課程」')
  await expect(article).toContainText('版本 1.1')
  await expect(article).not.toContainText('有更新')
})
