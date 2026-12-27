// 圖片網址。磁碟與內容包的圖片要非同步讀取，讀到後畫面會自動更新。
import { shallowReactive } from 'vue'
import { fileUrl } from './files'
import * as disk from './folders'

const EMPTY = 'data:image/gif;base64,R0lGODlhAQABAAAAACwAAAAAAQABAAA='
const PACK = '.pack/'

const urls = shallowReactive(new Map<string, string>())
const stamps = new Map<string, string>() // 有值表示讀過或正在讀

export type PackImage = (path: string) => Promise<Uint8Array<ArrayBuffer> | null>

export function createImages(packImage: PackImage) {
  let vault = ''

  function put(key: string, blob: Blob | null, stamp: string) {
    if (stamps.get(key) === stamp && urls.has(key)) return
    const old = urls.get(key)
    if (old) URL.revokeObjectURL(old)
    stamps.set(key, stamp)
    if (blob) urls.set(key, URL.createObjectURL(blob))
    else urls.delete(key)
  }

  async function load(key: string) {
    if (key.startsWith(PACK)) {
      const data = await packImage(key.slice(PACK.length))
      put(key, data && new Blob([data]), 'pack')
      return
    }
    const file = await disk.file(key).catch(() => null)
    put(key, file, file ? `${file.lastModified} ${file.size}` : 'missing')
  }

  const reload = (match: (key: string) => boolean) => { for (const key of [...stamps.keys()]) if (match(key)) void load(key) }
  const isDisk = (key: string) => !key.startsWith(PACK)
  disk.onChange((path) => reload((key) => key === path))
  window.addEventListener('focus', () => reload(isDisk)) // 可能剛在其他程式換過圖

  return {
    onVault(path: string) {
      vault = path
      reload(isDisk)
    },
    onPreview() {
      for (const key of [...stamps.keys()]) {
        if (isDisk(key)) continue
        put(key, null, '')
        stamps.delete(key)
      }
    },
    imageUrl(path: string): string {
      const isPack = path.startsWith(PACK)
      const key = isPack ? path : `${vault}/${path}`
      if (!isPack && !disk.isMounted(key)) return fileUrl(key)
      const url = urls.get(key)
      if (!url && !stamps.has(key)) {
        stamps.set(key, '')
        void load(key)
      }
      return url ?? EMPTY
    },
  }
}
