import { computed, onUnmounted, reactive, readonly, shallowReactive, watch } from 'vue'
import { api, errorText, webHost, type Deletes, type SyncChoice, type SyncResult, type SyncStatus } from './api'
import { reload, store } from './store'

const AUTO = 'lunaria-auto-sync'

// 離開設定頁時同步仍繼續，所以狀態不放在元件裡
const state = reactive({
  isBusy: false,
  isAuto: localStorage.getItem(AUTO) !== 'off',
  isSignedIn: false, // 有可用的 token
  failures: 0, // 連續失敗的次數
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
export const startSync = (choices: SyncChoice[] = [], approved: Deletes = { local: 0, remote: 0 }) => run(choices, approved, () => webHost!.cloud.login())

const run = (choices: SyncChoice[], approved: Deletes, login: () => Promise<void> | void) => guard(async () => {
  const session = webHost!.cloud.session()
  if (!session) return login()
  hasChanges = false
  startedAt = Date.now()
  dueAt = startedAt + INTERVAL
  let isDone = false
  let isFailed = true
  const timer = setInterval(() => void refreshStatus().catch(() => {}), 400)
  try {
    const report = await api.sync({ ...session, choices, approved })
    state.isSignedIn = !report?.needsLogin
    isFailed = !!report?.error
    if (report?.needsLogin) return await login()
    state.result = report?.result ?? null
    state.error = report?.error ?? ''
    if (report?.isCanceled) state.message = '已取消，完成的部分會保留。'
    isDone = !isFailed && !state.result?.postponed
  } finally {
    clearInterval(timer)
    if (!isDone) {
      hasChanges = true
      dueAt = Math.min(dueAt, Date.now() + RETRY)
    }
    state.failures = isFailed ? state.failures + 1 : 0
    await refreshStatus().catch(() => {})
  }
  if (state.result && state.result.downloaded + state.result.deleted.local > 0) {
    isReloading = true
    await reload().finally(() => { isReloading = false })
  }
})

export const cancelSync = () => api.cancelSync()

export const disconnect = () => guard(async () => {
  await webHost!.cloud.logout()
  state.isSignedIn = false
  await api.forgetSync()
  state.result = null
  state.failures = 0
  await refreshStatus()
  state.message = '已中斷連線，兩邊的檔案都保留。'
})

// 自動同步

const CHANGE_DELAY = 5_000 // 連續修改時等停下來再同步
const RETRY = 60_000
const INTERVAL = 300_000 // 檢查雲端的變動

let startedAt = 0
let dueAt = 0
let hasChanges = false // 有還沒上傳的修改
let isReloading = false // 畫面因同步而更新，不算修改

const holds = shallowReactive(new Set<() => boolean>())
/** 元件存在且條件成立時暫停自動同步，避免更動正在編輯的內容。 */
export function holdSync(when: () => boolean = () => true) {
  holds.add(when)
  onUnmounted(() => holds.delete(when))
}

const isAvailable = computed(() => state.isAuto && !!state.status?.isConnected && !!store.vault?.isOpen && !webHost?.isFolder(store.vault.path))
const isHeld = computed(() => [...holds].some((when) => when()))

/** 自動同步需要使用者處理的事。 */
export const syncNotice = computed<'' | 'login' | 'approve' | 'conflict' | 'error'>(() => {
  if (!isAvailable.value || isHeld.value) return ''
  if (!state.isSignedIn) return 'login'
  if (state.result?.needsApproval) return 'approve'
  if (state.result?.conflicts.length) return 'conflict'
  return state.failures >= 3 ? 'error' : ''
})

export function setAutoSync(isOn: boolean) {
  state.isAuto = isOn
  localStorage.setItem(AUTO, isOn ? 'on' : 'off')
}

// 不自動跳轉登入，以免打斷使用者
function autoSync() {
  if (!isAvailable.value || isHeld.value || state.isBusy || !state.isSignedIn || !navigator.onLine || state.result?.needsApproval) return
  void run([], { local: 0, remote: 0 }, () => {})
}

/** 啟動時呼叫一次。 */
export async function startAutoSync() {
  if (!webHost) return
  state.isSignedIn = !!webHost.cloud.session()
  watch(() => store.revision, () => {
    if (isReloading) return
    hasChanges = true
    dueAt = Date.now() + CHANGE_DELAY
  }, { flush: 'sync' })
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) {
      if (hasChanges) autoSync() // 手機切換 App 後可能不再執行
    } else dueAt = Math.min(dueAt, startedAt + RETRY) // 回到頁面時，離上次夠久就檢查
  })
  setInterval(() => { if (!document.hidden && Date.now() >= dueAt) autoSync() }, 1000)
  await refreshStatus().catch(() => {})
}
