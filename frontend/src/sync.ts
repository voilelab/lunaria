import { reactive, readonly } from 'vue'
import { api, errorText, webHost, type Deletes, type SyncChoice, type SyncResult, type SyncStatus } from './api'
import { reload } from './store'

// 離開設定頁時同步仍繼續，所以狀態不放在元件裡
const state = reactive({
  isBusy: false,
  status: null as SyncStatus | null,
  result: null as SyncResult | null,
  error: '',
  message: '',
})
export const sync = readonly(state)

const refreshStatus = async () => { state.status = await api.syncStatus() }

async function guard(action: () => Promise<void>) {
  if (state.isBusy) return
  state.isBusy = true
  state.error = state.message = ''
  try {
    await action()
  } catch (error) {
    state.error = errorText(error)
  } finally {
    state.isBusy = false
  }
}

/** 進入設定頁時呼叫。剛登入回來時接著同步。 */
export async function openSync() {
  await refreshStatus().catch(() => {})
  const returned = webHost?.cloud.returned()
  if (returned?.error) state.error = returned.error
  else if (returned) await startSync()
}

/** 同步一次。還沒登入時先跳到登入頁，回來後再開始。 */
export const startSync = (choices: SyncChoice[] = [], approved: Deletes = { local: 0, remote: 0 }) => guard(async () => {
  const session = webHost!.cloud.session()
  if (!session) return webHost!.cloud.login()
  const timer = setInterval(() => void refreshStatus().catch(() => {}), 400)
  try {
    const report = await api.sync({ ...session, choices, approved })
    if (report?.needsLogin) return await webHost!.cloud.login()
    state.result = report?.result ?? null
    state.error = report?.error ?? ''
    if (report?.isCanceled) state.message = '已取消，完成的部分會保留。'
  } finally {
    clearInterval(timer)
    await refreshStatus().catch(() => {})
  }
  if (state.result && state.result.downloaded + state.result.deleted.local > 0) await reload()
})

export const cancelSync = () => api.cancelSync()

export const disconnect = () => guard(async () => {
  await webHost!.cloud.logout()
  await api.forgetSync()
  state.result = null
  await refreshStatus()
  state.message = '已中斷連線，兩邊的檔案都保留。'
})
