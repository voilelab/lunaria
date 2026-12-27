<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, shallowRef, watch } from 'vue'
import { api, errorText, type Step } from '../api'
import { captionAt, defaultHeight, drawMotion, layerTypes, width } from '../motion/draw'
import { parseMotion, type Motion } from '../motion/format'

// elapsed 有值時動畫跟著計時走，例如呼吸；isHeld 時停住。
const props = defineProps<{ step: Step; elapsed?: number; isHeld?: boolean }>()

const canvas = ref<HTMLCanvasElement>()
const motion = shallowRef<Motion>()
const warning = ref('')
const position = ref(0)
const isPlaying = ref(!matchMedia('(prefers-reduced-motion: reduce)').matches)
const isDetached = ref(false) // 使用者拖曳過，不再跟著計時

const value = computed(() => {
  const s = props.step
  return motion.value?.param === 'limit' ? String(!!s.limit) : motion.value?.param === 'point' ? s.point ?? '' : s.direction ?? ''
})
const isSynced = computed(() => props.elapsed !== undefined && !isDetached.value)
const caption = computed(() => {
  const m = motion.value
  if (!m) return ''
  return props.isHeld && m.idle ? m.idle : captionAt(m, position.value, value.value)
})

function paint() {
  const context = canvas.value?.getContext('2d')
  if (context && motion.value) drawMotion(context, motion.value, position.value, value.value)
}

const warn = (reason: string) => { warning.value = `Vault 裡的動畫有誤，已改用內建版本：${reason}` }

/** 試畫各時間點，讓寫錯的動畫在載入時就被發現。 */
function verify(m: Motion) {
  const context = document.createElement('canvas').getContext('2d')
  const values = m.variants ? Object.keys(m.variants) : ['']
  if (context) for (const v of values) for (let i = 0; i <= 20; i++) drawMotion(context, m, Math.min(i / 20, .9999), v, .1)
  return m
}

watch(() => props.step.action, async (action) => {
  motion.value = undefined
  warning.value = ''
  isDetached.value = false
  position.value = isPlaying.value ? 0 : .36
  if (!action || action === 'off') return
  try {
    const source = await api.motion(action)
    if (action !== props.step.action) return
    if (source.problem) warn(source.problem)
    try {
      motion.value = verify(parseMotion(source.custom || source.builtin, layerTypes))
    } catch (e) {
      if (!source.custom || !source.builtin) throw e
      warn(errorText(e))
      motion.value = parseMotion(source.builtin, layerTypes)
    }
    await nextTick()
    paint()
  } catch (e) {
    warning.value = `無法顯示動畫：${errorText(e)}`
  }
}, { immediate: true })

let last = 0
let frame = requestAnimationFrame(function loop(now) {
  frame = requestAnimationFrame(loop)
  if (now - last < 33) return
  const delta = Math.min(100, now - (last || now))
  last = now
  const m = motion.value
  if (!m || !isPlaying.value) return
  if (isSynced.value) position.value = (props.elapsed! % (m.seconds * 1000)) / (m.seconds * 1000)
  else if (!props.isHeld) position.value = (position.value + delta / (m.seconds * 1000)) % 1
})
onUnmounted(() => cancelAnimationFrame(frame))
watch([position, value], paint)

function seek(event: Event) {
  isDetached.value = true
  isPlaying.value = false
  position.value = Math.min(.9999, Number((event.target as HTMLInputElement).value) / 1000)
}

function replay() {
  isDetached.value = false
  position.value = 0
  isPlaying.value = true
}
</script>

<template>
  <figure v-if="motion" :class="{ compact: motion.height }">
    <canvas ref="canvas" :width="width * 2" :height="(motion.height ?? defaultHeight) * 2" role="img" :aria-label="`${motion.title}動作示意`" />
    <figcaption>{{ caption }}</figcaption>
    <div class="controls">
      <button type="button" @click="isPlaying = !isPlaying">{{ isPlaying ? '暫停動畫' : '播放動畫' }}</button>
      <input type="range" min="0" max="1000" :value="Math.floor(position * 1000)" aria-label="動畫進度" @input="seek" />
      <button type="button" @click="replay">{{ elapsed === undefined ? '重播' : '同步計時' }}</button>
    </div>
  </figure>
  <p v-if="warning" role="alert">{{ warning }}</p>
</template>

<style scoped>
figure { max-width: 590px; margin: 12px auto 18px; border: 1px solid #b99d68; border-radius: 14px; overflow: hidden; background: #142843; color: #fff7e4; text-align: center; }
.compact { max-width: 415px; }
canvas { display: block; width: 100%; height: auto; }
figcaption { min-height: 2.6em; padding: 8px 12px; background: #203858; color: #ffe5af; }
.controls { display: flex; align-items: center; gap: 14px; padding: 7px 12px; }
.controls button { flex: none; padding: 6px; border: 0; background: none; color: #fff5dc; font-size: 14px; }
.controls button:hover { color: #fac967; text-decoration: underline; }
.controls input { flex: 1; min-width: 0; padding: 0; accent-color: #edc680; }
</style>
