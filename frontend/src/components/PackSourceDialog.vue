<script setup lang="ts">
import { ref } from 'vue'
import { isWeb } from '../api'
import ModalDialog from './ModalDialog.vue'

const props = defineProps<{ title: string; address: string; canPickFolder: boolean; isBusy: boolean; error: string }>()
const emit = defineEmits<{ zip: []; folder: []; fetch: [address: string]; close: [] }>()
const address = ref(props.address)
const isFetching = ref(false) // 選檔時也是 isBusy，但沒有在下載

function fetchPack() {
  isFetching.value = true
  emit('fetch', address.value)
}
function pick(source: 'zip' | 'folder') {
  isFetching.value = false
  if (source === 'zip') emit('zip')
  else emit('folder')
}
</script>

<template>
  <ModalDialog :title="title" close-text="取消" :is-locked="isBusy" @close="emit('close')">
    <form @submit.prevent="fetchPack">
      <label class="field"><span>網址</span><input v-model="address" inputmode="url" autocapitalize="off" spellcheck="false" placeholder="https://github.com/使用者/repo" required :disabled="isBusy" /></label>
      <div class="actions">
        <button type="submit" class="primary" :disabled="isBusy">{{ isBusy && isFetching ? '下載中…' : '從網址取得' }}</button>
        <span class="muted">{{ isWeb ? '公開的 GitHub repo，或放在 GitHub 上的 zip 檔。其他網站請先下載 zip 再上傳。' : '公開的 GitHub repo，或 zip 檔的網址。' }}</span>
      </div>
    </form>
    <div class="actions files">
      <button type="button" :disabled="isBusy" @click="pick('zip')">上傳 zip</button>
      <button v-if="canPickFolder" type="button" :disabled="isBusy" @click="pick('folder')">選擇資料夾</button>
      <span class="muted">{{ canPickFolder ? '網址與資料夾會記住，之後可以檢查更新。' : '網址會記住，之後可以檢查更新。' }}</span>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
  </ModalDialog>
</template>

<style scoped>
form { display: grid; gap: 12px; }
.files { margin-top: 20px; padding-top: 20px; border-top: 1px solid var(--line); }
.actions .muted { flex: 1; min-width: 220px; }
</style>
