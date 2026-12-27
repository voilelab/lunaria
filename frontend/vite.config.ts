import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  // 內嵌在 App 裡，不需要拆檔與內嵌圖片
  build: { chunkSizeWarningLimit: 1000, assetsInlineLimit: 0 },
})
