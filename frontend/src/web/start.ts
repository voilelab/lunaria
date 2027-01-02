// 在瀏覽器中執行 Go 後端，取代 Wails。
import { objectNames, setTransport } from '@wailsio/runtime'
import { errorText, setWebHost } from '../api'
import { addFolder, downloadImages, flush, lastVault, load, putTemp } from './files'
import { finishLogin, login, logout, returned, session } from './dropbox'
import * as disk from './folders'
import { createImages } from './images'
import '../../web-build/wasm_exec.js'
import wasmUrl from '../../web-build/lunaria.wasm?url'

interface GoRuntime { importObject: WebAssembly.Imports; run(instance: WebAssembly.Instance): Promise<void> }
declare const Go: new () => GoRuntime
declare const WASM_SIZE: number // 解壓後的大小，由 vite.config.ts 填入

interface Host {
  call?: (id: number, args: string, resolve: (json: string) => void, reject: (message: string) => void) => void
  packImage?: (path: string, done: (data: Uint8Array<ArrayBuffer> | null) => void) => void
  ready: () => void
  pickFolder: (isWritable: boolean, done: (path: string, error: string) => void) => void
  pickFiles: (accept: string, isMultiple: boolean, done: (paths: string[], error: string) => void) => void
}

/** 同時只讓一個分頁使用，避免互相覆蓋。 */
async function lock(onWait: () => void) {
  const acquire = (options: LockOptions) => new Promise<boolean>((done, reject) => {
    navigator.locks.request('lunaria', options, (held) => {
      done(!!held)
      return held && new Promise(() => {}) // 持有到分頁關閉
    }).catch(reject)
  })
  if (await acquire({ ifAvailable: true })) return
  onWait()
  await acquire({})
}

const BROWSER_VAULT = '/Lunaria-Vault' // 與 starter.FolderName 一致
let nextFolder = '' // 有值時不開對話框，直接採用

async function pickFolder(isWritable: boolean): Promise<string> {
  if (nextFolder) {
    const path = nextFolder
    nextFolder = ''
    return path
  }
  if (!window.showDirectoryPicker) throw new Error('這個瀏覽器不支援開啟資料夾，請改用電腦版的 Chrome 或 Edge')
  const mode = isWritable ? 'readwrite' : 'read'
  let folder
  try {
    folder = await window.showDirectoryPicker({ id: isWritable ? 'vault' : 'pack', mode })
  } catch (error) {
    if ((error as Error).name === 'AbortError') return ''
    throw error
  }
  const path = await addFolder(folder)
  await disk.authorize(path, mode)
  return path
}

function pickFiles(accept: string, isMultiple: boolean, done: (paths: string[], error: string) => void) {
  const input = document.createElement('input')
  input.type = 'file'
  input.multiple = isMultiple
  input.accept = accept
  input.onchange = () => putTemp([...input.files ?? []]).then((paths) => done(paths, ''), (error) => done([], errorText(error)))
  input.oncancel = () => done([], '')
  input.click()
}

/** 邊下載邊編譯。 */
async function compile(imports: WebAssembly.Imports, onProgress: (ratio: number) => void) {
  const response = await fetch(wasmUrl).catch(() => { throw new Error('無法下載程式，請檢查網路連線') })
  if (!response.ok || !response.body) throw new Error(`無法下載程式（${response.status}）`)
  let received = 0
  const body = response.body.pipeThrough(new TransformStream<Uint8Array<ArrayBuffer>, Uint8Array<ArrayBuffer>>({
    transform(chunk, controller) {
      received += chunk.length
      onProgress(received / WASM_SIZE)
      controller.enqueue(chunk)
    },
  }))
  return WebAssembly.instantiateStreaming(new Response(body, { headers: { 'Content-Type': 'application/wasm' } }), imports)
}

/** 載入資料並啟動後端，完成後才能呼叫 API。 */
export async function startWeb(show: (message: string, progress?: number) => void) {
  const signedIn = finishLogin() // 授權碼很快過期，不等其他步驟
  show('載入中…')
  await lock(() => show('Lunaria 已在另一個分頁開啟，關閉後會在這裡繼續。'))
  show('載入中…', 0)
  void navigator.storage?.persist?.().catch(() => {}) // 請瀏覽器不要自動清除
  const go = new Go()
  const [{ instance }] = await Promise.all([compile(go.importObject, (ratio) => show('載入中…', ratio)), load()])
  const host = {} as Host
  await new Promise<void>((ready, reject) => {
    Object.assign(host, {
      ready,
      pickFiles,
      pickFolder: (isWritable, done) => { pickFolder(isWritable).then((path) => done(path, ''), (error) => done('', errorText(error))) },
    } satisfies Partial<Host>)
    Object.assign(globalThis, { lunaria: host })
    go.run(instance).then(() => reject(new Error('程式意外結束')), reject)
  })
  await flush()
  void downloadImages()
  void navigator.serviceWorker?.register('./sw.js').catch(() => {}) // 不支援時只是不能離線

  const last = lastVault()
  setWebHost({
    ...createImages((path) => new Promise((done) => host.packImage!(path, done))),
    canPickFolder: disk.canPick,
    blockedFolder: await disk.blockedName(last),
    isFolder: disk.isMounted,
    useBrowserVault: () => { nextFolder = BROWSER_VAULT },
    async authorize() {
      try {
        await disk.authorize(last, 'readwrite')
      } catch {
        throw new Error('沒有取得資料夾的存取權限')
      }
      nextFolder = last
    },
    cloud: { session, login, returned, logout },
  })
  await signedIn
  setTransport({
    async call(object, _method, _window, args) {
      if (object === objectNames.Browser) return void window.open(args.url, '_blank', 'noopener')
      if (object !== objectNames.Call) return
      try {
        return JSON.parse(await new Promise<string>((resolve, reject) => {
          host.call!(args.methodID, JSON.stringify(args.args), resolve, (message) => reject(new Error(message)))
        }))
      } finally {
        await flush() // 存好才算完成
      }
    },
  })
}
