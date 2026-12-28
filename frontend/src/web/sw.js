// 離線時開啟網頁版。牌圖存在 IndexedDB，不在這裡快取。
/* global VERSION, FILES, INDEX -- 由 vite.config.ts 填入 */
const PREFIX = 'lunaria-' // GitHub Pages 的其他專案共用同一個網域
const CACHE = PREFIX + VERSION
const TIMEOUT = 4000
const home = self.registration.scope
const urls = new Set(FILES.map((file) => new URL(file, home).href))

// 檔名含雜湊，舊版已有的直接沿用
async function save(cache, url) {
  const response = await caches.match(url) ?? await fetch(url)
  if (!response.ok) throw new Error(`${response.status} ${url}`)
  await cache.put(url, response)
}

self.addEventListener('install', (event) => {
  event.waitUntil((async () => {
    const cache = await caches.open(CACHE)
    await Promise.all([...urls].map((url) => save(cache, url)))
    await self.skipWaiting()
  })())
})

self.addEventListener('activate', (event) => {
  event.waitUntil((async () => {
    const old = (await caches.keys()).filter((name) => name.startsWith(PREFIX) && name !== CACHE)
    await Promise.all(old.map((name) => caches.delete(name)))
  })())
})

/** 有網路時一律用最新的首頁，才不會停在舊版。 */
async function openHome(request) {
  const response = await fetch(request, { signal: AbortSignal.timeout(TIMEOUT) }).catch(() => null)
  return response?.ok ? response : new Response(INDEX, { headers: { 'Content-Type': 'text/html; charset=utf-8' } })
}

self.addEventListener('fetch', (event) => {
  const { request } = event
  if (request.method !== 'GET') return
  const url = request.url.split(/[?#]/)[0]
  if (request.mode === 'navigate') {
    if (url === home || url === home + 'index.html') event.respondWith(openHome(request))
  } else if (urls.has(url)) {
    event.respondWith(caches.match(url).then((hit) => hit ?? fetch(request)))
  }
})
