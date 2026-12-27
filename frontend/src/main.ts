import { createApp } from 'vue'
import { errorText } from './api'
import App from './App.vue'
import { router } from './router'
import { start } from './store'
import './styles/base.css'

async function main() {
  if (import.meta.env.MODE === 'web') {
    const root = document.querySelector('#app')!
    const show = (message: string) => { root.textContent = message }
    try {
      await (await import('./web/start')).startWeb(show)
    } catch (error) {
      show(`無法啟動：${errorText(error)}`)
      return
    }
  }
  createApp(App).use(router).mount('#app')
  void start()
}

void main()
