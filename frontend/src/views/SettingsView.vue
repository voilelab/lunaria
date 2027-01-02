<script setup lang="ts">
import { Browser } from '@wailsio/runtime'
import { computed, ref } from 'vue'
import { api, isWeb, Scope, webHost } from '../api'
import PackSection from '../components/PackSection.vue'
import PreferenceDialog from '../components/PreferenceDialog.vue'
import SyncSection from '../components/SyncSection.vue'
import ProblemList from '../components/ProblemList.vue'
import { chooseVault, createVault, rescan, store, useBrowserVault, useLoad } from '../store'

const { data: rituals } = useLoad(api.rituals)
// 系列沒有自己的筆記，以所在資料夾作為名稱
const series = computed(() => {
  const map = new Map<string, string>()
  for (const r of rituals.value ?? []) {
    if (r.seriesId && !map.has(r.seriesId)) map.set(r.seriesId, r.path.split('/').slice(1, -1)[0] ?? r.seriesId)
  }
  return [...map].map(([id, title]) => ({ id, title }))
})
const canPickFolder = !isWeb || !!webHost?.canPickFolder
const isFolder = computed(() => !isWeb || !!webHost?.isFolder(store.vault?.path ?? ''))
const download = webHost?.imageDownload
const repo = 'https://github.com/voilelab/lunaria'
const tuning = ref<{ scope: Scope; id: string; title: string }>()
</script>

<template>
  <h1>設定</h1>
  <section v-if="store.vault" class="paper">
    <h2>Vault</h2>
    <p><strong>{{ store.vault.name }}</strong><small v-if="!isWeb">{{ store.vault.path }}</small></p>
    <p v-if="isWeb && isFolder" class="muted">直接讀寫這台電腦上的資料夾。</p>
    <p v-else-if="isWeb" class="muted">資料只存在這個瀏覽器，清除網站資料時會一併刪除。{{ canPickFolder ? '也可以改用電腦上的資料夾。' : '用電腦版的 Chrome 或 Edge 可以改用電腦上的資料夾。' }}</p>
    <p v-if="!isFolder && download?.remaining" role="status">
      <template v-if="download.isBusy">牌圖下載中，還有 {{ download.remaining }} 張。完成後離線也能看。</template>
      <template v-else>還有 {{ download.remaining }} 張牌圖沒有下載成功。<button type="button" @click="webHost?.downloadImages()">重試</button></template>
    </p>
    <p v-if="store.error" role="alert">{{ store.error }}</p>
    <div class="actions">
      <template v-if="canPickFolder">
        <button type="button" :disabled="store.isBusy" @click="chooseVault">開啟其他 Vault</button>
        <button type="button" :disabled="store.isBusy" @click="createVault">建立新的 Vault</button>
      </template>
      <button v-if="isWeb && isFolder" type="button" :disabled="store.isBusy" @click="useBrowserVault">改用瀏覽器內的 Vault</button>
      <button v-if="isFolder" type="button" :disabled="store.isBusy" @click="rescan">重新掃描</button>
    </div>
  </section>
  <SyncSection v-if="store.vault && isWeb && !isFolder" />
  <PackSection v-if="store.vault" :can-import="canPickFolder" />
  <section v-if="store.vault" class="paper">
    <h2>練習偏好</h2>
    <p class="muted">個別儀式的偏好在該儀式的頁面設定。</p>
    <div class="actions">
      <button type="button" @click="tuning = { scope: Scope.ScopeGlobal, id: '', title: '全域' }">全域偏好</button>
      <button v-for="s in series" :key="s.id" type="button" @click="tuning = { scope: Scope.ScopeSeries, id: s.id, title: s.title }">{{ s.title }} 系列</button>
    </div>
    <PreferenceDialog v-if="tuning" :key="tuning.scope + tuning.id" :scope="tuning.scope" :target-id="tuning.id" :title="tuning.title" @close="tuning = undefined" />
  </section>
  <section v-if="store.vault" class="paper">
    <h2>需要處理的筆記</h2>
    <ProblemList :problems="store.vault.problems" show-path />
    <p v-if="!store.vault.problems.length" class="muted">沒有發現問題。</p>
  </section>
  <section class="paper">
    <h2>關於</h2>
    <p>原始碼：<a :href="repo" @click.prevent="Browser.OpenURL(repo)">GitHub</a></p>
  </section>
</template>

<style scoped>
section, .paper { max-width: 720px; margin-bottom: 20px; }
small { overflow-wrap: anywhere; }
.actions { display: flex; flex-wrap: wrap; gap: 10px; }
a { color: #80602e; text-decoration: underline; }
[role='alert'] { color: #91332f; }
</style>
