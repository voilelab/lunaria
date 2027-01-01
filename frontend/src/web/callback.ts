// 從 Dropbox 登入頁回來時，取出網址中的授權碼並立刻移除。
const PENDING = 'lunaria-login'

export interface Pending { state: string; verifier: string }

/** 跳轉期間暫存，同一分頁才讀得到。 */
export const savePending = (pending: Pending) => sessionStorage.setItem(PENDING, JSON.stringify(pending))

export let callback: { query: URLSearchParams; pending: Pending | null } | undefined

const query = new URLSearchParams(location.search)
if (import.meta.env.MODE === 'web' && query.has('state')) {
  callback = { query, pending: JSON.parse(sessionStorage.getItem(PENDING) ?? 'null') }
  sessionStorage.removeItem(PENDING)
  history.replaceState(null, '', location.pathname + '#/settings')
}
