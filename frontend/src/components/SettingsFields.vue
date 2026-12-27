<script setup lang="ts">
import { computed } from 'vue'
import { Overrides, type Choice, type Settings, type Uses } from '../api'

const props = defineProps<{ uses: Uses; rules: Choice[]; spreads: Choice[]; inherited?: Settings; spreadTitle?: string }>()
const model = defineModel<Overrides>({ required: true })

type Key = keyof Overrides
interface Field { key: Key; label: string; options?: Choice[]; isSeconds?: boolean }

const fields = computed<Field[]>(() => {
  const u = props.uses
  const list: (Field | false)[] = [
    u.draw && { key: 'ruleId', label: '選牌規則', options: props.rules },
    u.draw && { key: 'spreadId', label: '牌陣', options: props.spreads },
    u.draw && { key: 'allowReversed', label: '允許逆位' },
    u.relax && { key: 'relaxSeconds', label: '放鬆停留（秒）', isSeconds: true },
    u.observe && { key: 'observeSeconds', label: '觀想時間（秒）', isSeconds: true },
    u.meditate && { key: 'meditateSeconds', label: '冥想時間（秒）', isSeconds: true },
    { key: 'animate', label: '講解動畫' },
    { key: 'details', label: '詳細說明' },
    u.prompts && { key: 'showPrompts', label: '觀想提示' },
    u.prompts && { key: 'promptBell', label: '新提示時響鈴' },
    u.timer && { key: 'bell', label: '計時結束響鈴' },
    u.timer && { key: 'showClock', label: '顯示倒數' },
    u.timer && { key: 'autoAdvance', label: '計時結束自動下一步' },
  ]
  return list.filter((f): f is Field => !!f)
})

function inheritedText(f: Field): string {
  if (!props.inherited) return '不指定'
  if (f.key === 'allowReversed' && props.inherited.reversedByDeck) return '沿用：依牌組'
  const v = props.inherited[f.key]
  if (typeof v === 'boolean') return `沿用：${v ? '開啟' : '關閉'}`
  if (f.options) return `沿用：${f.options.find((o) => o.id === v)?.title ?? (f.key === 'spreadId' ? props.spreadTitle ?? '未指定' : '已不存在')}`
  return v === null || v === undefined ? '沿用：依儀式步驟' : `沿用：${v} 秒`
}

const get = (key: Key) => String(model.value[key] ?? '')
function set(f: Field, event: Event) {
  const input = event.target as HTMLInputElement
  if (f.isSeconds && !input.validity.valid) return
  const raw = input.value
  const value = raw === '' ? null : f.isSeconds ? Number(raw) : f.options ? raw : raw === 'true'
  model.value = new Overrides({ ...model.value, [f.key]: value })
}
</script>

<template>
  <div class="settings">
    <label v-for="f in fields" :key="f.key" class="field">
      <span>{{ f.label }}</span>
      <input v-if="f.isSeconds" type="number" :min="f.key === 'meditateSeconds' ? 1 : 0" max="86400" step="1" :value="get(f.key)" :placeholder="inheritedText(f)" @input="set(f, $event)" />
      <select v-else :value="get(f.key)" @change="set(f, $event)">
        <option value="">{{ inheritedText(f) }}</option>
        <template v-if="f.options">
          <option v-if="get(f.key) && !f.options.some((o) => o.id === get(f.key))" :value="get(f.key)">已不存在（{{ get(f.key) }}）</option>
          <option v-for="o in f.options" :key="o.id" :value="o.id">{{ o.title }}</option>
        </template>
        <template v-else><option value="true">開啟</option><option value="false">關閉</option></template>
      </select>
    </label>
  </div>
  <small v-if="uses.relax || uses.observe">放鬆與觀想填 0 表示手動結束。</small>
</template>

<style scoped>
.settings { display: grid; grid-template-columns: repeat(auto-fit, minmax(210px, 1fr)); gap: 14px; margin: 12px 0; }
</style>
