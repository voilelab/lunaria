import { statSync } from 'node:fs'
import { defineConfig, type Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'

/** 只有網頁版需要 manifest 與圖示。 */
const webHead: Plugin = {
  name: 'web-head',
  transformIndexHtml: () => [
    { tag: 'link', attrs: { rel: 'manifest', href: './manifest.webmanifest' } },
    { tag: 'link', attrs: { rel: 'icon', type: 'image/png', href: './icon-192.png' } },
    { tag: 'link', attrs: { rel: 'apple-touch-icon', href: './apple-touch-icon.png' } },
    { tag: 'meta', attrs: { name: 'theme-color', content: '#f7f3ea' } },
  ],
}

export default defineConfig(({ mode }) => ({
  plugins: [vue(), mode === 'web' && webHead],
  publicDir: mode === 'web' ? 'public-web' : 'public',
  define: mode === 'web' ? { WASM_SIZE: statSync(new URL('web-build/lunaria.wasm', import.meta.url)).size } : {},
  // 內嵌在 App 裡，不需要拆檔與內嵌圖片
  build: { chunkSizeWarningLimit: 1000, assetsInlineLimit: 0, ...(mode === 'web' && { outDir: '../bin/web', emptyOutDir: true }) },
  base: mode === 'web' ? './' : '/', // GitHub Pages 放在子路徑
}))
