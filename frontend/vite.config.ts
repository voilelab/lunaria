import { createHash } from 'node:crypto'
import { readFileSync, statSync } from 'node:fs'
import { defineConfig, type Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'

// 只能連到自己、Dropbox 與下載內容包用的 GitHub，被注入的程式也無法把資料傳到任意網站
const csp = [
  "default-src 'self'", "script-src 'self' 'wasm-unsafe-eval'", "style-src 'self' 'unsafe-inline'", "img-src 'self' blob: data:",
  "connect-src 'self' https://api.dropboxapi.com https://content.dropboxapi.com https://api.github.com/repos/ https://raw.githubusercontent.com https://*.github.io", "object-src 'none'", "base-uri 'none'", "form-action 'none'",
].join('; ')

/** 只有網頁版需要 CSP、manifest 與圖示。 */
const webHead: Plugin = {
  name: 'web-head',
  transformIndexHtml: () => [
    { tag: 'meta', attrs: { 'http-equiv': 'Content-Security-Policy', content: csp }, injectTo: 'head-prepend' },
    { tag: 'link', attrs: { rel: 'manifest', href: './manifest.webmanifest' } },
    { tag: 'link', attrs: { rel: 'icon', type: 'image/png', href: './icon-192.png' } },
    { tag: 'link', attrs: { rel: 'apple-touch-icon', href: './apple-touch-icon.png' } },
    { tag: 'meta', attrs: { name: 'theme-color', content: '#f7f3ea' } },
  ],
}

/** 產生 Service Worker，填入要快取的檔案與首頁。 */
const offline: Plugin = {
  name: 'offline',
  enforce: 'post',
  generateBundle: {
    order: 'post',
    handler(_options, bundle) {
      const files = Object.values(bundle)
        .filter((file) => file.fileName !== 'index.html' && !(file.type === 'asset' && file.originalFileNames.some((name) => name.includes('starter/'))))
        .map((file) => file.fileName).sort()
      const index = bundle['index.html']
      if (index?.type !== 'asset') throw new Error('找不到 index.html')
      const code = readFileSync(new URL('src/web/sw.js', import.meta.url), 'utf8')
      const html = String(index.source)
      const version = createHash('sha256').update(JSON.stringify([files, html, code])).digest('hex').slice(0, 12)
      const values = Object.entries({ VERSION: version, FILES: files, INDEX: html }).map(([name, value]) => `const ${name} = ${JSON.stringify(value)}\n`)
      this.emitFile({ type: 'asset', fileName: 'sw.js', source: values.join('') + code })
    },
  },
}

export default defineConfig(({ mode }) => ({
  plugins: [vue(), mode === 'web' && [webHead, offline]],
  publicDir: mode === 'web' ? 'public-web' : 'public',
  define: mode === 'web' ? { WASM_SIZE: statSync(new URL('web-build/lunaria.wasm', import.meta.url)).size } : {},
  // 內嵌在 App 裡，不需要拆檔與內嵌圖片
  build: { chunkSizeWarningLimit: 1000, assetsInlineLimit: 0, ...(mode === 'web' && { outDir: '../bin/web', emptyOutDir: true }) },
  base: mode === 'web' ? './' : '/', // GitHub Pages 放在子路徑
}))
