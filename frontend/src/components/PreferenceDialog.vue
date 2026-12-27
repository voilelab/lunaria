<script setup lang="ts">
import { ref, watch } from 'vue'
import { api, Overrides, Scope } from '../api'
import { useAction } from '../lib/form'
import { useLoad } from '../store'
import ModalDialog from './ModalDialog.vue'
import SettingsFields from './SettingsFields.vue'

const props = defineProps<{ scope: Scope; targetId: string; title: string }>()
const emit = defineEmits<{ close: [] }>()

const { data, error: loadError } = useLoad(() => api.preference(props.scope, props.targetId))
const own = ref<Overrides>()
watch(data, (d) => { if (d) own.value ??= new Overrides(d.own) })

const hints: Record<string, string> = {
  [Scope.ScopeGlobal]: '套用到所有儀式。系列、個別儀式與開始前的調整會優先採用。',
  [Scope.ScopeSeries]: '套用到這個系列的儀式，優先於全域偏好。',
  [Scope.ScopeRitual]: '只套用到這個儀式，優先於全域與系列偏好。',
}
const { isBusy, error, run } = useAction()
const save = async () => {
  if (own.value && await run(() => api.savePreference(props.scope, props.targetId, props.title, own.value!))) emit('close')
}
</script>

<template>
  <ModalDialog :title="`${title}・練習偏好`" @close="emit('close')">
    <p v-if="loadError" role="alert">{{ loadError }}</p>
    <form v-if="data && own" @submit.prevent="save">
      <p class="muted">{{ hints[scope] }}</p>
      <SettingsFields v-model="own" :uses="data.uses" :rules="data.rules" :spreads="data.spreads" :inherited="scope === Scope.ScopeRitual ? data.inherited : undefined" />
      <p v-if="error" role="alert">{{ error }}</p>
      <div class="actions"><button type="submit" class="primary" :disabled="isBusy">儲存</button><button type="button" @click="own = new Overrides()">全部清除</button></div>
    </form>
  </ModalDialog>
</template>

<style scoped>
.actions { margin-top: 16px; }
</style>
