<script setup lang="ts">
defineProps<{ problems: readonly { readonly path: string; readonly message: string }[]; showPath?: boolean }>()
</script>

<template>
  <ul v-if="problems.length" class="problems" role="alert">
    <li v-for="(p, i) in problems" :key="i"><strong v-if="showPath">{{ p.path }}</strong>{{ p.message }}</li>
  </ul>
</template>

<style scoped>
.problems { margin: 14px 0; padding: 12px 14px; list-style: none; background: #fbeee4; border: 1px solid #dcb59b; border-radius: 10px; color: #7c3a20; font-size: 15px; overflow-wrap: anywhere; }
strong { display: block; font-size: 14px; }
li + li { margin-top: 8px; }
</style>
