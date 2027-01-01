<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, imageUrl, Kind, type Card } from '../api'
import CardDialog from '../components/CardDialog.vue'
import DeckDialog from '../components/DeckDialog.vue'
import DeleteButton from '../components/DeleteButton.vue'
import ProblemList from '../components/ProblemList.vue'
import { useAction } from '../lib/form'
import { useLoad } from '../store'
import { holdSync } from '../sync'

const props = defineProps<{ id: string }>()
const { data: cards, error } = useLoad(() => api.cards(props.id), () => props.id)
const { data: decks } = useLoad(api.decks)
const deck = computed(() => decks.value?.find((d) => d.id === props.id))

const { data: details } = useLoad(() => api.deck(props.id), () => props.id)

const router = useRouter()
const query = ref('')
const selectedId = ref(String(useRoute().query.card ?? '')) // 由搜尋結果直接開啟
const selected = computed(() => cards.value?.find((c) => c.id === selectedId.value))
const dialog = ref<'edit' | 'copy'>()
const { isBusy, error: actionError, run } = useAction()

// 勾選啟用範圍
const enabled = ref<Set<string>>()
holdSync(() => !!enabled.value)
const pressed = (c: Card) => (enabled.value ? enabled.value.has(c.id) : c.isEnabled)
function press(c: Card) {
  if (!enabled.value) selectedId.value = c.id
  else if (!enabled.value.delete(c.id)) enabled.value.add(c.id)
}
function pickAll(on: boolean) {
  for (const c of shown.value) enabled.value![on ? 'add' : 'delete'](c.id)
}
async function saveEnabled() {
  const d = details.value!
  if (await run(() => api.saveDeck(d.id, d.version, d.title, d.description, d.allowReversed, [...enabled.value!]))) enabled.value = undefined
}
const addCards = () => run(() => api.addCards(props.id))
function saved(id: string) {
  dialog.value = undefined
  if (id !== props.id) router.push(`/decks/${id}`)
}

const shown = computed(() => {
  const text = query.value.trim().toLowerCase()
  return cards.value?.filter((c) => c.title.toLowerCase().includes(text)) ?? []
})
</script>

<template>
  <RouterLink class="more" to="/decks">‹　全部牌組</RouterLink>
  <div class="row head">
    <h1>{{ deck?.title }}</h1>
    <input v-model="query" type="search" aria-label="搜尋牌名" placeholder="搜尋牌名" />
  </div>
  <div v-if="details" class="actions tools">
    <template v-if="enabled">
      <span>已選 {{ enabled.size }} 張</span>
      <button type="button" @click="pickAll(true)">全選</button>
      <button type="button" @click="pickAll(false)">全不選</button>
      <button type="button" class="primary" :disabled="isBusy || !enabled.size" @click="saveEnabled">儲存</button>
      <button type="button" :disabled="isBusy" @click="enabled = undefined">取消</button>
    </template>
    <template v-else>
      <template v-if="!details.readOnly">
        <button type="button" @click="dialog = 'edit'">編輯資料</button>
        <button type="button" :disabled="isBusy" @click="addCards">加入牌圖</button>
        <button v-if="cards?.length" type="button" @click="enabled = new Set(cards.filter((c) => c.isEnabled).map((c) => c.id))">設定啟用範圍</button>
      </template>
      <button type="button" @click="dialog = 'copy'">複製牌組</button>
      <DeleteButton v-if="!details.readOnly" :id="id" :kind="Kind.KindDeck" note="牌圖會留在原處，舊日誌仍可顯示。" @deleted="router.replace('/decks')" />
    </template>
  </div>
  <p v-if="actionError" role="alert">{{ actionError }}</p>
  <ProblemList v-if="details" :problems="details.problems" />
  <p v-if="error" role="alert">{{ error }}</p>
  <p v-else-if="cards && !shown.length" class="muted">{{ cards.length ? '沒有符合的牌。' : '還沒有牌。按「加入牌圖」選擇圖片，檔名會成為牌名。' }}</p>
  <div class="cards">
    <button v-for="c in shown" :key="c.id" type="button" :class="{ off: !pressed(c) }" :aria-pressed="enabled ? pressed(c) : undefined" @click="press(c)">
      <img v-if="c.image" :src="imageUrl(c.image)" alt="" loading="lazy" />
      <span>{{ c.title }}<small v-if="!pressed(c)">停用</small></span>
    </button>
  </div>
  <CardDialog v-if="selected" :card="selected" is-editable @close="selectedId = ''" />
  <DeckDialog v-if="dialog && details" :deck="details" :is-copy="dialog === 'copy'" @close="dialog = undefined" @saved="saved" />
</template>

<style scoped>
.head { margin: 14px 0; }
.tools { margin-bottom: 20px; }
.cards [aria-pressed='true'] { outline: 2px solid var(--gold); }
h1 { margin: 0; }
.cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(128px, 1fr)); gap: 12px; }
.cards button { display: grid; justify-items: center; align-content: start; gap: 8px; padding: 10px; background: #fffdf6ed; }
img { width: 100%; aspect-ratio: .586; object-fit: contain; border-radius: 5px; }
.off { opacity: .5; }
[role='alert'] { color: #91332f; }
@media (max-width: 700px) { .cards { grid-template-columns: repeat(auto-fill, minmax(96px, 1fr)); } }
</style>
