<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { holdSync } from '../sync'

const props = defineProps<{ title: string; closeText?: string; isLocked?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement>()
onMounted(() => dialog.value?.showModal())
holdSync()
const close = () => { if (!props.isLocked) dialog.value?.close() }
</script>

<template>
  <dialog ref="dialog" :aria-label="title" @close="emit('close')" @cancel="isLocked && $event.preventDefault()" @mousedown.self="close">
    <div class="body">
      <div class="row"><h2>{{ title }}</h2><button type="button" :disabled="isLocked" @click="close">{{ closeText ?? '關閉' }}</button></div>
      <slot />
    </div>
  </dialog>
</template>

<style scoped>
dialog { margin: auto; padding: 0; width: min(840px, 95%); max-height: 92dvh; color: inherit; background: #fffcf5; border: 1px solid var(--line); border-radius: 16px; }
dialog::backdrop { background: #13233b77; backdrop-filter: blur(4px); }
.body { padding: 24px; }
h2 { margin: 0; }
.row { margin-bottom: 16px; }
@media (max-width: 700px) { .body { padding: 18px; } }
</style>
