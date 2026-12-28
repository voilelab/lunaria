import { statSync } from 'node:fs'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig(({ mode }) => ({
  plugins: [vue()],
  define: mode === 'web' ? { WASM_SIZE: statSync(new URL('web-build/lunaria.wasm', import.meta.url)).size } : {},
  // 內嵌在 App 裡，不需要拆檔與內嵌圖片
  build: { chunkSizeWarningLimit: 1000, assetsInlineLimit: 0, ...(mode === 'web' && { outDir: '../bin/web', emptyOutDir: true }) },
  base: mode === 'web' ? './' : '/', // GitHub Pages 放在子路徑
}))
