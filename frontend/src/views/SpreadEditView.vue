<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, errorText, imageUrl, type SpreadEdit } from '../api'
import ImagePicker from '../components/ImagePicker.vue'
import LeaveGuard from '../components/LeaveGuard.vue'
import { useAction } from '../lib/form'
import { holdSync } from '../sync'
import { guides } from '../lib/guides'

const props = defineProps<{ id?: string }>()
holdSync()
const route = useRoute()
const router = useRouter()

const form = ref<SpreadEdit>()
const saved = ref('')
const loadError = ref('')
const selected = ref(0)
const { isBusy, error, run } = useAction()
const isDirty = computed(() => !!form.value && JSON.stringify(form.value) !== saved.value)

// 只載入一次，避免外部變動蓋掉編輯中的內容
async function load() {
  const from = props.id || String(route.query.from ?? '')
  if (!from) {
    form.value = { id: '', version: '', title: '', aspectRatio: 1, cardWidthPct: 18, guide: '', background: '', slots: [{ order: 1, name: '第 1 張', x: 50, y: 50, rotation: 0 }] }
  } else {
    const { id, version, title, aspectRatio, cardWidthPct, guide, background, slots } = (await api.spreads()).find((s) => s.id === from) ?? {}
    if (!id) throw new Error('找不到牌陣')
    form.value = { id: props.id ? id : '', version: props.id ? version! : '', title: title! + (props.id ? '' : ' 副本'), aspectRatio: aspectRatio || 2, cardWidthPct: cardWidthPct || 12, guide: guide!, background: background!, slots: slots!.map((s) => ({ ...s })) }
  }
  saved.value = JSON.stringify(form.value)
}
load().catch((e) => { loadError.value = errorText(e) })

const board = ref<HTMLElement>()
const slot = computed(() => form.value?.slots[selected.value])
const round = (n: number) => Math.round(Math.min(100, Math.max(0, n)) * 10) / 10

function grab(i: number, event: PointerEvent) {
  selected.value = i
  ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
}
function drag(i: number, event: PointerEvent) {
  if (!(event.currentTarget as HTMLElement).hasPointerCapture(event.pointerId)) return
  const box = board.value!.getBoundingClientRect()
  form.value!.slots[i].x = round((event.clientX - box.left) / box.width * 100)
  form.value!.slots[i].y = round((event.clientY - box.top) / box.height * 100)
}
const arrows: Record<string, [number, number]> = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }
function nudge(i: number, event: KeyboardEvent) {
  const by = arrows[event.key]
  if (!by) return
  event.preventDefault()
  const step = event.shiftKey ? 5 : 1
  const s = form.value!.slots[i]
  s.x = round(s.x + by[0] * step)
  s.y = round(s.y + by[1] * step)
}
function add() {
  const slots = form.value!.slots
  slots.push({ order: 0, name: `第 ${slots.length + 1} 張`, x: 50, y: 50, rotation: 0 })
  selected.value = slots.length - 1
}
function remove() {
  form.value!.slots.splice(selected.value, 1)
  selected.value = Math.max(0, selected.value - 1)
}
function move(by: number) {
  const slots = form.value!.slots
  const [s] = slots.splice(selected.value, 1)
  selected.value += by
  slots.splice(selected.value, 0, s)
}
async function save() {
  if (await run(() => api.saveSpread(form.value!))) {
    saved.value = JSON.stringify(form.value)
    router.push('/spreads')
  }
}
</script>

<template>
  <RouterLink class="more" to="/spreads">‹　全部牌陣</RouterLink>
  <h1>{{ id ? '編輯牌陣' : '新增牌陣' }}</h1>
  <p v-if="loadError" role="alert">{{ loadError }}</p>
  <form v-if="form" class="paper" @submit.prevent="save">
    <label class="field"><span>牌陣名稱</span><input v-model="form.title" required /></label>
    <div class="editor">
      <div>
        <div ref="board" class="board" :style="{ aspectRatio: form.aspectRatio || 1, backgroundImage: form.background ? `url('${imageUrl(form.background)}')` : undefined }">
          <svg v-if="guides[form.guide]" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true"><path :d="guides[form.guide]" /></svg>
          <button
            v-for="(s, i) in form.slots" :key="i" type="button" class="card" :aria-label="`牌位 ${i + 1}：${s.name}`" :aria-pressed="i === selected"
            :style="{ left: `${s.x}%`, top: `${s.y}%`, width: `${form.cardWidthPct}%`, rotate: `${s.rotation}deg` }"
            @pointerdown="grab(i, $event)" @pointermove="drag(i, $event)" @keydown="nudge(i, $event)" @focus="selected = i"
          ><b :style="{ rotate: `${-s.rotation}deg` }">{{ i + 1 }}</b></button>
        </div>
        <small>拖曳牌位，或用方向鍵微調，按住 Shift 一次移動較多。</small>
      </div>
      <div class="side">
        <fieldset v-if="slot">
          <legend>牌位 {{ selected + 1 }}</legend>
          <label class="field"><span>名稱</span><input v-model="slot.name" required /></label>
          <div class="numbers">
            <label class="field"><span>X</span><input v-model.number="slot.x" type="number" min="0" max="100" step="any" required /></label>
            <label class="field"><span>Y</span><input v-model.number="slot.y" type="number" min="0" max="100" step="any" required /></label>
            <label class="field"><span>角度</span><input v-model.number="slot.rotation" type="number" min="-360" max="360" step="any" required /></label>
          </div>
          <div class="actions">
            <button type="button" :disabled="!selected" @click="move(-1)">順序往前</button>
            <button type="button" :disabled="selected === form.slots.length - 1" @click="move(1)">順序往後</button>
            <button type="button" class="plain danger" :disabled="form.slots.length === 1" @click="remove">移除牌位</button>
          </div>
        </fieldset>
        <button type="button" @click="add">加入牌位</button>
        <div class="numbers">
          <label class="field"><span>畫布寬高比</span><input v-model.number="form.aspectRatio" type="number" min=".2" max="5" step="any" required /></label>
          <label class="field"><span>牌寬（%）</span><input v-model.number="form.cardWidthPct" type="number" min="1" max="100" step="any" required /></label>
        </div>
        <label class="field">
          <span>連線圖</span>
          <select v-model="form.guide">
            <option value="">沒有</option><option value="hexagram">六芒星</option><option value="grand-cross">十字</option><option value="choice">二選一</option>
            <option v-if="form.guide && !guides[form.guide]" :value="form.guide">{{ form.guide }}</option>
          </select>
        </label>
        <ImagePicker v-model="form.background" use="spread" label="背景圖片" />
      </div>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <div class="actions"><button type="submit" class="primary" :disabled="isBusy">儲存</button><RouterLink class="button" to="/spreads">取消</RouterLink></div>
  </form>
  <LeaveGuard :is-dirty="isDirty" />
</template>

<style scoped>
h1 { margin: 14px 0; }
form, .side, fieldset { display: grid; gap: 16px; }
.side { align-content: start; }
fieldset { margin: 0; padding: 14px; border: 1px solid var(--line); border-radius: 10px; }
.editor { display: grid; grid-template-columns: minmax(0, 1.5fr) minmax(260px, 1fr); gap: 24px; align-items: start; }
.board { position: relative; width: 100%; background: #f6eedf center / 100% 100%; border: 1px solid var(--line); border-radius: 9px; touch-action: none; }
svg { position: absolute; inset: 0; width: 100%; height: 100%; color: #b48841; opacity: .8; }
path { fill: none; stroke: currentColor; stroke-width: .36; }
.card { position: absolute; translate: -50% -50%; aspect-ratio: .586; display: grid; place-items: center; padding: 0; container-type: inline-size; cursor: grab; transition: none; background: linear-gradient(#142a4f88, #142a4f88), url(../assets/back.webp) center / 100% 100%; border: 1px solid #d4b06f; border-radius: 6%; }
.card[aria-pressed='true'] { outline: 3px solid var(--gold); outline-offset: 2px; z-index: 1; }
b { display: grid; place-items: center; width: clamp(16px, 46cqw, 44px); aspect-ratio: 1; background: #fff6da; color: var(--ink); border-radius: 50%; font: clamp(12px, 30cqw, 26px) Georgia, serif; }
.numbers { display: grid; grid-template-columns: repeat(auto-fit, minmax(80px, 1fr)); gap: 10px; }
.numbers input { width: 100%; padding-inline: 10px; }
@media (max-width: 1000px) { .editor { grid-template-columns: 100%; } }
</style>
