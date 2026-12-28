<script setup lang="ts">
import { computed, ref } from 'vue'
import { api } from '../api'
import BarList from '../components/BarList.vue'
import PracticeHeatmap from '../components/PracticeHeatmap.vue'
import { dayKey, hours, shiftDay } from '../lib/format'
import { useLoad } from '../store'

const periods = { 7: '近 7 天', 30: '近 30 天', 90: '近 90 天', year: '今年', all: '全部', custom: '自訂' }
const today = dayKey(new Date())
const period = ref<string>('30')
const from = ref(shiftDay(today, -29))
const to = ref(today)
const isValid = computed(() => period.value !== 'custom' || !!from.value && !!to.value && from.value <= to.value)

const range = computed<[string, string]>(() => {
  switch (period.value) {
    case 'all': return ['', '']
    case 'custom': return isValid.value ? [from.value, to.value] : ['', '']
    case 'year': return [`${today.slice(0, 4)}-01-01`, today]
    default: return [shiftDay(today, 1 - Number(period.value)), today]
  }
})
const { data: stats, error } = useLoad(() => api.stats(...range.value), range)
const tiles = computed(() => {
  const s = stats.value
  return s ? [['練習次數', `${s.count} 次`], ['累計時間', hours(s.seconds)], ['練習天數', `${s.days.length} 天`], ['連續練習', `${s.streak} 天`]] : []
})
const shownCards = computed(() => (stats.value ? stats.value.upright + stats.value.reversed : 0))
const uprightPct = computed(() => (shownCards.value ? Math.round(100 * stats.value!.upright / shownCards.value) : 0))
</script>

<template>
  <h1>練習統計</h1>
  <div class="actions" role="group" aria-label="統計期間">
    <button v-for="(title, key) in periods" :key="key" type="button" :aria-pressed="period === String(key)" @click="period = String(key)">{{ title }}</button>
    <template v-if="period === 'custom'">
      <input v-model="from" type="date" aria-label="開始日期" /><span>到</span><input v-model="to" type="date" aria-label="結束日期" />
    </template>
  </div>
  <p v-if="!isValid" role="alert">開始日期要早於或等於結束日期。</p>
  <p v-else-if="error" role="alert">{{ error }}</p>
  <template v-else-if="stats">
    <p v-if="stats.from" class="muted">{{ stats.from }} 到 {{ stats.to }}</p>
    <dl><div v-for="[name, value] in tiles" :key="name"><dt>{{ name }}</dt><dd>{{ value }}</dd></div></dl>
    <p v-if="!stats.count" class="muted">這段時間還沒有練習紀錄。</p>
    <template v-else>
      <p class="muted">累計時間來自 {{ stats.timedCount }} 筆有記錄時間的練習，期間內最長連續 {{ stats.longest }} 天。</p>
      <section class="paper"><h2>每日練習</h2><PracticeHeatmap :days="stats.days" :from="stats.from" :to="stats.to" @open="$router.push({ path: '/journal', query: { day: $event } })" /></section>
      <div class="pair">
        <section class="paper"><h2>儀式</h2><BarList :items="stats.rituals" empty="還沒有紀錄。" shows-time /></section>
        <section class="paper"><h2>月相</h2><BarList :items="stats.phases" empty="還沒有紀錄。" /></section>
        <section class="paper"><h2>心情變化</h2><BarList :items="stats.moods" empty="同時記下執行前後的心情，就會列在這裡。" /></section>
        <section class="paper">
          <h2>塔羅</h2>
          <p class="muted">抽牌 {{ stats.draws }} 次，翻開 {{ shownCards }} 張<template v-if="stats.hidden">，{{ stats.hidden }} 張未翻開</template></p>
          <template v-if="shownCards">
            <div class="split" aria-hidden="true"><i v-if="stats.upright" class="upright" :style="{ flex: stats.upright }" /><i v-if="stats.reversed" class="reversed" :style="{ flex: stats.reversed }" /></div>
            <div class="row"><span><i class="key upright" />正位 {{ stats.upright }} 張 · {{ uprightPct }}%</span><span><i class="key reversed" />逆位 {{ stats.reversed }} 張 · {{ 100 - uprightPct }}%</span></div>
            <small v-if="stats.onlyUpright || stats.unknownSides">其中 {{ stats.canReverse }} 次允許逆位，{{ stats.onlyUpright }} 次僅正位<template v-if="stats.unknownSides">，{{ stats.unknownSides }} 次沒有記錄</template>。</small>
            <h3>常見的牌</h3>
          </template>
          <BarList :items="stats.cards" empty="翻開的牌會列在這裡。" />
        </section>
      </div>
    </template>
  </template>
</template>

<style scoped>
[aria-pressed='true'] { background: var(--ink); color: #fff7e3; }
dl { display: grid; grid-template-columns: repeat(4, 1fr); margin: 0; padding: 22px 0; color: #fff9e9; background: radial-gradient(ellipse at 85% 0%, #3b5573, transparent 68%), #182e4e; border-radius: 15px; }
dl div { padding: 0 24px; }
dl div + div { border-left: 1px solid #ffdf9b52; }
dt { font-size: 14px; color: #efd5a5; }
dd { margin: 4px 0 0; font: clamp(20px, 2vw, 28px) Georgia, var(--serif); }
.pair { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 20px; margin-top: 20px; align-items: start; }
h3 { margin-top: 18px; }
.split { display: flex; gap: 2px; height: 12px; margin-bottom: 8px; }
.split i:first-child { border-radius: 4px 0 0 4px; }
.split i:last-child { border-radius: 0 4px 4px 0; }
.split i:only-child { border-radius: 4px; }
.upright { background: #2f6a9f; }
.reversed { background: #a8742a; }
.key { display: inline-block; width: 11px; height: 11px; margin-right: 6px; border-radius: 3px; }
@media (max-width: 1000px) { .pair { grid-template-columns: 100%; } dl { grid-template-columns: repeat(2, 1fr); gap: 16px 0; } }
@media (max-width: 700px) { dl div:nth-child(odd) { border-left: 0; } dl div { padding: 0 18px; } }
</style>
