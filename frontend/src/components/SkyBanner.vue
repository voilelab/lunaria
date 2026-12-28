<script setup lang="ts">
import { computed } from 'vue'
import type { Moon } from '../lib/moon'

const props = defineProps<{ date: Date; moon: Moon }>()

// 固定種子，星空每次相同
let seed = 63
const random = () => (seed = (seed * 16807) % 2147483647) / 2147483647
const stars = Array.from({ length: 210 }, () => ({ x: Math.floor(random() * 1000), y: Math.floor(random() * 240), r: .3 + random() * .9, opacity: .25 + random() * .72 }))
const hills = [0, 1, 2].map((i) => {
  let path = 'M0 250'
  for (let j = 0; j <= 100; j++) {
    path += `L${10 * j} ${Math.round(202 + i * 14 + 10 * Math.sin(j * .37 + i) + 6 * Math.sin(j * .7) - random() * 8 - 48 * Math.exp(-((j - 96 + i * 3) ** 2) / 32))}`
  }
  return { path: path + 'V250Z', fill: ['#314761', '#233955', '#152944'][i] }
})
const sparkles = [[530, 60], [908, 84], [616, 158], [835, 116], [745, 26], [960, 47], [655, 116]]

const lit = computed(() => {
  const curve = Math.abs(1 - (2 * props.moon.percent) / 100) * 56
  return `M745 60A56 56 0 0 1 745 172A${curve} 56 0 0 ${props.moon.percent > 50 ? 1 : 0} 745 60Z`
})
const title = computed(() => `${props.date.getFullYear()} 年 ${props.date.getMonth() + 1} 月 ${props.date.getDate()} 日`)
</script>

<template>
  <section class="sky">
    <svg viewBox="0 0 1000 240" preserveAspectRatio="xMaxYMid slice" aria-hidden="true">
      <defs>
        <radialGradient id="ivory"><stop stop-color="#fff8dd" /><stop offset="1" stop-color="#eed097" /></radialGradient>
        <radialGradient id="nebula" cx="74%" cy="60%" r="58%"><stop stop-color="#486081" /><stop offset=".64" stop-color="#203858" /><stop offset="1" stop-color="#142743" /></radialGradient>
      </defs>
      <path fill="url(#nebula)" d="M0 0H1000V240H0Z" />
      <circle v-for="(s, i) in stars" :key="i" :cx="s.x" :cy="s.y" :r="s.r" :opacity="s.opacity" fill="#f7e2a9" />
      <g fill="none" stroke="#ebcd90" stroke-width=".6" opacity=".8">
        <circle v-for="(r, i) in [70, 86, 90, 124, 164, 216]" :key="r" cx="745" cy="116" :r="r" :stroke-dasharray="i % 2 ? '1 5' : undefined" />
        <path v-for="i in 72" :key="i" :transform="`rotate(${i * 5} 745 116)`" :d="`M745 44v-${i % 3 ? 5 : 11}`" />
        <ellipse cx="745" cy="116" rx="284" ry="61" transform="rotate(-15 745 116)" />
        <path d="M745 0V240M444 116H1000" opacity=".55" />
      </g>
      <circle cx="745" cy="116" r="56" fill="#192e4b" stroke="#f1d497" />
      <path fill="url(#ivory)" :d="lit" :transform="moon.isWaning ? 'translate(1490 0) scale(-1 1)' : undefined" />
      <path v-for="[x, y] in sparkles" :key="`${x}-${y}`" fill="#f3d59e" :transform="`translate(${x} ${y})`" d="M0-12Q1 0 8 0Q1 1 0 12Q-1 1-8 0Q-1 0 0-12" />
      <path v-for="h in hills" :key="h.fill" :fill="h.fill" stroke="#c5ab78" stroke-width=".6" :d="h.path" />
    </svg>
    <div class="text">
      <small>LUNARIA　/　觀測書桌</small>
      <h1>{{ title }}</h1>
      <div>星期{{ '日一二三四五六'[date.getDay()] }}　·　{{ moon.name }}　{{ moon.percent }}%</div>
    </div>
  </section>
</template>

<style scoped>
.sky { position: relative; overflow: hidden; isolation: isolate; border-radius: 18px; background: #192f4d; color: #fff9e9; box-shadow: 0 7px 24px #172b4914; }
.sky svg { position: absolute; inset: 0; width: 100%; height: 100%; z-index: -1; }
.text { padding: clamp(26px, 3.2vw, 48px); background: linear-gradient(90deg, #162b49 0%, #162b49ac 34%, transparent 63%); }
.text small { letter-spacing: .17em; font: 13px Georgia, var(--serif); color: #eed095; }
.text h1 { font: normal clamp(27px, 3vw, 43px) var(--serif); letter-spacing: .04em; margin: 13px 0; }
/* 月亮移到日期右邊 */
@media (max-width: 700px) { .sky svg { translate: 28% 0; } .text { padding: 26px 20px; } .text h1 { font-size: 24px; } }
</style>
