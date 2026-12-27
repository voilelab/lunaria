<script setup lang="ts">
import AppLogo from '../components/AppLogo.vue'
import { isWeb, webHost } from '../api'
import { authorizeVault, chooseVault, createVault, store, useBrowserVault } from '../store'

const blocked = webHost?.blockedFolder
const canPickFolder = !isWeb || !!webHost?.canPickFolder
</script>

<template>
  <main class="welcome">
    <section class="paper">
      <AppLogo />
      <p>選一個資料夾保存儀式、牌組與日誌。內容都是一般的 Markdown 檔案，也能用 Obsidian 開啟。</p>
      <p v-if="blocked">瀏覽器需要你再次允許，才能讀寫「{{ blocked }}」。</p>
      <p v-if="store.error || (!blocked && store.vault?.error)" role="alert">{{ store.error || store.vault?.error }}</p>
      <button v-if="blocked" type="button" class="primary" :disabled="store.isBusy" @click="authorizeVault">允許存取「{{ blocked }}」</button>
      <button v-if="isWeb" type="button" :disabled="store.isBusy" @click="useBrowserVault">使用瀏覽器內的 Vault</button>
      <template v-if="canPickFolder">
        <button type="button" :class="{ primary: !blocked }" :disabled="store.isBusy" @click="createVault">建立新的 Vault</button>
        <button type="button" :disabled="store.isBusy" @click="chooseVault">開啟既有的 Vault</button>
      </template>
      <small aria-live="polite">{{ store.isBusy ? '處理中…' : '新的 Vault 內含儀式、牌組與兩篇範例日誌。' }}</small>
    </section>
  </main>
</template>

<style scoped>
.welcome { min-height: 100vh; display: grid; place-items: center; padding: 24px; }
section { display: grid; gap: 14px; width: min(460px, 100%); padding: 36px; text-align: center; }
p { margin: 0; }
[role='alert'] { color: #91332f; overflow-wrap: anywhere; }
</style>
