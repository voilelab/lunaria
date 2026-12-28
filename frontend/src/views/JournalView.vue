<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api'
import AddEntryDialog from '../components/AddEntryDialog.vue'
import EntryDetail from '../components/EntryDetail.vue'
import MonthCalendar from '../components/MonthCalendar.vue'
import { dayKey, entrySummary } from '../lib/format'
import { useLoad } from '../store'

const props = defineProps<{ id?: string }>()
const route = useRoute()
const router = useRouter()
const { data: entries, error } = useLoad(api.entries)
const { data: rituals } = useLoad(api.rituals)

const day = ref(String(route.query.day ?? ''))
const month = ref((day.value || dayKey(new Date())).slice(0, 7))
const type = ref('')
const isAdding = ref(false)

// 第一次載入與切換到其他紀錄時，月曆移到那一天的月份
let shownId = ''
watch([entries, () => props.id], () => {
  if (!entries.value || day.value && !props.id || shownId && shownId === props.id) return
  const target = props.id ? entries.value.find((e) => e.id === props.id) : shownId ? undefined : entries.value[0]
  if (props.id && !target) return // 剛新增的紀錄還沒載入
  shownId = props.id || 'latest'
  if (!target?.day || target.day.startsWith(month.value)) return
  month.value = target.day.slice(0, 7)
  day.value = ''
}, { immediate: true })

const typed = computed(() => entries.value?.filter((e) => !type.value || (e.ritualId || e.title) === type.value) ?? [])
const types = computed(() => {
  const map = new Map<string, string>()
  for (const e of entries.value ?? []) {
    const key = e.ritualId || e.title
    if (!map.has(key)) map.set(key, rituals.value?.find((r) => r.id === e.ritualId)?.title ?? e.title)
  }
  return [...map]
})
const counts = computed(() => {
  const map = new Map<string, number>()
  for (const e of typed.value) map.set(e.day, (map.get(e.day) ?? 0) + 1)
  return map
})
// 沒有日期的紀錄每個月都列出，才找得到
const shown = computed(() => typed.value.filter((e) => (day.value ? e.day === day.value : !e.day || e.day.startsWith(month.value))))
const current = computed(() => props.id || shown.value[0]?.id || '')

function saved(id: string) {
  isAdding.value = false
  type.value = ''
  router.push(`/journal/${id}`)
}
// 換日期或類型後，右側改顯示符合的第一篇
watch([day, month, type], () => {
  if (props.id && !shown.value.some((e) => e.id === props.id)) router.replace('/journal')
})
</script>

<template>
  <div class="row head"><h1>儀式日誌</h1><button type="button" @click="isAdding = true">補登紀錄</button></div>
  <p v-if="error" role="alert">{{ error }}</p>
  <div v-else-if="entries" class="journal" :class="{ reading: id }">
    <RouterLink class="more back" to="/journal">‹　全部日誌</RouterLink>
    <aside class="paper">
      <MonthCalendar v-model:month="month" v-model:day="day" :counts="counts" />
      <label v-if="types.length > 1" class="field"><span>儀式</span><select v-model="type"><option value="">全部</option><option v-for="[key, title] in types" :key="key" :value="key">{{ title }}</option></select></label>
      <nav aria-label="日誌列表">
        <template v-for="(e, i) in shown" :key="e.id">
          <h3 v-if="e.day !== shown[i - 1]?.day">{{ e.day || '沒有日期' }}</h3>
          <RouterLink :to="`/journal/${e.id}`" :replace="!!id" :aria-current="e.id === current ? 'true' : undefined">
            <small>{{ e.clock }}<template v-if="e.isExample">　範例</template></small><b>{{ e.title }}</b><span class="muted">{{ entrySummary(e) }}</span>
          </RouterLink>
        </template>
        <p v-if="!shown.length" class="muted">{{ day ? '這天' : '這個月' }}沒有紀錄。</p>
      </nav>
    </aside>
    <EntryDetail v-if="current" :id="current" @deleted="$router.replace('/journal')" />
  </div>
  <AddEntryDialog v-if="isAdding" :day="day" @close="isAdding = false" @saved="saved" />
</template>

<style scoped>
.head { margin-bottom: 22px; }
h1 { margin: 0; }
.journal { display: grid; grid-template-columns: minmax(280px, .8fr) minmax(0, 2fr); gap: 20px; align-items: start; }
aside { padding: 16px; }
.field { margin-top: 12px; }
nav { margin-top: 12px; max-height: max(260px, calc(100vh - 560px)); overflow: auto; }
h3 { font: 16px Georgia, serif; color: #84602c; margin: 8px 0 6px; }
nav a { display: grid; padding: 10px; margin-bottom: 6px; border-left: 2px solid var(--line); border-radius: 0 8px 8px 0; }
nav a:hover { background: #f5eee0; }
nav a[aria-current] { border-color: var(--gold); background: #efe7d8; }
.back { display: none; }
/* 手機一次只顯示列表或一篇紀錄 */
@media (max-width: 700px) {
  .journal { grid-template-columns: 100%; gap: 14px; }
  .reading .back { display: block; }
  .reading aside, .journal:not(.reading) > article { display: none; }
  nav { max-height: none; }
}
</style>
