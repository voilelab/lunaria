<script setup lang="ts">
import { computed } from 'vue'
import type { Count } from '../api'
import { hours } from '../lib/format'

const props = defineProps<{ items: Count[]; empty: string; showsTime?: boolean; limit?: number }>()
const shown = computed(() => props.items.slice(0, props.limit ?? 10))
const peak = computed(() => Math.max(1, ...shown.value.map((i) => i.count)))
const caption = (c: Count) => `${c.count} 次` + (props.showsTime && c.seconds ? ` · ${hours(c.seconds)}` : '')
</script>

<template>
  <p v-if="!shown.length" class="muted">{{ empty }}</p>
  <ul v-else>
    <li v-for="c in shown" :key="c.name" :title="`${c.name}：${caption(c)}`">
      <div><span>{{ c.name }}</span><b>{{ caption(c) }}</b></div>
      <i v-if="c.count" :style="{ width: `${100 * c.count / peak}%` }" /><i v-else class="none" />
    </li>
  </ul>
</template>

<style scoped>
ul { display: grid; gap: 12px; margin: 0; padding: 0; list-style: none; }
div { display: flex; justify-content: space-between; gap: 10px; font-size: 15px; overflow-wrap: anywhere; }
b { font-weight: 500; font-size: 14px; white-space: nowrap; }
i { display: block; height: 8px; margin-top: 5px; background: #2f6a9f; border-radius: 0 4px 4px 0; }
.none { width: 1px; background: var(--line); }
</style>
