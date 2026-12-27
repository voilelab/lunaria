<script setup lang="ts">
import { ref } from 'vue'
import { api, type Deck } from '../api'
import { useAction } from '../lib/form'
import ModalDialog from './ModalDialog.vue'

// 新增、修改或複製牌組。
const props = defineProps<{ deck?: Deck; isCopy?: boolean }>()
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const name = ref(props.deck ? props.deck.title + (props.isCopy ? ' 副本' : '') : '')
const description = ref(props.deck?.description ?? '')
const reversed = ref(String(props.deck?.allowReversed ?? ''))
const { isBusy, error, run } = useAction()

async function save() {
  let id = ''
  const done = await run(async () => {
    id = props.deck && props.isCopy ? await api.copyDeck(props.deck.id, name.value) : await api.saveDeck(props.deck?.id ?? '', props.deck?.version ?? '', name.value, description.value, reversed.value === '' ? null : reversed.value === 'true', [])
  })
  if (done) emit('saved', id)
}
</script>

<template>
  <ModalDialog :title="isCopy ? '複製牌組' : deck ? '編輯牌組' : '新增牌組'" @close="emit('close')">
    <form @submit.prevent="save">
      <label class="field"><span>牌組名稱</span><input v-model="name" required /></label>
      <label v-if="!isCopy" class="field"><span>說明</span><textarea v-model="description" rows="4" /></label>
      <label v-if="!isCopy" class="field">
        <span>逆位預設</span>
        <select v-model="reversed"><option value="">未指定</option><option value="true">允許逆位</option><option value="false">僅正位</option></select>
        <small>儀式與偏好都沒指定時採用。未指定時允許逆位。</small>
      </label>
      <p v-if="isCopy" class="muted">牌圖、牌義與筆記都會複製，之後修改不影響原本的牌組。</p>
      <p v-if="error" role="alert">{{ error }}</p>
      <button type="submit" class="primary" :disabled="isBusy">{{ isBusy ? '處理中…' : isCopy ? '複製' : '儲存' }}</button>
    </form>
  </ModalDialog>
</template>

<style scoped>
form { display: grid; gap: 14px; justify-items: start; }
.field { width: 100%; }
p { margin: 0; }
</style>
