import { ref } from 'vue'
import { api, errorText } from '../api'
import { refresh } from '../store'

/** 執行會修改 Vault 的動作，成功後讓各頁重新載入。 */
export function useAction() {
  const isBusy = ref(false)
  const error = ref('')
  async function run(action: () => PromiseLike<unknown>): Promise<boolean> {
    if (isBusy.value) return false
    isBusy.value = true
    error.value = ''
    try {
      await action()
      refresh()
      return true
    } catch (e) {
      error.value = errorText(e)
      return false
    } finally {
      isBusy.value = false
    }
  }
  return { isBusy, error, run }
}

/** 把選取的圖片存進 Vault，回傳路徑。 */
export async function uploadImage(use: 'spread' | 'ritual', file: File): Promise<string> {
  const url = await new Promise<string>((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(reader.result as string)
    reader.onerror = () => reject(new Error('圖片無法讀取'))
    reader.readAsDataURL(file)
  })
  return api.saveImage(use, file.name, url.slice(url.indexOf(',') + 1))
}
