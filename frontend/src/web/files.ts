// 網頁版的檔案系統，介面與 Node 的 fs 相同，供 Go 的 WebAssembly 使用。
// 一般路徑讀寫都在記憶體，再整批存進 IndexedDB；掛載的資料夾直接讀寫磁碟。
import { reactive, readonly } from 'vue'
import * as disk from './folders'
import { fail, resolve } from './path'
import { starterImages } from './starter'

type Node = {
  ino: number
  data: Uint8Array<ArrayBuffer> | null // null 表示資料夾
  source?: string // 還沒下載的內建牌圖，data 先是空的
}
type Callback = (error: Error | null, value?: unknown) => void

const TEMP = '/tmp' // 不保存
const constants = { O_WRONLY: 1, O_RDWR: 2, O_CREAT: 0o100, O_EXCL: 0o200, O_TRUNC: 0o1000, O_APPEND: 0o2000, O_DIRECTORY: 0o200000 }

let lastIno = 0
let lastFd = 2
const newNode = (data: Node['data'], source?: string): Node => ({ ino: ++lastIno, data, source })
const nodes = new Map<string, Node>([['/', newNode(null)], [TEMP, newNode(null)]])
const handles = new Map<number, { node: Node; path: string; pos: number; isAppend: boolean }>()
const dirty = new Set<string>()

const parent = (path: string) => path.slice(0, path.lastIndexOf('/')) || '/'
const find = (path: string) => nodes.get(resolve(path)) ?? fail('ENOENT')
const handle = (fd: number) => handles.get(fd) ?? fail('EBADF')

// 內建牌圖，建立 Vault 時由 Go 連結過去。路徑與 starter/images_js.go 一致
const STARTER = TEMP + '/starter'
for (const source of starterImages.keys()) {
  const path = `${STARTER}/${source}`
  for (let at = STARTER.length; at > 0; at = path.indexOf('/', at + 1)) {
    const dir = path.slice(0, at)
    if (!nodes.has(dir)) nodes.set(dir, newNode(null))
  }
  nodes.set(path, newNode(new Uint8Array(), source))
}

const downloads = new WeakMap<Node, Promise<void>>()

/** 確保內容已下載。失敗後可以再試。 */
function ready(node: Node): Promise<void> {
  if (!node.source) return Promise.resolve()
  let download = downloads.get(node)
  if (!download) {
    download = (async () => {
      const url = starterImages.get(node.source!)
      const response = url ? await fetch(url, { priority: 'low' }).catch(() => null) : null
      const data = response?.ok ? await response.arrayBuffer().catch(() => null) : null
      if (!data) return fail('ENETDOWN')
      node.data = new Uint8Array(data)
      node.source = undefined
    })().finally(() => downloads.delete(node))
    downloads.set(node, download)
  }
  return download
}

function touch(path: string) {
  if (path !== TEMP && !path.startsWith(TEMP + '/')) dirty.add(path)
}

function set(path: string, node: Node) {
  const dir = nodes.get(parent(path)) ?? fail('ENOENT')
  if (dir.data) fail('ENOTDIR')
  nodes.set(path, node)
  touch(path)
}

function drop(path: string) {
  nodes.delete(path)
  touch(path)
}

function children(path: string): string[] {
  const prefix = path === '/' ? '/' : path + '/'
  return [...nodes.keys()].filter((p) => p !== '/' && p.startsWith(prefix) && !p.includes('/', prefix.length)).map((p) => p.slice(prefix.length))
}

const describe = (ino: number, size: number | null) => ({
  dev: 1, ino, mode: size === null ? 0o040755 : 0o100644, nlink: 1, uid: 0, gid: 0, rdev: 0, size: size ?? 0,
  blksize: 4096, blocks: Math.ceil((size ?? 0) / 512), atimeMs: 0, mtimeMs: 0, ctimeMs: 0, isDirectory: () => size === null,
})
const stat = ({ ino, data }: Node) => describe(ino, data?.length ?? null)

function resize(node: Node, length: number) {
  const data = new Uint8Array(length)
  data.set((node.data ?? fail('EISDIR')).subarray(0, length))
  node.data = data
}

const operations = {
  open(name: string, flags: number): number | Promise<number> {
    const path = resolve(name)
    let node = nodes.get(path)
    if (node?.source) return ready(node).then(() => operations.open(name, flags))
    if (node && flags & constants.O_CREAT && flags & constants.O_EXCL) fail('EEXIST')
    if (!node) {
      if (!(flags & constants.O_CREAT)) fail('ENOENT')
      set(path, node = newNode(new Uint8Array()))
    }
    if (node.data && flags & constants.O_DIRECTORY) fail('ENOTDIR')
    if (!node.data && flags & (constants.O_WRONLY | constants.O_RDWR)) fail('EISDIR')
    if (flags & constants.O_TRUNC) {
      resize(node, 0)
      touch(path)
    }
    handles.set(++lastFd, { node, path, pos: 0, isAppend: !!(flags & constants.O_APPEND) })
    return lastFd
  },
  close(fd: number) {
    handle(fd)
    handles.delete(fd)
  },
  read(fd: number, buffer: Uint8Array, offset: number, length: number, position: number | null) {
    const h = handle(fd)
    const start = position ?? h.pos
    const part = (h.node.data ?? fail('EISDIR')).subarray(start, start + length)
    buffer.set(part, offset)
    if (position === null) h.pos += part.length
    return part.length
  },
  write(fd: number, buffer: Uint8Array, offset: number, length: number, position: number | null) {
    const part = buffer.subarray(offset, offset + length)
    if (fd === 1 || fd === 2) {
      console.log(new TextDecoder().decode(part).trimEnd())
      return length
    }
    const h = handle(fd)
    const size = h.node.data?.length ?? fail('EISDIR')
    const start = h.isAppend ? size : position ?? h.pos
    resize(h.node, Math.max(size, start + length)) // 每次都換新陣列，圖片網址才會更新
    h.node.data!.set(part, start)
    if (position === null) h.pos = start + length
    touch(h.path)
    return length
  },
  stat: (path: string) => stat(find(path)),
  lstat: (path: string) => stat(find(path)),
  fstat: (fd: number) => stat(handle(fd).node),
  readdir(path: string) {
    if (find(path).data) fail('ENOTDIR')
    return children(resolve(path))
  },
  mkdir(name: string) {
    const path = resolve(name)
    if (nodes.has(path)) fail('EEXIST')
    set(path, newNode(null))
  },
  unlink(path: string) {
    if (!find(path).data) fail('EISDIR')
    drop(resolve(path))
  },
  rmdir(path: string) {
    if (find(path).data) fail('ENOTDIR')
    if (children(resolve(path)).length) fail('ENOTEMPTY')
    drop(resolve(path))
  },
  link(from: string, to: string) {
    const path = resolve(to)
    if (nodes.has(path)) fail('EEXIST')
    set(path, find(from))
  },
  rename(from: string, to: string) {
    const [source, target] = [resolve(from), resolve(to)]
    const node = find(source)
    const old = nodes.get(target)
    if (source === target) return
    if (target.startsWith(source + '/')) fail('EINVAL')
    if (old && !old.data !== !node.data) fail(old.data ? 'ENOTDIR' : 'EISDIR')
    if (old && !old.data && children(target).length) fail('ENOTEMPTY')
    set(target, node)
    drop(source)
    for (const path of [...nodes.keys()]) {
      if (!path.startsWith(source + '/')) continue
      set(target + path.slice(source.length), nodes.get(path)!)
      drop(path)
    }
  },
  truncate(path: string, length: number) {
    resize(find(path), length)
    touch(resolve(path))
  },
  ftruncate(fd: number, length: number) {
    resize(handle(fd).node, length)
    touch(handle(fd).path)
  },
  // 沒有權限與符號連結；存檔由 flush 處理
  chmod() {}, fchmod() {}, chown() {}, fchown() {}, lchown() {}, utimes() {}, fsync() {},
  readlink: () => fail('EINVAL'),
  symlink: () => fail('ENOSYS'),
}

async function content(path: string) {
  const node = find(path)
  await ready(node)
  return node.data
}

/** 把記憶體中的檔案或整個資料夾寫到磁碟。 */
async function store(from: string, to: string) {
  const data = await content(from)
  if (data) return disk.write(to, data)
  await disk.mkdir(to)
  try {
    for (const name of children(from)) await store(`${from}/${name}`, `${to}/${name}`)
  } catch (error) {
    await disk.remove(to, true).catch(() => {}) // 不留下半套
    throw error
  }
}

function discard(path: string) {
  for (const p of [...nodes.keys()]) if (p === path || p.startsWith(path + '/')) drop(p)
}

const ensureNew = async (path: string) => { if (await disk.exists(path)) fail('EEXIST') }
const diskStat = async (path: string) => describe(0, await disk.size(path))

// 掛載資料夾的操作。新內容先寫在記憶體的暫存檔，連結或更名時才寫到磁碟
const diskOperations: Record<string, (path: string, other: string) => Promise<unknown>> = {
  async open(path, flags) {
    if (Number(flags) & ~constants.O_DIRECTORY) fail('EROFS')
    const isDir = await disk.size(path) === null
    if (!isDir && Number(flags) & constants.O_DIRECTORY) fail('ENOTDIR')
    const node = newNode(isDir ? null : await disk.read(path))
    handles.set(++lastFd, { node, path, pos: 0, isAppend: false })
    return lastFd
  },
  stat: diskStat,
  lstat: diskStat,
  readdir: disk.list,
  async mkdir(path) {
    await ensureNew(path)
    await disk.mkdir(path)
  },
  unlink: (path) => disk.remove(path),
  rmdir: (path) => disk.remove(path),
  async link(from, to) {
    if (!disk.isMounted(to)) fail('EXDEV')
    await ensureNew(to)
    await disk.write(to, disk.isMounted(from) ? await disk.read(from) : await content(from) ?? fail('EISDIR'))
  },
  async rename(from, to) {
    if (disk.isMounted(from) || !disk.isMounted(to)) fail('EXDEV')
    if (!find(from).data) await ensureNew(to)
    // 先下載完再開始寫
    await Promise.all([...nodes].map(([path, node]) => path.startsWith(from + '/') && ready(node)))
    await store(from, to)
    discard(from)
  },
}

/** 掛載資料夾內的暫存檔改放記憶體，寫入中斷時不會留在使用者的資料夾。 */
function locate(name: string): string {
  const path = resolve(name)
  const at = path.search(/\/\.(safefs-tmp|lunaria-vault)-/)
  return at >= 0 && disk.isMounted(path) ? TEMP + path.slice(at) : path
}

const withCallback = (name: string, operation: (...args: never[]) => unknown) => (...args: unknown[]) => {
  const done = args.pop() as Callback
  let value: unknown
  try {
    if (typeof args[0] === 'string') args[0] = locate(args[0])
    if (typeof args[1] === 'string') args[1] = locate(args[1])
    const isDisk = args.some((arg) => typeof arg === 'string' && disk.isMounted(arg))
    value = isDisk && diskOperations[name] ? diskOperations[name](...args as [string, string]) : operation(...args as never[])
  } catch (error) {
    done(error as Error)
    return
  }
  if (value instanceof Promise) value.then((v) => done(null, v), done)
  else done(null, value)
}

// 要在 wasm_exec.js 之前設定，否則會換成不支援檔案的版本
Object.assign(globalThis, {
  fs: { constants, ...Object.fromEntries(Object.entries(operations).map(([name, operation]) => [name, withCallback(name, operation)])) },
  path: { resolve },
})

const STORE = 'files'
const FOLDERS = 'folders' // 已授權的資料夾，key 為掛載路徑
let db: IDBDatabase

const finished = (tx: IDBTransaction) => new Promise<void>((done, reject) => {
  tx.oncomplete = () => done()
  tx.onabort = tx.onerror = () => reject(tx.error)
})

/** 從 IndexedDB 載入全部檔案。 */
export async function load() {
  db = await new Promise((done, reject) => {
    const request = indexedDB.open('lunaria', 2)
    request.onupgradeneeded = ({ oldVersion }) => {
      if (oldVersion < 1) request.result.createObjectStore(STORE)
      request.result.createObjectStore(FOLDERS)
    }
    request.onsuccess = () => done(request.result)
    request.onerror = () => reject(request.error)
  })
  const tx = db.transaction([STORE, FOLDERS])
  const keys = tx.objectStore(STORE).getAllKeys()
  const values = tx.objectStore(STORE).getAll()
  const paths = tx.objectStore(FOLDERS).getAllKeys()
  const folders = tx.objectStore(FOLDERS).getAll()
  await finished(tx)
  keys.result.forEach((key, i) => {
    const value: Node['data'] | string = values.result[i]
    nodes.set(String(key), typeof value === 'string' ? newNode(new Uint8Array(), value) : newNode(value))
  })
  paths.result.forEach((path, i) => disk.mount(String(path), folders.result[i]))
}

/** 記住授權過的資料夾，並回傳掛載路徑。 */
export async function addFolder(folder: FileSystemDirectoryHandle): Promise<string> {
  const known = await disk.pathOf(folder)
  if (known) return known
  const path = disk.newPath(folder.name)
  const tx = db.transaction(FOLDERS, 'readwrite')
  tx.objectStore(FOLDERS).put(folder, path)
  await finished(tx)
  disk.mount(path, folder)
  return path
}

/** 上次使用的 Vault，與 Go 的設定檔一致。 */
export function lastVault(): string {
  const data = nodes.get('/config/config.json')?.data
  try {
    return data ? JSON.parse(new TextDecoder().decode(data)).last_vault ?? '' : ''
  } catch {
    return ''
  }
}

let saving: Promise<void> = Promise.resolve()

/** 把變更一次存進 IndexedDB，全部成功或全部不變。 */
export function flush(): Promise<void> {
  return saving = saving.catch(() => {}).then(async () => {
    if (!dirty.size) return
    const paths = [...dirty]
    dirty.clear()
    try {
      const tx = db.transaction(STORE, 'readwrite')
      for (const path of paths) {
        const node = nodes.get(path)
        if (node) tx.objectStore(STORE).put(node.source ?? node.data, path) // 還沒下載時只記來源
        else tx.objectStore(STORE).delete(path)
      }
      await finished(tx)
    } catch (error) {
      paths.forEach((path) => dirty.add(path)) // 下次再試
      throw new Error(`無法存進瀏覽器：${error instanceof Error ? error.message : error}`)
    }
  })
}

const PARALLEL = 4 // 留頻寬給畫面上正要看的圖
const unsaved = new Map<string, Node>() // 還沒存進 IndexedDB 的牌圖
const state = reactive({ remaining: 0, isBusy: false })
export const imageDownload = readonly(state)

async function saveImage(path: string, node: Node) {
  await ready(node)
  if (nodes.get(path) !== node || dirty.has(path)) return // 改過的由 flush 處理
  const tx = db.transaction(STORE, 'readwrite')
  tx.objectStore(STORE).put(node.data, path)
  await finished(tx)
}

/** 在背景下載還缺的牌圖並存檔。失敗的留到恢復連線、下次啟動或用到時再試。 */
export async function downloadImages() {
  if (state.isBusy) return
  for (const [path, node] of nodes) if (node.source && !path.startsWith(TEMP + '/')) unsaved.set(path, node)
  state.remaining = unsaved.size
  state.isBusy = true
  const queue = [...unsaved].values() // 共用同一個 iterator，每張只處理一次
  await Promise.all(Array.from({ length: PARALLEL }, async () => {
    for (const [path, node] of queue) {
      try {
        await saveImage(path, node)
        unsaved.delete(path)
        state.remaining = unsaved.size
      } catch { /* 留在 unsaved */ }
    }
  }))
  state.isBusy = false
}

const PICKED = TEMP + '/picked'

/** 放進暫存資料夾並回傳路徑，取代前一批。 */
export async function putTemp(files: File[]): Promise<string[]> {
  discard(PICKED)
  nodes.set(PICKED, newNode(null))
  return Promise.all(files.map(async (file) => {
    const path = `${PICKED}/${file.name}`
    nodes.set(path, newNode(new Uint8Array(await file.arrayBuffer())))
    return path
  }))
}

const urls = new WeakMap<Uint8Array, string>()

/** 記憶體中圖片的網址。內容不變時網址相同。 */
export function fileUrl(path: string): string {
  const { data, source } = nodes.get(resolve(path)) ?? {}
  if (!data) return 'data:,'
  if (source) return starterImages.get(source) ?? 'data:,'
  let url = urls.get(data)
  if (!url) urls.set(data, url = URL.createObjectURL(new Blob([data])))
  return url
}
