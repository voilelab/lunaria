<script setup lang="ts">
import { ref } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import ModalDialog from './ModalDialog.vue'

// 有未儲存的修改時，離開頁面前先確認。
const props = defineProps<{ isDirty: boolean }>()
const answer = ref<(leave: boolean) => void>()

onBeforeRouteLeave(() => !props.isDirty || new Promise<boolean>((resolve) => {
  answer.value = (leave) => {
    answer.value = undefined
    resolve(leave)
  }
}))
</script>

<template>
  <ModalDialog v-if="answer" title="還有未儲存的修改" close-text="繼續編輯" @close="answer?.(false)">
    <p>離開後，這些修改不會保留。</p>
    <button type="button" class="danger" @click="answer(true)">放棄修改</button>
  </ModalDialog>
</template>
