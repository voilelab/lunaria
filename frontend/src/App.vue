<script setup lang="ts">
import NavRail from './components/NavRail.vue'
import { store } from './store'
import WelcomeView from './views/WelcomeView.vue'
</script>

<template>
  <template v-if="store.isReady">
    <WelcomeView v-if="!store.vault?.isOpen" />
    <div v-else class="shell" :class="{ focused: $route.meta.isFocused }">
      <NavRail v-if="!$route.meta.isFocused" />
      <main><RouterView /></main>
    </div>
  </template>
</template>

<style scoped>
.shell { padding-left: var(--side); }
.focused { padding-left: 0; }
.focused main { max-width: 960px; padding-top: 20px; }
main { max-width: 1230px; margin: auto; padding: 32px clamp(20px, 3vw, 54px) 60px; }
</style>
