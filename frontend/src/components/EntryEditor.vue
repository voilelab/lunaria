<script setup lang="ts">
import { reactive, ref } from 'vue'
import { api, errorText, type Entry } from '../api'
import { weathers } from '../lib/format'
import { refresh } from '../store'
import { holdSync } from '../sync'
import MoodInput from './MoodInput.vue'

const props = defineProps<{ entry: Entry }>()
const emit = defineEmits<{ close: [] }>()

holdSync()
const { version, weather, moodBefore, moodAfter, intention, execution, feeling, review } = props.entry
const original = { weather, moodBefore, moodAfter, intention, execution, feeling, review }
const form = reactive({ ...original })
const isBusy = ref(false)
const error = ref('')

async function save() {
  isBusy.value = true
  try {
    // 只送出改過的欄位。以讀取時的版本存檔，外部改過時不覆蓋
    const patch = Object.fromEntries(Object.entries(form).filter(([key, value]) => value !== original[key as keyof typeof original]))
    if (Object.keys(patch).length) await api.patchEntry(props.entry.id, version, patch)
    refresh()
    emit('close')
  } catch (e) {
    error.value = errorText(e)
  } finally {
    isBusy.value = false
  }
}
</script>

<template>
  <form @submit.prevent="save">
    <div class="pair">
      <label class="field"><span>天氣</span><select v-model="form.weather"><option value="">未記錄</option><option v-if="weather && !weathers.includes(weather)">{{ weather }}</option><option v-for="w in weathers" :key="w">{{ w }}</option></select></label>
      <label class="field"><span>執行前心情</span><MoodInput v-model="form.moodBefore" /></label>
      <label class="field"><span>執行後心情</span><MoodInput v-model="form.moodAfter" /></label>
    </div>
    <label class="field"><span>意圖</span><textarea v-model="form.intention" rows="2" /></label>
    <label class="field"><span>執行紀錄</span><textarea v-model="form.execution" rows="4" /></label>
    <label class="field"><span>當下感受</span><textarea v-model="form.feeling" rows="4" /></label>
    <label class="field"><span>後續回顧</span><textarea v-model="form.review" rows="5" /></label>
    <p v-if="error" role="alert">{{ error }}</p>
    <div class="actions"><button type="submit" class="primary" :disabled="isBusy">儲存</button><button type="button" :disabled="isBusy" @click="emit('close')">取消</button></div>
  </form>
</template>

<style scoped>
form { display: grid; gap: 14px; margin-top: 14px; }
.pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 14px; }
</style>
