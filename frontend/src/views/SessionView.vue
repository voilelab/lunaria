<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { imageUrl, type Card, type EntryPatch } from '../api'
import CardDialog from '../components/CardDialog.vue'
import FinishDialog from '../components/FinishDialog.vue'
import MarkdownText from '../components/MarkdownText.vue'
import ModalDialog from '../components/ModalDialog.vue'
import MotionView from '../components/MotionView.vue'
import TarotBoard from '../components/TarotBoard.vue'
import { duration, stepLabel } from '../lib/format'
import { unlockSound } from '../lib/sound'
import { promptsAt } from '../practice/prompts'
import { usePractice } from '../practice/session'
import { holdSync } from '../sync'

const props = defineProps<{ id: string }>()
const router = useRouter()
holdSync() // 練習中不打擾
const p = usePractice(props.id)
const { session, steps, index, step, current, total, isRunning, isTimeUp, isLast, draw, blockedBy, error, saveError, isBusy } = p

const settings = computed(() => session.value?.settings)
const showsText = ref(true)
const showsClock = ref(true)
watch(settings, (s) => {
  if (s) [showsText.value, showsClock.value] = [s.details, s.showClock]
}, { once: true })
watch(session, (s) => { if (s && s.entry?.status !== 'in_progress') void router.replace(`/journal/${props.id}`) })
watch(index, () => window.scrollTo(0, 0))

const finishing = ref<'done' | 'early'>()
const showsSteps = ref(false)
const opened = ref<{ card: Card; isReversed: boolean }>()
let wasRunning = false

const hidden = computed(() => draw.value?.cards.filter((c) => !c.isRevealed).map((c) => c.slot) ?? [])
const faces = computed(() => draw.value?.cards.flatMap((c, i) => {
  const card = session.value?.cards[i]
  return c.isRevealed && card ? [{ card, isReversed: c.isReversed }] : []
}) ?? [])
const prompts = computed(() => (step.value ? promptsAt(step.value, current.value.ms / 1000) : []))
const contemplations = computed(() => (step.value?.art && settings.value?.showPrompts ? faces.value.map((f) => f.card.contemplation).filter(Boolean) : []))
const remaining = computed(() => Math.ceil(total.value - current.value.ms / 1000))
const spent = computed(() => steps.reduce((sum, s) => sum + s.ms, 0) / 1000)

function openFinish(kind: 'done' | 'early') {
  wasRunning = isRunning.value
  p.hold()
  finishing.value = kind
}
function closeFinish() {
  finishing.value = undefined
  if (wasRunning && session.value?.entry?.status === 'in_progress') p.run()
}
function next() {
  unlockSound()
  if (p.forward()) {
    wasRunning = !total.value
    finishing.value = 'done'
  }
}
function toggle() {
  unlockSound()
  if (isRunning.value) p.pause()
  else p.run()
}
async function finish(patch: Partial<EntryPatch>) {
  await p.finish(finishing.value === 'early', patch)
  await router.replace(`/journal/${props.id}`)
}
async function discard() {
  await p.discard()
  await router.replace('/')
}
</script>

<template>
  <p v-if="!session && error" role="alert">{{ error }}　<RouterLink class="more" to="/">返回首頁</RouterLink></p>
  <template v-else-if="session?.entry?.status === 'in_progress'">
    <header class="row">
      <RouterLink class="button" to="/">暫時離開</RouterLink>
      <strong>{{ session.entry.title }}<template v-if="step"> · {{ index + 1 }} / {{ steps.length }}</template></strong>
      <div class="actions">
        <button v-if="step" type="button" @click="showsSteps = true">完整流程</button>
        <button type="button" @click="openFinish('early')">提前結束</button>
      </div>
    </header>
    <progress v-if="step" :max="steps.length" :value="index + 1" aria-label="步驟進度" />
    <p v-if="saveError" role="alert">進度尚未儲存：{{ saveError }}　<button type="button" @click="p.save">重試</button></p>

    <section v-if="session.blocked" class="paper focus">
      <h1>無法繼續引導</h1>
      <p>{{ session.blocked }}。已完成的紀錄都還在，可以在這裡結束並補上感受。</p>
      <button type="button" class="primary" @click="openFinish('early')">結束並保存</button>
    </section>

    <section v-else-if="step" :key="index" class="paper focus">
      <small>{{ stepLabel(step) }}</small>
      <h1>{{ step.title }}</h1>

      <img v-if="step.image" class="picture" :src="imageUrl(step.image)" alt="" />

      <div v-if="step.art && faces.length" class="faces">
        <button v-for="f in faces" :key="f.card.id" type="button" :aria-label="`查看${f.card.title}`" @click="opened = f">
          <img :src="imageUrl(f.card.image)" :alt="f.card.title" :style="{ rotate: f.isReversed ? '180deg' : undefined }" /><small>{{ f.card.title }}</small>
        </button>
      </div>

      <MotionView v-if="!(step.kind === 'tarot' && draw)" :step="step" :elapsed="step.kind === 'breath' ? current.ms : undefined" :is-held="total > 0 && !isRunning" />

      <template v-if="step.kind === 'tarot'">
        <button v-if="!draw" type="button" class="primary draw" :disabled="isBusy" @click="p.drawCards">抽牌</button>
        <template v-else>
          <TarotBoard :draw="draw" :cards="session.cards" :is-busy="isBusy" @reveal="p.reveal([$event])" @open="(card, isReversed) => (opened = { card, isReversed })" />
          <div v-if="hidden.length" class="actions center">
            <button type="button" :disabled="isBusy" @click="p.reveal([hidden[0]])">翻開下一張</button>
            <button v-if="hidden.length > 1" type="button" :disabled="isBusy" @click="p.reveal(hidden)">全部翻開</button>
          </div>
        </template>
        <p v-if="error" role="alert">{{ error }}</p>
      </template>

      <div v-if="total" class="timer">
        <strong role="timer">{{ isTimeUp ? '時間到' : showsClock ? duration(remaining) : isRunning ? '進行中' : '已暫停' }}</strong>
        <progress :max="total" :value="current.ms / 1000" aria-label="時間進度" />
        <div class="actions center">
          <button type="button" :disabled="isTimeUp" @click="toggle">{{ isTimeUp ? '計時完成' : isRunning ? '暫停' : current.ms ? '繼續計時' : '開始計時' }}</button>
          <button type="button" class="plain" @click="showsClock = !showsClock">{{ showsClock ? '隱藏倒數' : '顯示倒數' }}</button>
        </div>
      </div>

      <div v-if="prompts.length || contemplations.length" class="prompts" aria-live="polite">
        <p v-for="t in prompts" :key="t">{{ t }}</p>
        <MarkdownText v-for="t in contemplations" :key="t" :text="t" />
      </div>

      <template v-if="step.text">
        <MarkdownText v-if="showsText" class="text" :text="step.text" />
        <button type="button" class="plain" @click="showsText = !showsText">{{ showsText ? '收起說明' : '展開說明' }}</button>
      </template>

      <details :open="step.kind === 'input' || !!current.note">
        <summary>步驟筆記</summary>
        <textarea v-model="current.note" rows="3" aria-label="步驟筆記" @change="p.save" />
      </details>

      <footer>
        <span v-if="blockedBy" class="muted">{{ blockedBy }}</span>
        <div class="actions center">
          <button v-if="index" type="button" @click="p.back">上一步</button>
          <button type="button" class="primary" :disabled="!!blockedBy" @click="next">{{ isLast ? '完成儀式' : '下一步' }}</button>
        </div>
      </footer>
    </section>

    <FinishDialog
      v-if="finishing" :title="finishing === 'early' ? '提前結束' : '完成儀式'" :save="finish" :discard="discard"
      :summary="`實際耗時 ${duration(Math.round(spent))}，完成 ${steps.filter((s) => s.status).length} / ${steps.length} 步`" @close="closeFinish"
    />
    <ModalDialog v-if="showsSteps" title="完整流程" @close="showsSteps = false">
      <ol><li v-for="(s, i) in session.steps" :key="i" :aria-current="i === index ? 'step' : undefined">{{ s.title }}<small>{{ stepLabel(s) }}<template v-if="steps[i].status">　·　{{ steps[i].status }}</template></small></li></ol>
    </ModalDialog>
    <CardDialog v-if="opened" :card="opened.card" :is-reversed="opened.isReversed" @close="opened = undefined" />
  </template>
</template>

<style scoped>
header { margin-bottom: 14px; }
progress { display: block; appearance: none; width: 100%; height: 5px; border: 0; border-radius: 5px; overflow: hidden; background: #ddcfb1; }
progress::-webkit-progress-bar { background: #ddcfb1; }
progress::-webkit-progress-value { background: #ac813f; }
.focus { margin-top: 20px; padding: clamp(18px, 3vw, 36px); text-align: center; }
.focus h1 { margin: 6px 0 12px; font-size: 30px; }
.center { justify-content: center; }
.draw { font-size: 20px; padding: 14px 44px; }
.faces { display: flex; flex-wrap: wrap; justify-content: center; gap: 14px; margin: 12px 0; }
.faces button { padding: 0; border: 0; background: none; }
.faces img { display: block; max-height: 28vh; max-width: 100%; border-radius: 7px; box-shadow: 0 8px 16px #21253238; }
.picture { display: block; max-width: 100%; max-height: 45vh; margin: 12px auto; border-radius: 8px; }
.timer { max-width: 420px; margin: 12px auto; display: grid; gap: 8px; }
.timer strong { font: clamp(28px, 5vh, 42px) Georgia, var(--serif); font-variant-numeric: tabular-nums; }
.prompts { max-width: 560px; margin: 18px auto; padding: 14px 20px; background: #f4ecdb; border-radius: 12px; font: 19px/1.8 var(--serif); }
.prompts p { margin: 0; white-space: pre-line; }
.text { max-width: 560px; margin: 18px auto 0; line-height: 1.9; }
.text :deep(ul), .text :deep(ol) { width: fit-content; margin-inline: auto; text-align: left; }
details { margin-top: 18px; padding: 12px 0; border-block: 1px solid var(--line); text-align: left; }
summary { cursor: pointer; }
textarea { margin-top: 10px; }
footer { position: sticky; bottom: var(--bottom); display: grid; gap: 8px; margin-top: 18px; padding: 12px 0; background: #fffdf6f2; }
[aria-current] { font-weight: bold; }
</style>
