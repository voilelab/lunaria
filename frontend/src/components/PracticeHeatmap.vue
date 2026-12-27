<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Count } from '../api'
import { parseDay, shiftDay } from '../lib/format'

const props = defineProps<{ days: Count[]; from: string; to: string }>()
defineEmits<{ open: [day: string] }>()

const counts = computed(() => new Map(props.days.map((d) => [d.name, d.count])))
const years = computed(() => [Number(props.from.slice(0, 4)), Number(props.to.slice(0, 4))])
const isLong = computed(() => shiftDay(props.from, 366) < props.to) // 超過一年時逐年顯示
const year = ref(0)
watch(() => [props.from, props.to], () => { year.value = years.value[1] }, { immediate: true })

const range = computed(() => {
  if (!isLong.value) return [props.from, props.to]
  const [start, end] = [`${year.value}-01-01`, `${year.value}-12-31`]
  return [props.from > start ? props.from : start, props.to < end ? props.to : end]
})
interface Cell { key: string; count: number; label: string }
const weeks = computed(() => {
  const [from, to] = range.value
  const list: { month: string; cells: (Cell | null)[] }[] = []
  for (let start = shiftDay(from, -parseDay(from).getDay()); start <= to; start = shiftDay(start, 7)) {
    const cells = Array.from({ length: 7 }, (_, i) => {
      const key = shiftDay(start, i)
      const count = counts.value.get(key) ?? 0
      return key < from || key > to ? null : { key, count, label: `${key}，${count} 筆` }
    })
    const first = start < from ? from : start
    list.push({ month: !list.length || Number(first.slice(8)) <= 7 ? `${Number(first.slice(5, 7))}月` : '', cells })
  }
  // 開頭不完整的月份太短，標籤會和下個月重疊
  if (list.slice(1, 3).some((w) => w.month)) list[0].month = ''
  return list
})
const active = ref('')
</script>

<template>
  <div v-if="isLong" class="years">
    <button type="button" :disabled="year <= years[0]" @click="year--">上一年</button><strong>{{ year }} 年</strong><button type="button" :disabled="year >= years[1]" @click="year++">下一年</button>
  </div>
  <div class="scroll">
    <div class="map" @mouseleave="active = ''">
      <div class="week names"><span /><span v-for="d in '日一二三四五六'" :key="d">{{ d }}</span></div>
      <div v-for="(w, i) in weeks" :key="i" class="week">
        <span>{{ w.month }}</span>
        <template v-for="(c, j) in w.cells" :key="j">
          <button v-if="c" type="button" :class="`level${Math.min(4, c.count)}`" :title="c.label" :aria-label="c.label" @mouseenter="active = c.label" @focus="active = c.label" @click="$emit('open', c.key)" />
          <i v-else />
        </template>
      </div>
    </div>
  </div>
  <div class="row">
    <small>{{ active || '點選日期查看當天的日誌' }}</small>
    <small class="legend">每日筆數<template v-for="(n, i) in ['0', '1', '2', '3', '4+']" :key="n"><i :class="`level${i}`" />{{ n }}</template></small>
  </div>
</template>

<style scoped>
.years { display: flex; justify-content: center; align-items: center; gap: 12px; }
.years button { padding: 5px 13px; }
.scroll { overflow-x: auto; margin: 12px 0; padding: 2px; }
.map { display: flex; gap: 3px; }
.week { display: grid; grid-template-rows: 20px repeat(7, 15px); gap: 3px; flex: 0 1 15px; min-width: 11px; }
.week span { width: 0; font-size: 12px; line-height: 15px; white-space: nowrap; color: #75674f; }
.names { flex: 0 0 20px; }
.week button { padding: 0; border: 0; border-radius: 3px; }
.week button:hover, .week button:focus-visible { outline: 2px solid var(--gold); outline-offset: 1px; }
.legend { display: flex; align-items: center; gap: 6px; }
.legend i { width: 13px; height: 13px; margin-left: 4px; border-radius: 3px; }
.level0 { background: #ede6d9; }
.level1 { background: #b9cad1; }
.level2 { background: #849faf; }
.level3 { background: #496886; }
.level4 { background: #162e50; }
</style>
