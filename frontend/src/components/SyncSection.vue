<script setup lang="ts">
import { computed, onMounted, reactive, watch } from 'vue'
import type { SyncChoice } from '../api'
import { cancelSync, disconnect, holdSync, openSync, setAutoSync, startSync, sync } from '../sync'

onMounted(openSync)

const keeps = reactive<Record<string, '' | 'local' | 'cloud'>>({})
watch(() => sync.result, () => { for (const path in keeps) delete keeps[path] })
const choices = computed<SyncChoice[]>(() => (sync.result?.conflicts ?? []).filter((c) => keeps[c.path]).map((c) => ({ ...c, keepLocal: keeps[c.path] === 'local' })))

holdSync(() => choices.value.length > 0) // 選到一半時不更新清單

const syncedAt = computed(() => sync.status?.syncedAt && new Date(sync.status.syncedAt).toLocaleString('zh-TW', { dateStyle: 'medium', timeStyle: 'short' }))
const summary = computed(() => {
  const r = sync.result
  if (!r || r.needsApproval) return ''
  const parts = [[r.uploaded, '上傳'], [r.downloaded, '下載'], [r.deleted.remote, '從雲端刪除'], [r.deleted.local, '移到 .trash']] as const
  const done = parts.filter(([n]) => n).map(([n, text]) => `${text} ${n} 個檔案`).join('、')
  const later = r.postponed ? `${r.postponed} 個檔案在同步途中有變動，再同步一次就會處理。` : ''
  return (done ? `${done}。` : sync.error || sync.message || later || r.conflicts.length || r.problems.length ? '' : '兩邊的內容已經一致。') + later
})
</script>

<template>
  <section class="paper" aria-label="雲端同步">
    <h2>雲端同步</h2>
    <p class="muted">與 Dropbox 的「應用程式」資料夾雙向同步，只能存取 Lunaria 自己的資料夾。檔案沒有另外加密，Dropbox 有能力讀取內容。</p>
    <p v-if="sync.error" role="alert">{{ sync.error }}</p>
    <p v-if="sync.message || summary" class="done" role="status">{{ sync.message }}{{ summary }}</p>

    <div v-if="sync.isBusy" class="actions">
      <progress v-if="sync.status?.total" :value="sync.status.done" :max="sync.status.total" aria-label="同步進度" />
      <span class="muted">{{ sync.status?.total ? `同步中 ${sync.status.done}／${sync.status.total}` : '準備中…' }}</span>
      <button type="button" class="plain" @click="cancelSync">取消</button>
    </div>
    <template v-else>
      <div v-if="sync.result?.needsApproval" class="ask" role="alert">
        <strong>這次同步會刪除較多檔案，還沒有開始</strong>
        <span v-if="sync.result.needsApproval.local">這個瀏覽器的 {{ sync.result.needsApproval.local }} 個檔案會移到 .trash。</span>
        <span v-if="sync.result.needsApproval.remote">Dropbox 上的 {{ sync.result.needsApproval.remote }} 個檔案會刪除，可在 Dropbox 還原。</span>
        <div><button type="button" class="danger" @click="startSync([], sync.result.needsApproval)">確定刪除並同步</button></div>
      </div>
      <div v-if="sync.result?.conflicts.length" class="ask">
        <strong>有 {{ sync.result.conflicts.length }} 個檔案兩邊都改過，請選擇要留哪一份</strong>
        <label v-for="c in sync.result.conflicts" :key="c.path" class="field">
          <span>{{ c.path }}</span>
          <select v-model="keeps[c.path]">
            <option :value="undefined">先不處理</option>
            <option value="local">保留這台的</option>
            <option value="cloud">採用雲端的</option>
          </select>
        </label>
        <small>沒留下的那一份仍可找回：這台的在 .trash，雲端的在 Dropbox 的版本記錄。</small>
        <div><button type="button" :disabled="!choices.length" @click="startSync(choices)">套用選擇並同步</button></div>
      </div>
      <div class="actions">
        <button type="button" @click="startSync()">{{ sync.status?.isConnected ? '立即同步' : '連線到 Dropbox' }}</button>
        <button v-if="sync.status?.isConnected" type="button" class="plain" @click="disconnect">中斷連線</button>
        <span v-if="syncedAt" class="muted">上次同步：{{ syncedAt }}</span>
      </div>
    </template>
    <template v-if="sync.status?.isConnected">
      <label class="check"><input type="checkbox" :checked="sync.isAuto" @change="setAutoSync(($event.target as HTMLInputElement).checked)" />自動同步</label>
      <small>{{ sync.isAuto && !sync.isSignedIn ? '需要重新登入，按「立即同步」後就會繼續。' : '網頁開著時，修改後幾秒內會上傳，每 5 分鐘檢查一次雲端。練習與編輯時暫停。' }}</small>
    </template>
    <div v-if="sync.result?.problems.length" class="ask" role="alert">
      <strong>有檔案無法同步</strong>
      <span v-for="p in sync.result.problems" :key="p.path">{{ p.path }}：{{ p.message }}</span>
    </div>
  </section>
</template>

<style scoped>
h2, p { margin: 0; }
section { display: grid; gap: 14px; }
.done { padding: 10px 14px; background: #e8eef6; border-radius: 9px; font-size: 15px; }
.ask { display: grid; gap: 8px; padding: 12px 14px; background: #fbeee4; border-radius: 10px; font-size: 15px; overflow-wrap: anywhere; }
.check { display: flex; align-items: center; gap: 8px; }
progress { accent-color: var(--ink); }
</style>
