// Dropbox 登入，以 PKCE 取得短效 token，不需要 App secret。
import { callback, savePending } from './callback'

const APP_KEY = 'APP_KEY_PLACEHOLDER' // 不是機密
const SCOPES = 'files.metadata.read files.content.read files.content.write'
const API = 'https://api.dropboxapi.com'

let current: { account: string; token: string } | undefined
let result: { error: string } | undefined

export const session = () => current
export const returned = () => {
  const r = result
  result = undefined
  return r
}

const base64url = (data: Uint8Array) => btoa(String.fromCharCode(...data)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=/g, '')
const random = () => base64url(crypto.getRandomValues(new Uint8Array(32)))
// 要與 Dropbox 後台登記的完全一致
const redirectUri = () => location.origin + location.pathname.replace(/index\.html$/, '')

export async function login() {
  const pending = { state: random(), verifier: random() }
  const challenge = base64url(new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(pending.verifier))))
  savePending(pending)
  location.assign('https://www.dropbox.com/oauth2/authorize?' + new URLSearchParams({
    client_id: APP_KEY, response_type: 'code', redirect_uri: redirectUri(), state: pending.state, scope: SCOPES,
    code_challenge: challenge, code_challenge_method: 'S256', token_access_type: 'online',
  }))
}

/** 從登入頁回來時換取 token。失敗不影響啟動。 */
export async function finishLogin() {
  if (!callback) return
  const { query, pending } = callback
  const fail = (error: string) => { result = { error } }
  if (!pending || query.get('state') !== pending.state) return fail('登入資訊不符，請再試一次')
  const code = query.get('code')
  if (!code) return fail(query.get('error') === 'access_denied' ? '已取消連線' : '無法連線到 Dropbox，請再試一次')
  try {
    const response = await fetch(API + '/oauth2/token', {
      method: 'POST',
      body: new URLSearchParams({ grant_type: 'authorization_code', code, code_verifier: pending.verifier, client_id: APP_KEY, redirect_uri: redirectUri() }),
    })
    if (!response.ok) throw new Error(String(response.status))
    const { access_token: token, account_id: account } = await response.json()
    if (!token || !account) throw new Error('回應不完整')
    current = { account, token }
    result = { error: '' }
  } catch (error) {
    fail(`無法完成 Dropbox 登入（${error instanceof Error ? error.message : error}）`)
  }
}

/** 撤銷並忘記 token。 */
export async function logout() {
  const token = current?.token
  current = undefined
  if (token) await fetch(API + '/2/auth/token/revoke', { method: 'POST', headers: { Authorization: `Bearer ${token}` } }).catch(() => {}) // 很快會自行過期
}
