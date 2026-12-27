<script setup lang="ts">
import { Browser } from '@wailsio/runtime'
import { computed } from 'vue'
import { renderMarkdown } from '../lib/markdown'

const props = defineProps<{ text: string }>()
const html = computed(() => renderMarkdown(props.text))

// 外部連結交給系統瀏覽器
function open(event: MouseEvent) {
  const link = (event.target as Element).closest('a')
  if (!link) return
  event.preventDefault()
  void Browser.OpenURL(link.href)
}
</script>

<template>
  <!-- eslint-disable-next-line vue/no-v-html 內容已由 DOMPurify 清理 -->
  <div class="markdown" @click="open" v-html="html" />
</template>

<style scoped>
.markdown { overflow-wrap: anywhere; }
.markdown :deep(> :first-child) { margin-top: 0; }
.markdown :deep(> :last-child) { margin-bottom: 0; }
.markdown :deep(a) { color: #80602e; text-decoration: underline; }
.markdown :deep(td), .markdown :deep(th) { border-bottom: 1px solid var(--line); padding: 5px 12px 5px 0; text-align: left; }
</style>
