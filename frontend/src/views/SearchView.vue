<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, Kind, type Hit } from '../api'
import { useLoad } from '../store'

const route = useRoute()
const router = useRouter()
const input = ref(String(route.query.q ?? ''))
const query = ref(input.value)
let timer = 0
watch(input, (text) => {
  clearTimeout(timer)
  timer = window.setTimeout(() => {
    query.value = text
    router.replace({ query: text ? { q: text } : {} }) // 返回時保留搜尋結果
  }, 200)
})
const { data: hits, error } = useLoad(() => api.search(query.value), query)

const { data: decks } = useLoad(api.decks)
const note = (h: Hit) => [decks.value?.find((d) => d.id === h.deckId)?.title, h.snippet].filter(Boolean).join('　·　')

const kinds: [Kind, string, (h: Hit) => string][] = [
  [Kind.KindEntry, '日誌', (h) => `/journal/${h.id}`],
  [Kind.KindRitual, '儀式', (h) => `/rituals/${h.id}`],
  [Kind.KindCard, '卡牌', (h) => `/decks/${h.deckId}?card=${encodeURIComponent(h.id)}`],
  [Kind.KindDeck, '牌組', (h) => `/decks/${h.id}`],
  [Kind.KindSpread, '牌陣', (h) => `/spreads?open=${encodeURIComponent(h.id)}`],
  [Kind.KindRule, '選牌規則', () => '/rules'],
]
const groups = computed(() => kinds.map(([kind, title, to]) => ({ title, items: (hits.value ?? []).filter((h) => h.kind === kind).map((h) => ({ ...h, to: to(h) })) })).filter((g) => g.items.length))
</script>

<template>
  <h1>搜尋</h1>
  <input v-model="input" type="search" aria-label="搜尋日誌、儀式與牌義" placeholder="搜尋日誌、儀式與牌義，用空白分隔多個詞" autofocus />
  <p v-if="error" role="alert">{{ error }}</p>
  <p v-else-if="query.trim() && hits && !hits.length" class="muted">找不到符合的內容。</p>
  <section v-for="g in groups" :key="g.title" class="paper">
    <h2>{{ g.title }}</h2>
    <RouterLink v-for="h in g.items" :key="h.id" :to="h.to"><b>{{ h.title }}</b><span class="muted">{{ note(h) }}</span></RouterLink>
  </section>
  <p v-if="hits?.length === 100" class="muted">只列出前 100 筆，可以多加幾個詞縮小範圍。</p>
</template>

<style scoped>
input { width: 100%; max-width: 620px; }
section { margin-top: 18px; }
h2 { margin: 0 0 6px; }
a { display: grid; padding: 10px 0; border-top: 1px solid var(--line); overflow-wrap: anywhere; }
a:hover b { color: #986629; }
</style>
