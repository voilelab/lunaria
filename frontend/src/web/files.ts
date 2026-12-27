// 網頁版的檔案系統：讀寫都在記憶體，再整批存進 IndexedDB。
// 介面與 Node 的 fs 相同，供 Go 的 WebAssembly 使用。

type Node = { ino: number; data: Uint8Array<ArrayBuffer> | null } // data 為 null 表示資料夾
type Callback = (error: Error | null, value?: unknown) => void

const TEMP = '/tmp' // 不保存
const constants = { O_WRONLY: 1, O_RDWR: 2, O_CREAT: 0o100, O_EXCL: 0o200, O_TRUNC: 0o1000, O_APPEND: 0o2000, O_DIRECTORY: 0o200000 }

let lastIno = 0
let lastFd = 2
const newNode = (data: Node['data']): Node => ({ ino: ++lastIno, data })
const nodes = new Map<string, Node>([['/', newNode(null)], [TEMP, newNode(null)]])
const handles = new Map<number, { node: Node; path: string; pos: number; isAppend: boolean }>()
const dirty = new Set<string>()

function fail(code: string): never {
  throw Object.assign(new Error(code), { code })
}

function resolve(path: string): string {
  const parts: string[] = []
  for (const part of path.split('/')) {
    if (part === '..') parts.pop()
    else if (part && part !== '.') parts.push(part)
  }
  return '/' + parts.join('/')
}

const parent = (path: string) => path.slice(0, path.lastIndexOf('/')) || '/'
const find = (path: string) => nodes.get(resolve(path)) ?? fail('ENOENT')
const handle = (fd: number) => handles.get(fd) ?? fail('EBADF')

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

function stat({ ino, data }: Node) {
  const size = data?.length ?? 0
  return {
    dev: 1, ino, mode: data ? 0o100644 : 0o040755, nlink: 1, uid: 0, gid: 0, rdev: 0, size,
    blksize: 4096, blocks: Math.ceil(size / 512), atimeMs: 0, mtimeMs: 0, ctimeMs: 0, isDirectory: () => !data,
  }
}

function resize(node: Node, length: number) {
  const data = new Uint8Array(length)
  data.set((node.data ?? fail('EISDIR')).subarray(0, length))
  node.data = data
}

const operations = {
  open(name: string, flags: number) {
    const path = resolve(name)
    let node = nodes.get(path)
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

const withCallback = (operation: (...args: never[]) => unknown) => (...args: unknown[]) => {
  const done = args.pop() as Callback
  let value: unknown
  try {
    value = operation(...args as never[])
  } catch (error) {
    done(error as Error)
    return
  }
  done(null, value)
}

// 要在 wasm_exec.js 之前設定，否則會換成不支援檔案的版本
Object.assign(globalThis, {
  fs: { constants, ...Object.fromEntries(Object.entries(operations).map(([name, operation]) => [name, withCallback(operation)])) },
  path: { resolve },
})

const STORE = 'files'
let db: IDBDatabase

const finished = (tx: IDBTransaction) => new Promise<void>((done, reject) => {
  tx.oncomplete = () => done()
  tx.onabort = tx.onerror = () => reject(tx.error)
})

/** 從 IndexedDB 載入全部檔案。 */
export async function load() {
  db = await new Promise((done, reject) => {
    const request = indexedDB.open('lunaria', 1)
    request.onupgradeneeded = () => request.result.createObjectStore(STORE)
    request.onsuccess = () => done(request.result)
    request.onerror = () => reject(request.error)
  })
  const tx = db.transaction(STORE)
  const keys = tx.objectStore(STORE).getAllKeys()
  const values = tx.objectStore(STORE).getAll()
  await finished(tx)
  keys.result.forEach((key, i) => nodes.set(String(key), newNode(values.result[i])))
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
        if (node) tx.objectStore(STORE).put(node.data, path)
        else tx.objectStore(STORE).delete(path)
      }
      await finished(tx)
    } catch (error) {
      paths.forEach((path) => dirty.add(path)) // 下次再試
      throw new Error(`無法存進瀏覽器：${error instanceof Error ? error.message : error}`)
    }
  })
}

/** 放進暫存資料夾並回傳路徑，取代前一批。 */
export async function putTemp(files: File[]): Promise<string[]> {
  for (const name of children(TEMP)) nodes.delete(`${TEMP}/${name}`)
  return Promise.all(files.map(async (file) => {
    const path = `${TEMP}/${file.name}`
    nodes.set(path, newNode(new Uint8Array(await file.arrayBuffer())))
    return path
  }))
}

const VAULT = '/Lunaria-Vault/' // 與 starter.FolderName 一致
const urls = new WeakMap<Uint8Array, string>()

/** Vault 內圖片的網址。內容不變時網址相同。 */
export function fileUrl(path: string): string {
  const data = nodes.get(resolve(VAULT + path))?.data
  if (!data) return 'data:,'
  let url = urls.get(data)
  if (!url) urls.set(data, url = URL.createObjectURL(new Blob([data])))
  return url
}
