<script setup lang="ts">
import { ref } from 'vue'
import { api, errorText, Kind, type Usage } from '../api'
import { useAction } from '../lib/form'

const props = defineProps<{ kind: Kind; id: string; note?: string }>()
const emit = defineEmits<{ deleted: [] }>()

const usedBy = ref<Usage[]>()
const { isBusy, error, run } = useAction()

async function ask() {
  try {
    usedBy.value = await api.usedBy(props.kind, props.id)
  } catch (e) {
    error.value = errorText(e)
  }
}
async function remove() {
  if (await run(() => api.delete(props.kind, props.id))) emit('deleted')
}
</script>

<template>
  <button v-if="!usedBy" type="button" class="plain danger" :disabled="isBusy" @click="ask">刪除</button>
  <div v-else class="confirm">
    <p>會移到 Vault 的 .trash 資料夾。{{ note }}</p>
    <p v-if="usedBy.length">
      <template v-if="kind === Kind.KindRitual">有 {{ usedBy.length }} 篇日誌來自這個儀式，紀錄會保留。</template>
      <template v-else>仍在使用：{{ usedBy.map((u) => u.title).join('、') }}</template>
    </p>
    <div class="actions"><button type="button" class="danger" :disabled="isBusy" @click="remove">確定刪除</button><button type="button" @click="usedBy = undefined">取消</button></div>
  </div>
  <p v-if="error" role="alert">{{ error }}</p>
</template>

<style scoped>
.confirm { display: grid; gap: 8px; width: 100%; padding: 12px 14px; background: #fbeee4; border-radius: 10px; }
p { margin: 0; }
</style>
