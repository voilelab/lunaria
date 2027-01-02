<script setup lang="ts">
import { ref } from 'vue'
import { api, errorText, type PackPreview, type PackSummary, type Skipped } from '../api'
import { checkUpdates, refresh, rescan, store, useLoad } from '../store'
import PackDialog from './PackDialog.vue'
import PackSourceDialog from './PackSourceDialog.vue'

defineProps<{ canPickFolder: boolean }>()

const { data: packs, error: loadError } = useLoad(api.packs)
const preview = ref<PackPreview>()
const target = ref<Pick<PackSummary, 'id' | 'title' | 'source' | 'isUrl'>>() // 正在選來源的內容包，id 為空表示匯入新的
const isBusy = ref(false)
const error = ref('')
const message = ref('')
const latest = ref('') // 剛確認為最新的內容包
const skipped = ref<Skipped[]>([])

async function open(load: () => PromiseLike<PackPreview | null>) {
  if (isBusy.value) return
  isBusy.value = true
  error.value = message.value = latest.value = ''
  skipped.value = []
  try {
    const next = await load()
    if (!next) return // 取消選擇
    target.value = undefined
    if (next.plan && !next.plan.hasChanges) {
      await api.applyPack([]) // 沒有要確認的變更，只更新紀錄
      latest.value = next.plan.pack.id
      await rescan()
    } else {
      preview.value = next
    }
  } catch (e) {
    preview.value = undefined
    error.value = errorText(e)
  } finally {
    isBusy.value = false
  }
}

function chooseSource(pack?: PackSummary) {
  error.value = ''
  preview.value = undefined
  target.value = pack ?? { id: '', title: '', source: '', isUrl: false }
}

/** 已是最新時仍可查看內容，用來還原刪除過的項目。 */
async function inspect(pack: PackSummary) {
  try {
    preview.value = await api.checkPack(pack.id) ?? undefined
  } catch (e) {
    error.value = errorText(e)
  }
}

async function applied(result: Skipped[]) {
  const plan = preview.value?.plan
  preview.value = undefined
  latest.value = ''
  skipped.value = result
  if (plan) message.value = plan.isInstalled ? `已更新「${plan.pack.title}」。` : `已匯入「${plan.pack.title}」。`
  await rescan()
}

async function dismissed() {
  const title = preview.value?.title
  preview.value = undefined
  message.value = `已略過「${title}」這一版，來源再有變動時才會提示。`
  await checkUpdates()
}

async function setPaused(pack: PackSummary, isPaused: boolean) {
  if (isBusy.value) return
  isBusy.value = true
  error.value = message.value = latest.value = ''
  skipped.value = []
  try {
    await api.setPackPaused(pack.id, isPaused)
    refresh()
    await checkUpdates()
  } catch (e) {
    error.value = errorText(e)
  } finally {
    isBusy.value = false
  }
}
</script>

<template>
  <section class="paper" aria-label="內容包">
    <div class="row">
      <h2>內容包</h2>
      <button type="button" :disabled="isBusy" @click="chooseSource()">匯入內容包</button>
    </div>
    <p v-if="!target && (error || loadError)" role="alert">{{ error || loadError }}</p>
    <p v-if="message" class="done" role="status">{{ message }}</p>
    <div v-if="skipped.length" class="skipped" role="alert">
      <strong>有檔案沒有套用，再檢查一次就能處理</strong>
      <span v-for="s in skipped" :key="s.path">{{ s.title }}：{{ s.reason }}</span>
    </div>
    <p v-if="packs && packs.every((p) => p.isBuiltin)" class="muted">從壓縮檔、網址或資料夾匯入儀式、牌組、選牌規則與牌陣，之後可以更新。</p>
    <article v-for="p in packs" :key="p.id" :aria-label="p.title">
      <div class="row">
        <div class="name"><strong>{{ p.title }}</strong><small>{{ p.isBuiltin ? '隨 Lunaria 提供的儀式、牌組、牌陣與選牌規則，App 更新後可在這裡取得新內容。' : p.source || '沒有可以檢查的來源。已匯入的內容照常使用，選擇新版的來源就能更新。' }}</small></div>
        <span v-if="p.isPaused" class="tag">已停止追蹤</span>
        <span v-else-if="store.packUpdates.includes(p.id)" class="tag new">有更新</span>
        <span v-if="p.version" class="tag">版本 {{ p.version }}</span>
      </div>
      <p v-if="p.missing.length" class="missing">缺少{{ p.missing.map((m) => `「${m.title || m.id}」`).join('、') }}，用到的儀式可能無法開始。</p>
      <p v-if="latest === p.id" class="muted" role="status">{{ p.isBuiltin || p.isUrl || !p.source ? '已是最新。' : '已是最新。來源若是 git repo，先 pull 再檢查。' }}</p>
      <div v-if="p.isPaused" class="actions">
        <button type="button" :disabled="isBusy" @click="setPaused(p, false)">重新追蹤</button>
        <span class="muted">檔案仍在 Vault 裡，不再檢查更新。</span>
      </div>
      <div v-else class="actions">
        <button v-if="p.source || p.isBuiltin" type="button" :disabled="isBusy" @click="open(() => api.checkPack(p.id))">{{ store.packUpdates.includes(p.id) ? '查看更新' : '檢查更新' }}</button>
        <button v-if="!p.isBuiltin" type="button" :class="{ plain: p.source }" :disabled="isBusy" @click="chooseSource(p)">{{ p.source ? '更換來源' : '選擇來源' }}</button>
        <button v-if="latest === p.id && (p.source || p.isBuiltin)" type="button" class="plain" @click="inspect(p)">查看內容</button>
        <button type="button" class="plain" :disabled="isBusy" @click="setPaused(p, true)">停止追蹤</button>
      </div>
    </article>
    <PackSourceDialog v-if="target" :title="target.id ? `「${target.title}」的來源` : '匯入內容包'" :address="target.isUrl ? target.source : ''" :can-pick-folder="canPickFolder" :is-busy="isBusy" :error="error"
      @archive="open(() => api.choosePackArchive(target!.id))" @folder="open(() => api.choosePack(target!.id))" @fetch="(address) => open(() => api.fetchPack(address, target!.id))" @close="target = undefined; error = ''" />
    <PackDialog v-if="preview" :key="preview.source + !!preview.plan" :preview="preview" @applied="applied" @dismissed="dismissed" @retry="open(api.retryPack)" @choose="chooseSource()" @close="preview = undefined" />
  </section>
</template>

<style scoped>
h2, p { margin: 0; }
section { display: grid; gap: 14px; }
article { display: grid; gap: 10px; padding-top: 14px; border-top: 1px solid var(--line); }
.name { flex: 1; min-width: 0; }
small { overflow-wrap: anywhere; }
.done { padding: 10px 14px; background: #e8eef6; border-radius: 9px; font-size: 15px; }
.new { color: white; background: #b5552f; }
.missing { color: #7c3a20; font-size: 15px; }
.skipped { display: grid; gap: 4px; padding: 12px 14px; background: #fbeee4; border-radius: 10px; font-size: 15px; }
</style>
