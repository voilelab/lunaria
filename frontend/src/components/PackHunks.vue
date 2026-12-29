<script setup lang="ts">
import type { Change } from '../api'

defineProps<{ hunks: Change['hunks']; theirs: string }>()
</script>

<template>
  <div v-for="(h, i) in hunks" :key="i" class="hunk">
    <small v-if="h.heading">{{ h.heading }}</small>
    <div class="sides">
      <div><small>我的</small><pre>{{ h.mine || '（沒有內容）' }}</pre></div>
      <div><small>{{ theirs }}</small><pre>{{ h.theirs || '（沒有內容）' }}</pre></div>
    </div>
  </div>
</template>

<style scoped>
.hunk { margin-top: 6px; }
.sides { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
.sides > div { padding: 10px 13px; background: white; border: 1px solid var(--line); border-radius: 9px; }
pre { margin: 2px 0 0; max-height: 220px; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; font: inherit; }
</style>
