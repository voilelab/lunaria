import './web/callback' // 要在 router 之前，路由會記住網址的參數
import { createApp, reactive } from 'vue'
import { errorText } from './api'
import App from './App.vue'
import LoadingView from './views/LoadingView.vue'
import { router } from './router'
import { start } from './store'
import { startAutoSync } from './sync'
import './styles/base.css'

async function main() {
  if (import.meta.env.MODE === 'web') {
    const status = reactive({ message: '', progress: undefined as number | undefined, isError: false })
    const loading = createApp(LoadingView, { status })
    loading.mount('#app')
    try {
      await (await import('./web/start')).startWeb((message, progress) => Object.assign(status, { message, progress }))
    } catch (error) {
      Object.assign(status, { message: `無法啟動：${errorText(error)}`, progress: undefined, isError: true })
      return
    }
    loading.unmount()
  }
  createApp(App).use(router).mount('#app')
  void start()
  void startAutoSync()
}

void main()
