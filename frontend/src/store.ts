import { reactive, readonly, ref, shallowRef, watch, type Ref } from 'vue'
import { api, errorText, webHost, type State } from './api'

const state = reactive({
  isReady: false,
  isBusy: false,
  vault: null as State | null,
  error: '',
  revision: 0, // Vault 內容變動時遞增，讓畫面重新載入
})

export const store = readonly(state)

async function run(action: () => PromiseLike<State>) {
  if (state.isBusy) return
  state.isBusy = true
  state.error = ''
  try {
    state.vault = await action()
    state.revision++
  } catch (error) {
    state.error = errorText(error)
    state.vault = await api.state()
  } finally {
    state.isBusy = false
    state.isReady = true
  }
}

export const start = () => run(api.state)
export const chooseVault = () => run(api.chooseVault)
export const createVault = () => run(api.createVault)
export const useBrowserVault = () => run(() => { webHost?.useBrowserVault(); return api.chooseVault() })
export const authorizeVault = () => run(async () => { await webHost?.authorize(); return api.chooseVault() })
export const rescan = () => run(api.rescan)

/** 內容由 App 自己改過時呼叫，讓各頁重新載入。 */
export const refresh = () => { state.revision++ }

/** 載入資料，Vault 或 key 改變時重新載入。只採用最後一次請求的結果。 */
export function useLoad<T>(load: () => PromiseLike<T>, key?: Ref<unknown> | (() => unknown)) {
  const data = shallowRef<T>()
  const error = ref('')
  let latest = 0
  watch([() => state.revision, key ?? (() => null)], async () => {
    const id = ++latest
    try {
      const result = await load()
      if (id !== latest) return
      data.value = result
      error.value = ''
    } catch (e) {
      if (id === latest) {
        data.value = undefined
        error.value = errorText(e)
      }
    }
  }, { immediate: true })
  return { data, error }
}
