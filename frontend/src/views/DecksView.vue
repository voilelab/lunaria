<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, imageUrl } from '../api'
import DeckDialog from '../components/DeckDialog.vue'
import MarkdownText from '../components/MarkdownText.vue'
import { useLoad } from '../store'

const { data: decks, error } = useLoad(api.decks)
const router = useRouter()
const isAdding = ref(false)
</script>

<template>
  <div class="row head"><h1>牌組</h1><button type="button" @click="isAdding = true">新增牌組</button></div>
  <p v-if="error" role="alert">{{ error }}</p>
  <p v-else-if="decks && !decks.length" class="muted">Vault 裡還沒有牌組。</p>
  <section v-for="d in decks" :key="d.id" class="paper">
    <RouterLink :to="`/decks/${d.id}`" tabindex="-1" aria-hidden="true"><img v-if="d.cover" :src="imageUrl(d.cover)" alt="" /></RouterLink>
    <div>
      <h2><RouterLink :to="`/decks/${d.id}`">{{ d.title }}</RouterLink></h2>
      <small>{{ d.enabledCount }} / {{ d.cardCount }} 張啟用</small>
      <MarkdownText v-if="d.description" :text="d.description" />
      <RouterLink class="button" :to="`/decks/${d.id}`">瀏覽牌張</RouterLink>
    </div>
  </section>
  <DeckDialog v-if="isAdding" @close="isAdding = false" @saved="router.push(`/decks/${$event}`)" />
</template>

<style scoped>
.head { margin-bottom: 22px; }
h1 { margin: 0; }
section { display: flex; gap: 24px; margin-bottom: 20px; }
section > div { display: grid; gap: 10px; justify-items: start; align-content: start; }
h2 { margin: 0; }
img { display: block; width: 110px; border-radius: 6px; box-shadow: 0 5px 12px #21253230; }
@media (max-width: 700px) { section { gap: 16px; } img { width: 84px; } }
</style>
