<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api, errorText, Overrides, type Preparation } from '../api'
import MoodInput from '../components/MoodInput.vue'
import SettingsFields from '../components/SettingsFields.vue'
import { duration, weathers } from '../lib/format'
import { moonAt } from '../lib/moon'
import { unlockSound } from '../lib/sound'
import { refresh, store } from '../store'

const props = defineProps<{ id: string }>()
const router = useRouter()

const once = ref(new Overrides())
const deckId = ref('')
const remember = ref(false)
const intention = ref('')
const moodBefore = ref('')
const weather = ref('')
const prep = shallowRef<Preparation>()
const error = ref('')
const isStarting = ref(false)

let latest = 0
watch([once, deckId, () => props.id, () => store.revision], async () => {
  const id = ++latest
  try {
    const result = await api.prepare(props.id, once.value, deckId.value)
    if (id !== latest) return
    prep.value = result
    error.value = ''
  } catch (e) {
    if (id === latest) error.value = errorText(e)
  }
}, { deep: true, immediate: true })

const isAdjusted = computed(() => Object.values(once.value).some((v) => v !== null))

const summary = computed(() => {
  const p = prep.value
  if (!p) return ''
  const s = p.settings
  const seconds = (label: string, v: number | null) => (v === null ? '' : v ? `${label} ${duration(v)}` : `${label}手動結束`)
  return [
    p.plan?.deck?.title, p.plan?.ruleTitle, p.plan?.spread?.title, p.uses.draw && (s.allowReversed ? '允許逆位' : s.reversedByDeck ? '僅正位（依牌組）' : '僅正位'),
    p.uses.relax && seconds('放鬆', s.relaxSeconds), p.uses.observe && seconds('觀想', s.observeSeconds), p.uses.meditate && seconds('冥想', s.meditateSeconds),
  ].filter(Boolean).join(' · ')
})
const canStart = computed(() => !!prep.value && !prep.value.plan?.problems.length && !error.value)

async function start() {
  if (isStarting.value || !canStart.value) return
  isStarting.value = true
  unlockSound() // 必須由點擊觸發
  const moon = moonAt(new Date())
  try {
    const session = await api.start({
      ritualId: props.id, once: once.value, deckId: prep.value!.deckId, remember: remember.value,
      intention: intention.value, moodBefore: moodBefore.value, weather: weather.value, moonPhase: moon.name, moonPercent: moon.percent,
    })
    refresh()
    await router.replace(`/session/${session.entry!.id}`)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    isStarting.value = false
  }
}
</script>

<template>
  <RouterLink class="more" :to="`/rituals/${id}`">‹　返回儀式</RouterLink>
  <form v-if="prep" class="paper" @submit.prevent="start">
    <h1>{{ prep.ritual?.title }}</h1>
    <p v-if="summary" class="summary">{{ summary }}</p>

    <label v-if="prep.uses.draw && !prep.ritual?.deckId" class="field">
      <span>牌組</span>
      <select :value="prep.deckId" @change="deckId = ($event.target as HTMLSelectElement).value">
        <option value="" disabled>請選擇</option>
        <option v-for="d in prep.decks" :key="d.id" :value="d.id">{{ d.title }}</option>
      </select>
    </label>
    <ul v-if="prep.plan?.problems.length" role="alert"><li v-for="p in prep.plan.problems" :key="p">{{ p }}</li></ul>
    <details v-if="prep.plan?.cards.length">
      <summary>可抽的牌 · {{ prep.plan.cards.length }} 張</summary>
      <p class="muted">{{ prep.plan.cards.map((c) => c?.title).join('、') }}</p>
    </details>

    <div v-if="prep.uses.meditate" class="actions" aria-label="冥想時間">
      <button v-for="m in [5, 10, 15, 30]" :key="m" type="button" :aria-pressed="once.meditateSeconds === m * 60" @click="once = new Overrides({ ...once, meditateSeconds: m * 60 })">{{ m }} 分鐘</button>
    </div>

    <label class="field"><span>意圖或問題</span><textarea v-model="intention" rows="2" placeholder="這次想觀察什麼？" /></label>
    <div class="pair">
      <label class="field"><span>執行前心情</span><MoodInput v-model="moodBefore" /></label>
      <label class="field"><span>天氣</span><select v-model="weather"><option value="">未記錄</option><option v-for="w in weathers" :key="w">{{ w }}</option></select></label>
    </div>

    <details>
      <summary>調整這次的設定</summary>
      <SettingsFields v-model="once" :uses="prep.uses" :rules="prep.rules" :spreads="prep.spreads" :inherited="prep.inherited" :spread-title="prep.plan?.spread?.title" />
      <label v-if="isAdjusted" class="check"><input v-model="remember" type="checkbox" />以後這個儀式都用這些設定</label>
    </details>

    <p v-if="error" role="alert">{{ error }}</p>
    <button type="submit" class="primary" :disabled="!canStart || isStarting">開始儀式</button>
  </form>
  <p v-else-if="error" role="alert">{{ error }}</p>
</template>

<style scoped>
form { display: grid; gap: 16px; max-width: 720px; margin: 14px 0; }
h1 { margin: 0; }
p, ul { margin: 0; }
.summary { padding: 10px 14px; background: #f7efdf; border-radius: 10px; }
.pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(210px, 1fr)); gap: 14px; }
summary { cursor: pointer; }
.check { display: flex; align-items: center; gap: 8px; margin-top: 10px; }
[aria-pressed='true'] { background: var(--ink); color: #fff9e8; }
.primary { justify-self: start; }
</style>
