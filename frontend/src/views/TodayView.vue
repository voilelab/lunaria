<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { api } from '../api'
import AppIcon from '../components/AppIcon.vue'
import SkyBanner from '../components/SkyBanner.vue'
import { dayKey, entrySummary } from '../lib/format'
import { moonAt } from '../lib/moon'
import { useLoad } from '../store'

// 跨午夜時換日
const now = ref(new Date())
const timer = setInterval(() => {
  const next = new Date()
  if (dayKey(next) !== dayKey(now.value)) now.value = next
}, 30_000)
onUnmounted(() => clearInterval(timer))

const moon = computed(() => moonAt(now.value))
const { data: entries, error: entriesError } = useLoad(api.entries)
const { data: rituals, error: ritualsError } = useLoad(api.rituals)
const basics = computed(() => rituals.value?.filter((r) => !r.seriesId).slice(0, 4) ?? [])
const lessons = computed(() => rituals.value?.filter((r) => r.seriesId && r.path.includes('/日課/')) ?? [])
const active = computed(() => entries.value?.filter((e) => e.status === 'in_progress') ?? [])
const recent = computed(() => entries.value?.slice(0, 5) ?? [])

const month = computed(() => {
  const [year, m] = [now.value.getFullYear(), now.value.getMonth()]
  const marked = new Map((entries.value ?? []).map((e) => [e.day, e.id]))
  return {
    blanks: new Date(year, m, 1).getDay(),
    days: Array.from({ length: new Date(year, m + 1, 0).getDate() }, (_, i) => {
      const key = dayKey(new Date(year, m, i + 1))
      return { key, number: i + 1, entry: marked.get(key), isToday: key === dayKey(now.value) }
    }),
  }
})
</script>

<template>
  <SkyBanner :date="now" :moon="moon" />
  <p v-if="entriesError || ritualsError" role="alert">{{ entriesError || ritualsError }}</p>

  <section v-if="active.length" class="paper active">
    <h2>尚未結束的練習</h2>
    <div v-for="e in active" :key="e.id" class="row"><span><b>{{ e.title }}</b><small>{{ e.day }}　{{ e.clock }}</small></span><RouterLink class="button primary" :to="`/session/${e.id}`">繼續</RouterLink></div>
  </section>

  <div class="row heading"><h2>基本儀式</h2><RouterLink class="more" to="/rituals">全部儀式　›</RouterLink></div>
  <div class="quick">
    <RouterLink v-for="r in basics" :key="r.id" class="paper" :to="`/rituals/${r.id}/start`"><AppIcon name="ritual" /><span>{{ r.title }}</span>›</RouterLink>
  </div>

  <div class="grid">
    <div>
      <section v-if="lessons.length" class="paper">
        <h2>每日課程</h2>
        <RouterLink v-for="r in lessons" :key="r.id" class="line" :to="`/rituals/${r.id}`">
          <AppIcon name="today" /><span><b>{{ r.title }}</b><small>{{ r.intro }}</small></span>›
        </RouterLink>
      </section>
      <section class="paper">
        <div class="row"><h2>最近紀錄</h2><RouterLink class="more" to="/journal">查看日誌　›</RouterLink></div>
        <RouterLink v-for="e in recent" :key="e.id" class="line" :to="`/journal/${e.id}`">
          <AppIcon :name="e.hasDraw ? 'card' : 'ritual'" />
          <span><b>{{ e.title }}</b><small>{{ entrySummary(e) }}</small></span><time>{{ e.day.slice(5).replace('-', ' / ') }}　{{ e.clock }}</time>›
        </RouterLink>
        <p v-if="entries && !recent.length" class="muted">還沒有紀錄。</p>
      </section>
    </div>
    <section class="paper calendar">
      <h2>{{ now.getMonth() + 1 }} 月</h2>
      <div class="month">
        <span v-for="d in '日一二三四五六'" :key="d">{{ d }}</span>
        <i v-for="i in month.blanks" :key="`blank-${i}`" />
        <template v-for="d in month.days" :key="d.key">
          <RouterLink v-if="d.entry" class="day has" :class="{ now: d.isToday }" :to="`/journal/${d.entry}`" :aria-label="`${d.key} 有紀錄`">{{ d.number }}</RouterLink>
          <span v-else class="day" :class="{ now: d.isToday }">{{ d.number }}</span>
        </template>
      </div>
    </section>
  </div>
</template>

<style scoped>
.active { margin-top: 22px; border-color: #c9a566; }
.active .row + .row { margin-top: 12px; }
.heading { margin-top: 25px; }
.heading h2 { margin: 0; }
.quick { display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: 14px; margin-top: 14px; }
.quick a { display: flex; align-items: center; gap: 10px; padding: 16px 14px; font: 600 16px var(--serif); transition: .2s; }
.quick a:hover { border-color: #b48d4e; transform: translateY(-2px); }
.quick span { flex: 1; }
.grid { display: grid; grid-template-columns: minmax(0, 1.55fr) minmax(280px, 1fr); gap: 20px; margin-top: 22px; align-items: start; }
.grid > div { display: grid; gap: 20px; }
.line { display: flex; align-items: center; gap: 12px; padding: 13px 0; border-top: 1px solid var(--line); }
.line:hover b { color: #986629; }
.line span { flex: 1; }
.line time { font-size: 13px; color: #716955; }
.month { display: grid; grid-template-columns: repeat(7, 1fr); gap: 4px; text-align: center; }
.month > span:not(.day) { font-size: 13px; color: #856331; margin: 8px 0; }
.day { position: relative; height: 37px; font: 17px/37px Georgia, serif; border-radius: 9px; }
.now { background: var(--ink); color: #fff9e8; }
a.day:hover { outline: 1px solid var(--gold); }
.has::after { content: ''; position: absolute; bottom: 2px; left: calc(50% - 2px); width: 5px; height: 5px; border-radius: 50%; background: #c29545; }
[role='alert'] { color: #91332f; }
@media (max-width: 1000px) { .grid { grid-template-columns: 100%; } }
</style>
