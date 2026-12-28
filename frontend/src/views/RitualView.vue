<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, imageUrl, Kind, Scope } from '../api'
import DeleteButton from '../components/DeleteButton.vue'
import MarkdownText from '../components/MarkdownText.vue'
import MotionView from '../components/MotionView.vue'
import PreferenceDialog from '../components/PreferenceDialog.vue'
import ProblemList from '../components/ProblemList.vue'
import { promptTime, stepLabel } from '../lib/format'
import { useLoad } from '../store'

const props = defineProps<{ id: string }>()
const { data: ritual, error } = useLoad(() => api.ritual(props.id), () => props.id)
const { data: decks } = useLoad(api.decks)

const isTuning = ref(false)
const previewed = ref<number>()
const hasDraw = computed(() => ritual.value?.steps.some((s) => s.kind === 'tarot') ?? false)
const deck = computed(() => decks.value?.find((d) => d.id === ritual.value?.deckId))
</script>

<template>
  <RouterLink class="more" to="/rituals">‹　全部儀式</RouterLink>
  <p v-if="error" role="alert">{{ error }}</p>
  <template v-if="ritual">
    <div class="row"><h1>{{ ritual.title }}</h1><RouterLink v-if="ritual.steps.length" class="button primary" :to="`/rituals/${id}/start`">開始儀式</RouterLink></div>
    <div class="actions">
      <RouterLink v-if="!ritual.readOnly" class="button" :to="`/rituals/${id}/edit`">編輯</RouterLink>
      <RouterLink class="button" :to="{ path: '/rituals/new', query: { from: id } }">複製</RouterLink>
      <button type="button" @click="isTuning = true">練習偏好</button>
      <DeleteButton v-if="!ritual.readOnly" :id="id" :kind="Kind.KindRitual" @deleted="$router.replace('/rituals')" />
    </div>
    <p v-if="ritual.source" class="muted">{{ ritual.source }}</p>
    <MarkdownText v-if="ritual.intro" :text="ritual.intro" />
    <p v-if="hasDraw && decks">
      使用牌組：
      <RouterLink v-if="deck" class="tag" :to="`/decks/${deck.id}`">{{ deck.title }}</RouterLink>
      <span v-else-if="ritual.deckId" role="alert">找不到綁定的牌組（{{ ritual.deckId }}）</span>
      <span v-else class="tag">開始時選擇</span>
    </p>
    <ProblemList :problems="ritual.problems" />

    <ol class="paper">
      <li v-for="(step, i) in ritual.steps" :key="i">
        <h2>{{ step.title }}</h2>
        <small>{{ stepLabel(step) }}</small>
        <img v-if="step.image" :src="imageUrl(step.image)" alt="" />
        <MarkdownText v-if="step.text" :text="step.text" />
        <button v-if="step.action && step.action !== 'off'" type="button" class="plain preview" @click="previewed = previewed === i ? undefined : i">{{ previewed === i ? '收起動畫' : '看講解動畫' }}</button>
        <MotionView v-if="previewed === i" :step="step" />
        <div v-if="step.prompts.length" class="prompts">
          <h3>觀想提示</h3>
          <p v-for="(p, j) in step.prompts" :key="j"><time>{{ promptTime(p.from, p.value) }}</time>{{ p.text }}</p>
        </div>
      </li>
    </ol>
    <PreferenceDialog v-if="isTuning" :scope="Scope.ScopeRitual" :target-id="id" :title="ritual.title" @close="isTuning = false" />
  </template>
</template>

<style scoped>
h1 { margin: 14px 0 6px; }
ol { counter-reset: step; list-style: none; margin: 22px 0 0; padding-block: 6px; }
li { counter-increment: step; position: relative; padding: 18px 0 18px 48px; }
li + li { border-top: 1px solid var(--line); }
li::before { content: counter(step); position: absolute; left: 0; top: 18px; display: grid; place-items: center; width: 30px; height: 30px; border: 1px solid #e0ba76; border-radius: 50%; background: var(--ink); color: #fff9eb; font: 16px Georgia, serif; }
li img { display: block; max-width: 100%; max-height: 300px; border-radius: 8px; }
li h2 { margin: 0; }
li small { margin-bottom: 8px; }
.preview { padding: 6px 0; font-size: 15px; }
.prompts { margin-top: 14px; padding: 12px 16px; background: #f4ecdb; border-radius: 10px; }
.prompts p { display: flex; gap: 14px; margin: 4px 0; white-space: pre-line; }
.prompts time { min-width: 6em; color: #80602e; font-variant-numeric: tabular-nums; }
[role='alert'] { color: #91332f; }
@media (max-width: 700px) { .row + .actions { margin: 6px 0 16px; } }
</style>
