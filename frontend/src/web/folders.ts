// 使用者授權的資料夾，以 File System Access API 直接讀寫磁碟。
import { fail } from './path'

type Mode = 'read' | 'readwrite'
declare global {
  interface FileSystemHandle {
    queryPermission(options: { mode: Mode }): Promise<PermissionState>
    requestPermission(options: { mode: Mode }): Promise<PermissionState>
  }
  interface Window {
    showDirectoryPicker?(options: { id?: string; mode?: Mode }): Promise<FileSystemDirectoryHandle>
  }
}

interface Mount { path: string; root: FileSystemDirectoryHandle; granted: Set<Mode>; asking?: Promise<void> }

const ROOT = '/資料夾'
const mounts = new Map<string, Mount>()
const cache = new Map<string, FileSystemHandle>() // 避免每次從根目錄逐層尋找
const listeners = new Set<(path: string) => void>()

export const canPick = !!window.showDirectoryPicker

/** 檔案被 App 改過時通知。 */
export const onChange = (listener: (path: string) => void) => { listeners.add(listener) }
const changed = (path: string) => listeners.forEach((listener) => listener(path))

export function mount(path: string, root: FileSystemDirectoryHandle) {
  mounts.set(path, { path, root, granted: new Set() })
}

const mountOf = (path: string) => [...mounts.values()].find((m) => path === m.path || path.startsWith(m.path + '/'))
export const isMounted = (path: string) => !!mountOf(path)

/** 同名的資料夾放在不同編號下，保留原本的名稱。 */
export function newPath(name: string): string {
  for (let i = 1; ; i++) {
    const path = `${ROOT}${i > 1 ? ` ${i}` : ''}/${name}`
    if (!mounts.has(path)) return path
  }
}

/** 資料夾在已掛載範圍內時回傳它的路徑。 */
export async function pathOf(folder: FileSystemDirectoryHandle): Promise<string | undefined> {
  for (const m of mounts.values()) {
    const parts = await m.root.resolve(folder).catch(() => null)
    if (parts) return [m.path, ...parts].join('/')
  }
}

/** 還沒有寫入授權時回傳資料夾名稱。 */
export async function blockedName(path: string): Promise<string> {
  const m = mountOf(path)
  return m && await m.root.queryPermission({ mode: 'readwrite' }) !== 'granted' ? m.root.name : ''
}

/** 確認授權，需要時詢問使用者。瀏覽器只允許在點擊後詢問。 */
export async function authorize(path: string, mode: Mode) {
  const m = mountOf(path)
  if (!m || m.granted.has(mode)) return
  await m.asking // 同時只問一次
  if (m.granted.has(mode)) return
  m.asking = (async () => {
    let state = await m.root.queryPermission({ mode })
    if (state === 'prompt' && navigator.userActivation.isActive) state = await m.root.requestPermission({ mode })
    if (state === 'granted') m.granted.add(mode)
  })().finally(() => { m.asking = undefined })
  await m.asking
  if (!m.granted.has(mode)) fail('EACCES')
}

const codes: Record<string, string> = {
  NotFoundError: 'ENOENT', NotAllowedError: 'EACCES', SecurityError: 'EACCES', NoModificationAllowedError: 'EBUSY',
  QuotaExceededError: 'ENOSPC', InvalidModificationError: 'ENOTEMPTY', TypeMismatchError: 'ENOTDIR', TypeError: 'EINVAL',
}
const nameOf = (error: unknown) => (error as Error | undefined)?.name ?? ''

/** 執行磁碟操作。快取的 handle 失效時重找一次，並把錯誤轉成 Node 的代碼。 */
async function access<T>(path: string, mode: Mode, run: () => Promise<T>): Promise<T> {
  await authorize(path, mode)
  try {
    try {
      return await run()
    } catch (error) {
      if (nameOf(error) !== 'NotFoundError' || !cache.size) throw error
      cache.clear()
      return await run()
    }
  } catch (error) {
    if ((error as { code?: unknown }).code && typeof (error as { code?: unknown }).code === 'string') throw error
    if (nameOf(error) === 'NotAllowedError') mountOf(path)?.granted.clear() // 授權被收回，下次重問
    return fail(codes[nameOf(error)] ?? 'EIO')
  }
}

const split = (path: string) => {
  const at = path.lastIndexOf('/')
  return [path.slice(0, at), path.slice(at + 1)] as const
}

async function find(path: string): Promise<FileSystemHandle> {
  const root = mounts.get(path)?.root
  if (root) return root
  const known = cache.get(path)
  if (known) return known
  const [parent, name] = split(path)
  const dir = await findDir(parent)
  let handle: FileSystemHandle
  try {
    handle = await dir.getFileHandle(name)
  } catch (error) {
    if (nameOf(error) !== 'TypeMismatchError') throw error
    handle = await dir.getDirectoryHandle(name)
  }
  cache.set(path, handle)
  return handle
}

async function findDir(path: string): Promise<FileSystemDirectoryHandle> {
  const handle = await find(path)
  return handle.kind === 'directory' ? handle as FileSystemDirectoryHandle : fail('ENOTDIR')
}

async function findFile(path: string): Promise<FileSystemFileHandle> {
  const handle = await find(path)
  return handle.kind === 'file' ? handle as FileSystemFileHandle : fail('EISDIR')
}

export const file = (path: string) => access(path, 'read', async () => (await findFile(path)).getFile())

export const read = (path: string) => access(path, 'read', async () => new Uint8Array(await (await (await findFile(path)).getFile()).arrayBuffer()))

/** 檔案大小，資料夾為 null。 */
export const size = (path: string) => access(path, 'read', async () => {
  const handle = await find(path)
  return handle.kind === 'file' ? (await (handle as FileSystemFileHandle).getFile()).size : null
})

export async function exists(path: string): Promise<boolean> {
  try {
    await size(path)
    return true
  } catch (error) {
    if ((error as { code?: string }).code === 'ENOENT') return false
    throw error
  }
}

export const list = (path: string) => access(path, 'read', async () => {
  const names: string[] = []
  for await (const [name, handle] of (await findDir(path)).entries()) {
    names.push(name)
    cache.set(`${path}/${name}`, handle)
  }
  return names
})

export const mkdir = (path: string) => access(path, 'readwrite', async () => {
  const [parent, name] = split(path)
  cache.set(path, await (await findDir(parent)).getDirectoryHandle(name, { create: true }))
})

/** 寫入整個檔案。瀏覽器在關閉時才替換原檔，中斷時內容不變。 */
export async function write(path: string, data: Uint8Array<ArrayBuffer>) {
  const isNew = !await exists(path)
  await access(path, 'readwrite', async () => {
    const [parent, name] = split(path)
    const dir = await findDir(parent)
    const handle = await dir.getFileHandle(name, { create: true })
    try {
      const out = await handle.createWritable()
      try {
        await out.write(data)
        await out.close()
      } catch (error) {
        await out.abort().catch(() => {})
        throw error
      }
    } catch (error) {
      if (isNew) await dir.removeEntry(name).catch(() => {}) // 不留下空檔
      throw error
    }
    cache.set(path, handle)
  })
  changed(path)
}

export async function remove(path: string, recursive = false) {
  await access(path, 'readwrite', async () => {
    const [parent, name] = split(path)
    await (await findDir(parent)).removeEntry(name, { recursive })
  })
  for (const key of cache.keys()) if (key === path || key.startsWith(path + '/')) cache.delete(key)
  changed(path)
}
