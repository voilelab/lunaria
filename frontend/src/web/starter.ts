// 初始 Vault 的牌圖，建置時各自成為獨立檔案。
const ROOT = '../../../starter/Lunaria-Vault/'
const urls = import.meta.glob<string>('../../../starter/Lunaria-Vault/牌組/*/牌圖/*', { query: '?url', import: 'default', eager: true })

/** Vault 內的路徑 → 網址。 */
export const starterImages = new Map(Object.entries(urls).map(([path, url]) => [path.slice(ROOT.length), url]))
