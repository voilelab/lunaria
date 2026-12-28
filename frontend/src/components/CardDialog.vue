<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { api, imageUrl, Kind, type Arcanum, type Card } from '../api'
import { useAction } from '../lib/form'
import DeleteButton from './DeleteButton.vue'
import MarkdownText from './MarkdownText.vue'
import ModalDialog from './ModalDialog.vue'
import ProblemList from './ProblemList.vue'

// 沒有傳入 isReversed 時不能視為正位
const props = withDefaults(defineProps<{ card: Card; isReversed?: boolean; isEditable?: boolean }>(), { isReversed: undefined })
const emit = defineEmits<{ close: [] }>()

const sections = computed(() => [
  { title: '正位', text: props.card.upright },
  { title: '逆位', text: props.card.reversed },
  { title: '觀想', text: props.card.contemplation },
  { title: '我的筆記', text: props.card.notes },
].filter((s) => s.text))

const { isBusy, error, run } = useAction()
const isEditing = ref(false)
const arcana = ref<Arcanum[]>([])
const form = reactive({ title: '', cardKey: '', upright: '', reversed: '', contemplation: '', notes: '' })
let original = { ...form }
let version = ''

async function edit() {
  const { title, cardKey, id, upright, reversed, contemplation, notes } = props.card
  // 以自己的 ID 辨識的牌，畫面上視為沒有標準身分
  original = { title, cardKey: cardKey === id ? '' : cardKey, upright, reversed, contemplation, notes }
  version = props.card.version
  Object.assign(form, original)
  arcana.value = await api.arcana()
  isEditing.value = true
}
async function save() {
  const patch = Object.fromEntries(Object.entries(form).filter(([key, value]) => value !== original[key as keyof typeof original]))
  if (!Object.keys(patch).length || await run(() => api.patchCard(props.card.id, version, patch))) isEditing.value = false
}
</script>

<template>
  <ModalDialog :title="isReversed === undefined ? card.title : `${card.title}・${isReversed ? '逆位' : '正位'}`" :is-locked="isEditing" @close="$emit('close')">
    <div class="study">
      <img v-if="card.image" :src="imageUrl(card.image)" :alt="card.title" :style="{ rotate: isReversed ? '180deg' : undefined }" />
      <form v-if="isEditing" @submit.prevent="save">
        <label class="field"><span>牌名</span><input v-model="form.title" required /></label>
        <label class="field">
          <span>標準牌身分</span>
          <select v-model="form.cardKey">
            <option value="">不屬於大阿卡納</option>
            <option v-if="original.cardKey && !arcana.some((a) => a.key === original.cardKey)" :value="original.cardKey">{{ original.cardKey }}</option>
            <option v-for="a in arcana" :key="a.key" :value="a.key">{{ a.name }}</option>
          </select>
        </label>
        <label class="field"><span>正位</span><textarea v-model="form.upright" rows="3" /></label>
        <label class="field"><span>逆位</span><textarea v-model="form.reversed" rows="3" /></label>
        <label class="field"><span>觀想（凝視牌面時顯示）</span><textarea v-model="form.contemplation" rows="3" /></label>
        <label class="field"><span>我的筆記</span><textarea v-model="form.notes" rows="5" /></label>
        <p v-if="error" role="alert">{{ error }}</p>
        <div class="actions"><button type="submit" class="primary" :disabled="isBusy">儲存</button><button type="button" :disabled="isBusy" @click="isEditing = false">取消</button></div>
      </form>
      <div v-else>
        <section v-for="s in sections" :key="s.title" :class="{ current: isReversed !== undefined && s.title === (isReversed ? '逆位' : '正位') }"><h3>{{ s.title }}</h3><MarkdownText :text="s.text" /></section>
        <p v-if="!sections.length" class="muted">還沒有牌義或筆記。</p>
        <ProblemList :problems="card.problems" />
        <div v-if="isEditable && !card.readOnly" class="actions">
          <button type="button" @click="edit">編輯牌義與筆記</button>
          <DeleteButton :id="card.id" :kind="Kind.KindCard" @deleted="emit('close')" />
        </div>
      </div>
    </div>
  </ModalDialog>
</template>

<style scoped>
.study { display: grid; grid-template-columns: 40% 1fr; gap: 24px; align-items: start; }
img { width: 100%; max-height: 68dvh; object-fit: contain; border-radius: 8px; }
section { padding: 10px 14px; margin-bottom: 10px; border-left: 3px solid var(--line); }
form { display: grid; gap: 12px; }
.current { border-color: var(--gold); background: #f7ecd5; }
@media (max-width: 700px) { .study { grid-template-columns: 100%; gap: 16px; } img { max-height: 40dvh; } }
</style>
