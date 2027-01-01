<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, errorText, StepKind, type RitualEdit, type StepEdit } from '../api'
import ImagePicker from '../components/ImagePicker.vue'
import LeaveGuard from '../components/LeaveGuard.vue'
import MotionView from '../components/MotionView.vue'
import { useAction } from '../lib/form'
import { duration, motions, stepKinds } from '../lib/format'
import { useLoad } from '../store'
import { holdSync } from '../sync'

const props = defineProps<{ id?: string }>()
holdSync()
const route = useRoute()
const router = useRouter()

type EditStep = StepEdit & { key: number }
const form = ref<Omit<RitualEdit, 'steps'>>()
const steps = ref<EditStep[]>([])
const opened = ref<number>()
const previewed = ref<number>()
const saved = ref('')
const loadError = ref('')
const { isBusy, error, run } = useAction()
const snapshot = () => JSON.stringify([form.value, steps.value])
const isDirty = computed(() => !!form.value && snapshot() !== saved.value)
let nextKey = 0

const { data: decks } = useLoad(api.decks)
const { data: rules } = useLoad(api.rules)
const { data: spreads } = useLoad(api.spreads)

// 只載入一次，避免外部變動蓋掉編輯中的內容
async function load() {
  const from = props.id || String(route.query.from ?? '')
  if (from) {
    const r = await api.ritual(from)
    const own = !!props.id
    form.value = { id: own ? r.id : '', version: own ? r.version : '', title: r.title + (own ? '' : ' 副本'), intro: r.intro, deckId: r.deckId, seriesId: r.seriesId, source: r.source }
    steps.value = r.steps.map(({ prompts: _prompts, ...step }, i) => ({ ...step, source: own ? i : -1, key: nextKey++ }))
  } else {
    form.value = { id: '', version: '', title: '', intro: '', deckId: '', seriesId: '', source: '' }
    add()
  }
  saved.value = snapshot()
}
load().catch((e) => { loadError.value = errorText(e) })

function add() {
  steps.value.push({ key: nextKey, source: -1, kind: StepKind.StepText, title: '', lead: '', text: '', promptsText: '', image: '' })
  opened.value = nextKey++
}
function copy(i: number) {
  steps.value.splice(i + 1, 0, { ...steps.value[i], source: -1, key: nextKey++ })
}
function move(i: number, by: number) {
  const [s] = steps.value.splice(i, 1)
  steps.value.splice(i + by, 0, s)
}
function changeKind(s: EditStep) {
  if (isTimed(s) && !s.seconds) s.seconds = 180
  if (s.kind === StepKind.StepBreath) s.action ||= 'breathing'
  if (s.kind === StepKind.StepTarot) s.action ||= 'deal'
}
function changeAction(s: EditStep, action: string) {
  s.action = action
  if (needsDirection(s)) s.direction ||= 'east'
  if (action === 'axis') s.point ||= 'crown'
}
const isTimed = (s: EditStep) => s.kind === StepKind.StepTimer || s.kind === StepKind.StepBreath
const needsDirection = (s: EditStep) => s.action === 'star' || s.action === 'hex'
const directions = { east: '東', south: '南', west: '西', north: '北' }
const points = { crown: '頭頂', neck: '頸後', solar: '太陽神經叢', pelvis: '骨盆中央', feet: '雙腳' }
const hasTarot = computed(() => steps.value.some((s) => s.kind === StepKind.StepTarot))

const flag = (value: unknown) => (typeof value === 'boolean' ? String(value) : '')
const label = (s: EditStep) => stepKinds[s.kind] + (isTimed(s) && s.seconds ? ` · ${duration(s.seconds)}` : '')

async function save() {
  let id = ''
  if (await run(async () => { id = await api.saveRitual({ ...form.value!, steps: steps.value.map(({ key: _key, ...s }) => ({ ...s, seconds: Number(s.seconds) || 0 })) }) })) {
    saved.value = snapshot()
    router.replace(`/rituals/${id}`)
  }
}
</script>

<template>
  <RouterLink class="more" :to="id ? `/rituals/${id}` : '/rituals'">‹　{{ id ? '返回儀式' : '全部儀式' }}</RouterLink>
  <h1>{{ id ? '編輯儀式' : '新增儀式' }}</h1>
  <p v-if="loadError" role="alert">{{ loadError }}</p>
  <form v-if="form" novalidate @submit.prevent="save">
    <section class="paper">
      <label class="field"><span>儀式名稱</span><input v-model="form.title" /></label>
      <label class="field"><span>簡介</span><textarea v-model="form.intro" rows="2" /></label>
      <label v-if="hasTarot" class="field">
        <span>使用牌組</span>
        <select v-model="form.deckId">
          <option value="">開始時選擇</option>
          <option v-if="form.deckId && decks && !decks.some((d) => d.id === form!.deckId)" :value="form.deckId">已不存在（{{ form.deckId }}）</option>
          <option v-for="d in decks" :key="d.id" :value="d.id">{{ d.title }}</option>
        </select>
      </label>
    </section>

    <ol>
      <li v-for="(s, i) in steps" :key="s.key" class="paper">
        <div class="row">
          <button type="button" class="plain name" :aria-expanded="opened === s.key" @click="opened = opened === s.key ? undefined : s.key"><b>{{ i + 1 }}. {{ s.title || '未命名步驟' }}</b><small>{{ label(s) }}</small></button>
          <div class="actions">
            <button type="button" :disabled="!i" :aria-label="`第 ${i + 1} 步往上移`" @click="move(i, -1)">↑</button>
            <button type="button" :disabled="i === steps.length - 1" :aria-label="`第 ${i + 1} 步往下移`" @click="move(i, 1)">↓</button>
          </div>
        </div>
        <div v-if="opened === s.key" class="fields">
          <div class="pair">
            <label class="field"><span>步驟標題</span><input v-model="s.title" /></label>
            <label class="field"><span>種類</span><select v-model="s.kind" @change="changeKind(s)"><option v-for="(text, kind) in stepKinds" :key="kind" :value="kind">{{ text }}</option></select></label>
            <label v-if="isTimed(s)" class="field"><span>時間（秒）</span><input v-model.number="s.seconds" type="number" min="1" max="86400" /></label>
            <template v-if="s.kind === StepKind.StepTarot">
              <label class="field"><span>選牌規則</span><select :value="s.rule_id ?? ''" @change="s.rule_id = ($event.target as HTMLSelectElement).value"><option value="">所有啟用的牌</option><option v-if="s.rule_id && !rules?.some((r) => r.id === s.rule_id)" :value="s.rule_id">{{ s.rule_id }}</option><option v-for="r in rules" :key="r.id" :value="r.id">{{ r.title }}</option></select></label>
              <label class="field"><span>牌陣</span><select :value="s.spread_id ?? ''" @change="s.spread_id = ($event.target as HTMLSelectElement).value"><option value="">開始時選擇</option><option v-if="s.spread_id && !spreads?.some((x) => x.id === s.spread_id)" :value="s.spread_id">{{ s.spread_id }}</option><option v-for="x in spreads" :key="x.id" :value="x.id">{{ x.title }}</option></select></label>
              <label class="field"><span>逆位</span><select :value="flag(s.allow_reversed)" @change="s.allow_reversed = ($event.target as HTMLSelectElement).value === '' ? null : ($event.target as HTMLSelectElement).value === 'true'"><option value="">未指定</option><option value="true">允許逆位</option><option value="false">僅正位</option></select></label>
            </template>
          </div>
          <div class="pair">
            <label class="field"><span>講解動畫</span><select :value="s.action ?? ''" @change="changeAction(s, ($event.target as HTMLSelectElement).value)"><option value="">沒有</option><option v-if="s.action && s.action !== 'off' && !motions[s.action]" :value="s.action">{{ s.action }}</option><option v-if="s.action === 'off'" value="off">關閉</option><option v-for="(text, key) in motions" :key="key" :value="key">{{ text }}</option></select></label>
            <label v-if="needsDirection(s)" class="field"><span>方位</span><select v-model="s.direction"><option v-for="(text, key) in directions" :key="key" :value="key">{{ text }}</option></select></label>
            <label v-if="s.action === 'axis'" class="field"><span>位置</span><select v-model="s.point"><option v-for="(text, key) in points" :key="key" :value="key">{{ text }}</option></select></label>
          </div>
          <div v-if="s.action && s.action !== 'off'">
            <button type="button" class="plain" @click="previewed = previewed === s.key ? undefined : s.key">{{ previewed === s.key ? '收起動畫' : '預覽動畫' }}</button>
            <MotionView v-if="previewed === s.key" :key="`${s.action}-${s.direction}-${s.point}`" :step="{ ...s, prompts: [] }" />
          </div>
          <label class="field"><span>說明</span><textarea v-model="s.text" rows="4" /></label>
          <label class="field"><span>觀想提示</span><textarea v-model="s.promptsText" rows="3" placeholder="1:00 把注意力放回呼吸" /></label>
          <small>一行一則。開頭可寫出現的時間：1:00 是第一分鐘，-0:30 是結束前三十秒，50% 是一半。不寫就一直顯示。</small>
          <ImagePicker v-if="s.kind === StepKind.StepImage || s.image" v-model="s.image" use="ritual" label="圖片" />
          <div class="actions">
            <label v-if="isTimed(s)" class="check"><input v-model="s.limit" type="checkbox" />可以提早繼續</label>
            <label class="check"><input v-model="s.art" type="checkbox" />顯示抽到的牌</label>
            <label class="check"><input type="checkbox" :checked="s.setting === 'relax'" @change="s.setting = ($event.target as HTMLInputElement).checked ? 'relax' : ''" />停留時間依放鬆偏好</label>
          </div>
          <div class="actions"><button type="button" @click="copy(i)">複製步驟</button><button type="button" class="plain danger" :disabled="steps.length === 1" @click="steps.splice(i, 1)">移除步驟</button></div>
        </div>
      </li>
    </ol>
    <footer class="paper">
      <p v-if="error" role="alert">{{ error }}</p>
      <div class="actions"><button type="button" @click="add">加入步驟</button><button type="submit" class="primary" :disabled="isBusy">儲存</button></div>
    </footer>
  </form>
  <LeaveGuard :is-dirty="isDirty" />
</template>

<style scoped>
h1 { margin: 14px 0; }
section, .fields { display: grid; gap: 14px; }
ol { display: grid; gap: 12px; margin: 18px 0; padding: 0; list-style: none; }
li { padding: 12px 18px; }
.name { flex: 1; padding: 4px 0; color: inherit; text-align: left; }
.name b { font: bold 18px var(--serif); }
.fields { margin-top: 12px; padding-top: 16px; border-top: 1px solid var(--line); }
.pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 14px; }
.check { display: flex; align-items: center; gap: 8px; }
footer { position: sticky; bottom: calc(12px + var(--bar)); padding: 12px 18px; }
footer p { margin: 0 0 10px; }
footer .actions { justify-content: space-between; }
</style>
