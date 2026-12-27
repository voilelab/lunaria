<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, errorText, Kind, type Card } from '../api'
import { duration, statusText } from '../lib/format'
import { refresh, useLoad } from '../store'
import CardDialog from './CardDialog.vue'
import EntryEditor from './EntryEditor.vue'
import MarkdownText from './MarkdownText.vue'
import ProblemList from './ProblemList.vue'
import TarotBoard from './TarotBoard.vue'

const props = defineProps<{ id: string }>()
const emit = defineEmits<{ deleted: [] }>()
const { data: session, error } = useLoad(() => api.session(props.id), () => props.id)
const entry = computed(() => session.value?.entry)

const isEditing = ref(false)
const isDeleting = ref(false)
const review = ref('')
const isBusy = ref(false)
const actionError = ref('')
const opened = ref<{ card: Card; isReversed: boolean }>()
watch(() => props.id, () => {
  isEditing.value = isDeleting.value = false
  review.value = actionError.value = ''
})

const isActive = computed(() => entry.value?.status === 'in_progress')
const facts = computed(() => {
  const e = entry.value
  if (!e) return []
  return [
    statusText(e.status), e.durationSeconds !== null && duration(e.durationSeconds), e.isPaused && '曾暫停', e.weather,
    e.moonPhase && e.moonPhase + (e.moonPercent === null ? '' : ` ${e.moonPercent}%`),
    [e.moodBefore, e.moodAfter].filter(Boolean).join(' → '),
  ].filter(Boolean)
})
// 沒有記錄時不能推測為禁用逆位
const reversal = computed(() => {
  const value = entry.value?.draw?.allowReversed
  return value === undefined || value === null ? '逆位設定未記錄' : value ? '允許逆位' : '僅正位'
})
const texts = computed(() => {
  const e = entry.value
  return e ? [['意圖', e.intention], ['執行紀錄', e.execution], ['當下感受', e.feeling], ['後續回顧', e.review]].filter(([, text]) => text) : []
})

async function run(action: () => PromiseLike<unknown>) {
  isBusy.value = true
  actionError.value = ''
  try {
    await action()
    refresh()
    return true
  } catch (e) {
    actionError.value = errorText(e)
    return false
  } finally {
    isBusy.value = false
  }
}
async function addReview() {
  if (review.value.trim() && await run(() => api.appendReview(props.id, review.value))) review.value = ''
}
async function remove() {
  if (await run(() => api.delete(Kind.KindEntry, props.id))) emit('deleted')
}
</script>

<template>
  <article class="paper">
    <p v-if="error" role="alert">{{ error }}</p>
    <template v-if="entry && session">
      <div class="row">
        <h2>{{ entry.title }}</h2>
        <div class="actions">
          <RouterLink v-if="isActive" class="button primary" :to="`/session/${entry.id}`">繼續練習</RouterLink>
          <button v-if="!isEditing && !entry.readOnly" type="button" @click="isEditing = true">編輯</button>
        </div>
      </div>
      <p class="facts"><span v-for="f in facts" :key="String(f)" class="tag">{{ f }}</span></p>
      <ProblemList :problems="entry.problems" />
      <p v-if="actionError" role="alert">{{ actionError }}</p>

      <EntryEditor v-if="isEditing" :entry="entry" @close="isEditing = false" />
      <template v-else>
        <section v-if="entry.draw">
          <h3>抽牌結果</h3>
          <small>{{ [entry.draw.deckName, entry.draw.spreadName, reversal].filter(Boolean).join(' · ') }}</small>
          <TarotBoard v-if="entry.draw.slots.length" :draw="entry.draw" :cards="session.cards" :is-busy="isBusy" @reveal="run(() => api.reveal(id, [$event]))" @open="(card, isReversed) => (opened = { card, isReversed })" />
          <ul v-else>
            <li v-for="c in entry.draw.cards" :key="c.slot"><b>{{ c.position }}</b>{{ c.isRevealed ? `${c.name}・${c.isReversed ? '逆位' : '正位'}` : '尚未翻開' }}</li>
          </ul>
        </section>
        <section v-for="[title, text] in texts" :key="title"><h3>{{ title }}</h3><MarkdownText :text="text" /></section>
        <details v-if="entry.steps.length">
          <summary>執行步驟</summary>
          <p v-for="(s, i) in entry.steps" :key="i"><b>{{ s.title }}</b><template v-if="s.seconds !== null">　{{ duration(s.seconds) }}</template><template v-if="s.status">　{{ s.status }}</template><small class="note">{{ s.note }}</small></p>
        </details>

        <form v-if="!isActive && !entry.readOnly" class="review" @submit.prevent="addReview">
          <label class="field"><span>補寫回顧</span><textarea v-model="review" rows="2" placeholder="之後有什麼變化或新的想法？" /></label>
          <button type="submit" :disabled="isBusy || !review.trim()">加入回顧</button>
        </form>
        <div class="actions">
          <button v-if="!isDeleting" type="button" class="plain danger" @click="isDeleting = true">刪除紀錄</button>
          <template v-else>
            <span>會移到 Vault 的 .trash 資料夾。</span>
            <button type="button" class="danger" :disabled="isBusy" @click="remove">確定刪除</button>
            <button type="button" @click="isDeleting = false">取消</button>
          </template>
        </div>
      </template>
    </template>
    <CardDialog v-if="opened" :card="opened.card" :is-reversed="opened.isReversed" @close="opened = undefined" />
  </article>
</template>

<style scoped>
article { min-height: 200px; }
h2 { margin: 0; }
.facts { display: flex; flex-wrap: wrap; gap: 6px; margin: 12px 0 0; }
section, details { margin-top: 20px; }
ul { margin: 8px 0 0; padding: 0; list-style: none; }
li b { display: inline-block; min-width: 6em; }
summary { cursor: pointer; font: bold 18px var(--serif); }
.note { white-space: pre-line; }
.review { display: grid; gap: 10px; justify-items: start; margin: 22px 0 14px; padding-top: 18px; border-top: 1px solid var(--line); }
.review .field { width: 100%; }
</style>
