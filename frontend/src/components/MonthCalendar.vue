<script setup lang="ts">
import { computed } from 'vue'
import { dayKey } from '../lib/format'

const props = defineProps<{ counts: Map<string, number> }>()
const month = defineModel<string>('month', { required: true }) // 2026-12
const day = defineModel<string>('day', { required: true }) // 空字串表示整個月

const today = dayKey(new Date())
const first = computed(() => new Date(`${month.value}-01T12:00:00`))
const blanks = computed(() => first.value.getDay())
const days = computed(() => {
  const count = new Date(first.value.getFullYear(), first.value.getMonth() + 1, 0).getDate()
  return Array.from({ length: count }, (_, i) => {
    const key = `${month.value}-${String(i + 1).padStart(2, '0')}`
    return { key, number: i + 1, count: props.counts.get(key) ?? 0 }
  })
})
function go(by: number) {
  const d = new Date(first.value)
  d.setMonth(d.getMonth() + by)
  show(dayKey(d).slice(0, 7))
}
function show(key: string) {
  if (!key) return
  month.value = key
  day.value = ''
}
</script>

<template>
  <div class="row">
    <button type="button" aria-label="上個月" @click="go(-1)">‹</button>
    <h2>{{ first.getFullYear() }} 年 {{ first.getMonth() + 1 }} 月</h2>
    <button type="button" aria-label="下個月" @click="go(1)">›</button>
  </div>
  <div class="month">
    <span v-for="d in '日一二三四五六'" :key="d">{{ d }}</span>
    <i v-for="i in blanks" :key="`blank-${i}`" />
    <button
      v-for="d in days" :key="d.key" type="button" :class="{ has: d.count, now: d.key === today }" :aria-pressed="d.key === day"
      :aria-label="`${d.key}，${d.count} 筆`" @click="day = d.key === day ? '' : d.key"
    >{{ d.number }}</button>
  </div>
  <button v-if="month !== today.slice(0, 7)" type="button" class="plain" @click="show(today.slice(0, 7))">回到這個月</button>
</template>

<style scoped>
h2 { margin: 0; font-size: 18px; }
.row button { padding: 4px 13px; }
.month { display: grid; grid-template-columns: repeat(7, 1fr); gap: 3px; margin-top: 8px; text-align: center; }
.month span { font-size: 13px; color: #856331; }
.month button { position: relative; height: 36px; padding: 0; border-color: transparent; background: none; font: 16px Georgia, serif; }
.month button:hover { border-color: var(--gold); }
.month .now { font-weight: bold; color: #8a5a1c; }
.month [aria-pressed='true'] { background: var(--ink); color: #fff9e8; }
.has::after { content: ''; position: absolute; bottom: 3px; left: calc(50% - 2px); width: 5px; height: 5px; border-radius: 50%; background: #c29545; }
</style>
