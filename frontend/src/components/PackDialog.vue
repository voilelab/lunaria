<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { Action, api, errorText, imageUrl, Kind, packImageUrl, type Change, type PackPreview, type Skipped } from '../api'
import ModalDialog from './ModalDialog.vue'
import PackItems from './PackItems.vue'
import ProblemList from './ProblemList.vue'

const props = defineProps<{ preview: PackPreview }>()
const emit = defineEmits<{ applied: [skipped: Skipped[]]; dismissed: []; retry: []; choose: []; close: [] }>()

const kindNames: Record<string, string> = { [Kind.KindRitual]: '儀式', [Kind.KindRule]: '選牌規則', [Kind.KindSpread]: '牌陣', [Kind.KindDeck]: '牌組', [Kind.KindCard]: '卡牌', image: '圖片' }
const key = (c: Change) => c.kind + '/' + c.id
const isImage = (c: Change) => (c.kind as string) === 'image' // 不是筆記，所以不在 Kind 裡
const taken = reactive(new Set<string>()) // 採用新版或還原的項目
const canceled = reactive(new Set<string>()) // 使用者取消的新增、更新與移除
const isBusy = ref(false)
const error = ref('')

const plan = computed(() => props.preview.plan)
const pick = (...actions: Action[]) => plan.value?.changes.filter((c) => actions.includes(c.action)) ?? []
const conflicts = computed(() => pick(Action.ActionConflict))
const groups = computed(() => [
  { title: '會更新', note: '取消勾選就保留現在的版本', items: pick(Action.ActionUpdate) },
  { title: '新增', note: '', items: pick(Action.ActionAdd) },
  { title: '移除', note: '來源已移除，會移到 .trash。取消勾選就留下', items: pick(Action.ActionRemove) },
  { title: '不再追蹤', note: '來源已移除', items: pick(Action.ActionDetach) },
  { title: '無法處理', note: '', items: pick(Action.ActionBlocked) },
  { title: '由其他內容包管理', note: '不會動到。勾選後改用這裡的版本，內容不同時原檔移到 .trash', items: pick(Action.ActionOwned) },
  // 更新時內容相同的項目不必列出
  { title: '已經在 Vault 裡', note: '內容相同，檔案不動，之後可跟著更新', items: plan.value?.isInstalled ? [] : pick(Action.ActionSame) },
  { title: '不會動到', note: '', items: pick(Action.ActionKeep, Action.ActionDeleted) },
].filter((g) => g.items.length))

const heading = computed(() => {
  if (!plan.value) return `無法匯入「${props.preview.title}」`
  return `${plan.value.isInstalled ? '更新' : '匯入'}「${props.preview.title}」`
})
const version = computed(() => {
  const now = plan.value?.pack.version, old = plan.value?.oldVersion
  if (old && now && old !== now) return `版本 ${old} → ${now}`
  return now ? `版本 ${now}` : ''
})

function choose(c: Change, isTaken: boolean) {
  if (isTaken) taken.add(key(c))
  else taken.delete(key(c))
}

/** 加上受牽連而一併取消的項目。與 cancel.go 的規則一致。 */
const allCanceled = computed(() => {
  const out = new Set(canceled)
  for (let size = -1; size !== out.size;) {
    size = out.size
    for (const c of plan.value?.changes ?? []) {
      const links = (c.links ?? []).map((ref) => out.has(ref.kind + '/' + ref.id))
      if (c.action === Action.ActionAdd && links.length && links.every(Boolean)) out.add(key(c))
      if (c.action === Action.ActionRemove && links.some(Boolean)) out.add(key(c))
    }
  }
  return out
})

/** 取消時記下這一項；勾回時連同讓它被取消的項目一起勾回。 */
function toggle(c: Change, isOn: boolean) {
  if (!isOn) return void canceled.add(key(c))
  const off = new Set(allCanceled.value)
  const pending = [c]
  for (let next = pending.pop(); next; next = pending.pop()) {
    if (!off.delete(key(next))) continue // 看過了
    canceled.delete(key(next))
    for (const ref of next.links ?? []) {
      const linked = plan.value?.changes.find((other) => other.kind === ref.kind && other.id === ref.id)
      if (linked) pending.push(linked)
    }
  }
}

const refs = (isPicked: (c: Change) => boolean) => plan.value?.changes.filter(isPicked).map(({ kind, id }) => ({ kind, id })) ?? []

async function run(action: () => PromiseLike<void>) {
  if (isBusy.value || !plan.value) return
  isBusy.value = true
  error.value = ''
  try {
    await action()
  } catch (e) {
    error.value = errorText(e)
  } finally {
    isBusy.value = false
  }
}

const apply = () => run(async () => emit('applied', await api.applyPack(refs((c) => taken.has(key(c))), refs((c) => canceled.has(key(c))))))
const dismiss = () => run(async () => {
  await api.dismissPack()
  emit('dismissed')
})
</script>

<template>
  <ModalDialog :title="heading" close-text="取消" :is-locked="isBusy" @close="emit('close')">
    <template v-if="!plan">
      <p>修正來源後再試一次。Vault 沒有任何變動。</p>
      <ProblemList :problems="preview.problems" show-path />
      <div class="actions foot">
        <button type="button" @click="emit('choose')">選擇其他資料夾</button>
        <button type="button" class="primary" @click="emit('retry')">重新檢查</button>
      </div>
    </template>
    <template v-else>
      <p class="muted source">{{ [version, preview.source].filter(Boolean).join(' · ') }}</p>

      <section v-if="conflicts.length" aria-label="需要你決定">
        <h3>需要你決定<small>內容不同，預設保留你的版本</small></h3>
        <div v-for="c in conflicts" :key="key(c)" class="conflict" role="group" :aria-label="c.title">
          <strong>{{ c.title }}<small>{{ kindNames[c.kind] }}</small></strong>
          <div v-for="(h, i) in c.hunks" :key="i" class="hunk">
            <small v-if="h.heading">{{ h.heading }}</small>
            <div class="sides">
              <div><small>我的</small><pre>{{ h.mine || '（沒有內容）' }}</pre></div>
              <div><small>新版</small><pre>{{ h.theirs || '（沒有內容）' }}</pre></div>
            </div>
          </div>
          <div v-if="isImage(c)" class="sides">
            <div><small>我的</small><img :src="imageUrl(c.path)" :alt="`我的${c.title}`" /></div>
            <div><small>新版</small><img :src="packImageUrl(c.id)" :alt="`新版${c.title}`" /></div>
          </div>
          <div class="actions">
            <label><input type="radio" :name="key(c)" :checked="!taken.has(key(c))" @change="choose(c, false)" />保留我的</label>
            <label><input type="radio" :name="key(c)" :checked="taken.has(key(c))" @change="choose(c, true)" />採用新版</label>
            <span class="muted">{{ taken.has(key(c)) ? '我的版本會移到 .trash' : '來源下次再改時才會再問' }}</span>
          </div>
        </div>
      </section>

      <section v-for="g in groups" :key="g.title" :aria-label="g.title">
        <h3>{{ g.title }}<small>{{ g.note }}</small></h3>
        <PackItems :items="g.items" :kind-names="kindNames" :taken="taken" :canceled="allCanceled" @choose="choose" @toggle="toggle" />
      </section>

      <p v-if="plan.missing?.length" class="warn">Vault 缺少{{ plan.missing.map((m) => `「${m.title || m.id}」`).join('、') }}。仍可匯入，但用到的儀式可能無法開始。</p>
      <p v-if="plan.noImages?.length" class="warn">找不到圖片：{{ plan.noImages.join('、') }}。仍可匯入，但不會顯示這些圖。</p>
      <p v-if="plan.ignored?.length" class="muted">不支援而略過：{{ plan.ignored.join('、') }}</p>
      <p v-if="error" role="alert">{{ error }}</p>
      <div class="actions foot">
        <span class="muted">套用前不會寫入任何檔案。</span>
        <button v-if="plan.isInstalled && plan.hasChanges" type="button" class="plain" :disabled="isBusy" @click="dismiss">略過這一版</button>
        <button type="button" class="primary" :disabled="isBusy" @click="apply">{{ plan.isInstalled ? '套用更新' : '匯入' }}</button>
      </div>
    </template>
  </ModalDialog>
</template>

<style scoped>
section { margin-top: 20px; }
h3 { margin: 0 0 6px; }
h3 small, strong small { display: inline; margin-left: 10px; font-family: system-ui, sans-serif; font-weight: normal; letter-spacing: 0; color: #5f6269; }
.source { margin: 0; overflow-wrap: anywhere; }
.conflict { display: grid; gap: 10px; padding: 9px 0; border-top: 1px solid var(--line); }
.sides { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
.sides > div { padding: 10px 13px; background: white; border: 1px solid var(--line); border-radius: 9px; }
img { display: block; max-width: 100%; max-height: 220px; margin-top: 4px; }
pre { margin: 2px 0 0; max-height: 220px; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; font: inherit; }
label { display: inline-flex; align-items: center; gap: 8px; cursor: pointer; }
.conflict label { padding: 8px 14px; border: 1px solid var(--line); border-radius: 9px; }
input { padding: 0; accent-color: var(--ink); }
.warn { padding: 12px 14px; background: #fbeee4; border-radius: 10px; color: #7c3a20; font-size: 15px; }
.foot { justify-content: flex-end; margin-top: 20px; }
.foot .muted { flex: 1; }
@media (max-width: 700px) { .foot { flex-wrap: wrap; } .foot .muted { flex-basis: 100%; } }
</style>
