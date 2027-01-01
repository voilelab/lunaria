<script setup lang="ts">
import NavRail from './components/NavRail.vue'
import SyncNotice from './components/SyncNotice.vue'
import { store } from './store'
import WelcomeView from './views/WelcomeView.vue'
</script>

<template>
  <template v-if="store.isReady">
    <WelcomeView v-if="!store.vault?.isOpen" />
    <div v-else class="shell" :class="{ focused: $route.meta.isFocused }">
      <NavRail v-if="!$route.meta.isFocused" />
      <main>
        <SyncNotice v-if="!$route.meta.isFocused && $route.name !== 'settings'" />
        <RouterView />
      </main>
    </div>
  </template>
</template>

<style scoped>
.shell { padding-left: var(--side); }
.focused { padding-left: 0; }
.focused main { max-width: 960px; padding-top: 20px; padding-left: max(20px, var(--left)); padding-bottom: calc(20px + var(--bottom)); }
main { max-width: 1230px; margin: auto; padding: 32px max(clamp(20px, 3vw, 54px), var(--right)) 60px clamp(20px, 3vw, 54px); }
@media (max-width: 700px) { main, .focused main { padding: 20px 16px calc(28px + var(--bar)); } .focused main { padding-bottom: calc(16px + var(--bottom)); } }
</style>
