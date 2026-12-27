<script setup lang="ts">
import { reactive, ref } from 'vue'
import { api, emptyPatch } from '../api'
import { useAction } from '../lib/form'
import { dayKey, weathers } from '../lib/format'
import { moonAt } from '../lib/moon'
import { useLoad } from '../store'
import ModalDialog from './ModalDialog.vue'
import MoodInput from './MoodInput.vue'

// 補登沒有用 App 執行的練習。
const props = defineProps<{ day?: string }>()
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const now = new Date()
const today = dayKey(now)
const { data: rituals } = useLoad(api.rituals)
const form = reactive({
  ritualId: '', title: '', day: props.day || today, clock: now.toTimeString().slice(0, 5), minutes: 0,
  weather: '', moodBefore: '', moodAfter: '', intention: '', execution: '', feeling: '',
})
const lastTitle = ref('')
function pickRitual() {
  const title = rituals.value?.find((r) => r.id === form.ritualId)?.title ?? ''
  if (!form.title || form.title === lastTitle.value) form.title = title // 不蓋掉自己填的名稱
  lastTitle.value = title
}

const { isBusy, error, run } = useAction()
async function save() {
  const { ritualId, title, day, clock, minutes, ...patch } = form
  const moon = moonAt(new Date(`${day}T${clock}`))
  let id = ''
  const done = await run(async () => {
    id = await api.addEntry({ title, ritualId, startedAt: `${day}T${clock}`, minutes: Number(minutes) || 0, moonPhase: moon.name, moonPercent: moon.percent, patch: { ...emptyPatch, ...patch } })
  })
  if (done) emit('saved', id)
}
</script>

<template>
  <ModalDialog title="補登紀錄" @close="emit('close')">
    <form @submit.prevent="save">
      <div class="pair">
        <label class="field"><span>儀式</span><select v-model="form.ritualId" @change="pickRitual"><option value="">自由練習</option><option v-for="r in rituals" :key="r.id" :value="r.id">{{ r.title }}</option></select></label>
        <label class="field"><span>名稱</span><input v-model="form.title" required /></label>
        <label class="field"><span>日期</span><input v-model="form.day" type="date" :max="today" required /></label>
        <label class="field"><span>開始時間</span><input v-model="form.clock" type="time" required /></label>
        <label class="field"><span>練習時間（分鐘，可留 0）</span><input v-model.number="form.minutes" type="number" min="0" max="1440" step="1" /></label>
        <label class="field"><span>天氣</span><select v-model="form.weather"><option value="">未記錄</option><option v-for="w in weathers" :key="w">{{ w }}</option></select></label>
        <label class="field"><span>執行前心情</span><MoodInput v-model="form.moodBefore" /></label>
        <label class="field"><span>執行後心情</span><MoodInput v-model="form.moodAfter" /></label>
      </div>
      <label class="field"><span>意圖</span><textarea v-model="form.intention" rows="2" /></label>
      <label class="field"><span>執行紀錄</span><textarea v-model="form.execution" rows="3" /></label>
      <label class="field"><span>當下感受</span><textarea v-model="form.feeling" rows="3" /></label>
      <p v-if="error" role="alert">{{ error }}</p>
      <div class="actions"><button type="submit" class="primary" :disabled="isBusy">儲存</button></div>
    </form>
  </ModalDialog>
</template>

<style scoped>
form { display: grid; gap: 14px; }
.pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(210px, 1fr)); gap: 14px; }
</style>
