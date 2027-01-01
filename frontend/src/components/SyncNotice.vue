<script setup lang="ts">
import { computed, ref } from 'vue'
import { startSync, sync, syncNotice } from '../sync'

const closed = ref('')
const text = computed(() => ({
  '': '',
  login: '登入 Dropbox 後才會繼續自動同步。',
  approve: '這次同步會刪除較多檔案，需要先確認。',
  conflict: `有 ${sync.result?.conflicts.length} 個檔案兩邊都改過，需要選擇留哪一份。`,
  error: `自動同步一直失敗：${sync.error}`,
})[syncNotice.value])
</script>

<template>
  <aside v-if="text && closed !== syncNotice" class="row" aria-label="同步提醒">
    <span>{{ text }}</span>
    <div class="actions">
      <button v-if="syncNotice === 'login'" type="button" @click="startSync()">登入</button>
      <RouterLink v-else class="button" to="/settings">前往設定</RouterLink>
      <button type="button" class="plain" @click="closed = syncNotice">稍後</button>
    </div>
  </aside>
</template>

<style scoped>
aside { margin-bottom: 20px; padding: 10px 14px; background: #fbeee4; border-radius: 10px; font-size: 15px; overflow-wrap: anywhere; }
</style>
