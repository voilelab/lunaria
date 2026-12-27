import { createApp } from 'vue'
import App from './App.vue'
import { router } from './router'
import { start } from './store'
import './styles/base.css'

createApp(App).use(router).mount('#app')
void start()
