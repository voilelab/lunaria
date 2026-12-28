<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ status: { message: string; progress?: number; isError: boolean } }>()

const TICKS = 72
const ratio = computed(() => Math.min(props.status.progress ?? 0, 1))
const percent = computed(() => props.status.progress === undefined ? undefined : Math.floor(ratio.value * 100))
// 月亮隨進度由新月到滿月
const lit = computed(() => `M120 72A48 48 0 0 1 120 168A${Math.abs(1 - 2 * ratio.value) * 48} 48 0 0 ${ratio.value > .5 ? 1 : 0} 120 72Z`)
const stars = [[14, 42, .8], [224, 32, 1], [236, 196, .7], [8, 200, .9]] as const
const reload = () => location.reload()
</script>

<template>
  <main class="loading">
    <svg viewBox="0 0 240 240" fill="none" aria-hidden="true">
      <defs>
        <radialGradient id="loading-sky"><stop offset=".5" stop-color="#2c4668" /><stop offset="1" stop-color="#182e50" /></radialGradient>
        <radialGradient id="loading-moon"><stop stop-color="#fff8dd" /><stop offset="1" stop-color="#eed097" /></radialGradient>
      </defs>
      <circle cx="120" cy="120" r="76" fill="url(#loading-sky)" stroke="#ad8039" />
      <circle cx="120" cy="120" r="62" stroke="#ebcd90" stroke-width=".7" stroke-dasharray="1 5" />
      <circle cx="120" cy="120" r="48" fill="#142743" stroke="#ebcd90" stroke-width=".7" />
      <path :d="lit" fill="url(#loading-moon)" />
      <path v-for="i in TICKS" :key="i" class="tick" :class="{ on: i <= ratio * TICKS }" :transform="`rotate(${(i - 1) * 360 / TICKS} 120 120)`" :d="`M120 38v-${i % 6 === 1 ? 10 : 5}`" />
      <g v-if="!status.isError" class="orbit"><circle cx="120" cy="120" r="100" stroke="#ad8039" stroke-width=".6" opacity=".5" /><path fill="#ad8039" d="M120 10Q121 19 128 20Q121 21 120 30Q119 21 112 20Q119 19 120 10" /></g>
      <path v-for="([x, y, size], i) in stars" :key="i" class="star" :style="{ animationDelay: `${i * -.7}s` }" :transform="`translate(${x} ${y}) scale(${size})`" fill="#ad8039" d="M0-8Q1 0 6 0Q1 1 0 8Q-1 1-6 0Q-1 0 0-8" />
    </svg>
    <h1>Lunaria<small>月相塔羅</small></h1>
    <p :role="status.isError ? 'alert' : 'status'">{{ status.message }}</p>
    <div v-if="percent !== undefined" class="percent" role="progressbar" aria-label="載入進度" :aria-valuenow="percent" aria-valuemin="0" aria-valuemax="100">{{ percent }}%</div>
    <button v-if="status.isError" type="button" @click="reload">重新載入</button>
  </main>
</template>

<style scoped>
/* 稍後才淡入，很快載入完時不會閃一下 */
.loading { min-height: 100dvh; display: grid; justify-items: center; align-content: center; padding: 24px; text-align: center; animation: appear .5s .2s backwards; }
svg { width: min(260px, 66vw); overflow: visible; }
.tick { stroke: #ad8039; stroke-width: 1.2; opacity: .28; transition: opacity .3s; }
.tick.on { opacity: 1; }
.orbit { transform-origin: 120px 120px; animation: orbit 14s linear infinite; }
.star { animation: twinkle 3.5s ease-in-out infinite; }
h1 { margin: 22px 0 14px; font: bold 31px Georgia, serif; letter-spacing: .025em; }
h1 small { margin-top: 6px; font: 14px var(--serif); letter-spacing: .3em; text-indent: .3em; }
p { margin: 0; max-width: 460px; }
.percent { color: #80602e; font: 15px Georgia, serif; font-variant-numeric: tabular-nums; }
button { margin-top: 16px; }
@keyframes appear { from { opacity: 0; } }
@keyframes orbit { to { transform: rotate(1turn); } }
@keyframes twinkle { 50% { opacity: .25; } }
</style>
