<script setup lang="ts">
import { ref } from 'vue'
import { errorText, type EntryPatch } from '../api'
import ModalDialog from './ModalDialog.vue'
import MoodInput from './MoodInput.vue'

const props = defineProps<{ title: string; summary: string; save: (patch: Partial<EntryPatch>) => Promise<void>; discard: () => Promise<void> }>()
defineEmits<{ close: [] }>()

const moodAfter = ref('')
const execution = ref('')
const feeling = ref('')
const isBusy = ref(false)
const isDiscarding = ref(false)
const error = ref('')

async function run(action: () => Promise<void>) {
  isBusy.value = true
  error.value = ''
  try {
    await action()
  } catch (e) {
    error.value = errorText(e)
  } finally {
    isBusy.value = false
  }
}
// 沒填的欄位省略，不蓋掉練習途中寫在日誌裡的內容
const submit = () => run(() => props.save({ moodAfter: moodAfter.value || null, execution: execution.value || null, feeling: feeling.value || null }))
</script>

<template>
  <ModalDialog :title="title" :is-locked="isBusy" close-text="返回練習" @close="$emit('close')">
    <form class="form" @submit.prevent="submit">
      <small>{{ summary }}</small>
      <label class="field"><span>執行後心情</span><MoodInput v-model="moodAfter" /></label>
      <label class="field"><span>執行紀錄</span><textarea v-model="execution" rows="3" placeholder="這次做了什麼、遇到什麼干擾…" /></label>
      <label class="field"><span>當下感受</span><textarea v-model="feeling" rows="4" placeholder="留意到的感覺、畫面或想法…" /></label>
      <p v-if="error" role="alert">{{ error }}</p>
      <div v-if="isDiscarding" class="actions">
        <span>這次的紀錄會移到 Vault 的 .trash 資料夾。</span>
        <button type="button" class="danger" :disabled="isBusy" @click="run(discard)">確定捨棄</button>
        <button type="button" @click="isDiscarding = false">取消</button>
      </div>
      <div v-else class="actions">
        <button type="submit" class="primary" :disabled="isBusy">儲存並結束</button>
        <button type="button" class="plain" @click="isDiscarding = true">捨棄這次練習</button>
      </div>
    </form>
  </ModalDialog>
</template>

<style scoped>
.form { display: grid; gap: 14px; }
</style>
