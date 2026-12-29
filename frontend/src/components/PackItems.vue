<script setup lang="ts">
import { computed } from 'vue'
import { Action, type Change } from '../api'
import PackHunks from './PackHunks.vue'

const props = defineProps<{ items: Change[]; kindNames: Record<string, string>; taken: Set<string>; canceled: Set<string> }>()
const emit = defineEmits<{ choose: [change: Change, isTaken: boolean]; toggle: [change: Change, isOn: boolean] }>()

const verbs: Partial<Record<Action, string>> = { [Action.ActionAdd]: '新增', [Action.ActionUpdate]: '更新', [Action.ActionMerge]: '合併', [Action.ActionRemove]: '移除' }
const foldAbove = 8 // 整副牌太長，同種類超過這個數量就收合
const key = (c: Change) => c.kind + '/' + c.id
const groups = computed(() => {
  const kinds = [...new Set(props.items.map((c) => c.kind))].map((kind) => {
    const items = props.items.filter((c) => c.kind === kind)
    return { name: props.kindNames[kind] ?? kind, items, isFolded: items.length > foldAbove, restorable: items.filter((c) => c.action === Action.ActionDeleted), ownable: items.filter((c) => c.action === Action.ActionOwned), optional: items.filter((c) => verbs[c.action]) }
  })
  return kinds.sort((a, b) => Number(a.isFolded) - Number(b.isFolded))
})
const isAll = (items: Change[]) => items.every((c) => props.taken.has(key(c)))
const isOn = (items: Change[]) => items.every((c) => !props.canceled.has(key(c)))
const checked = (e: Event) => (e.target as HTMLInputElement).checked
</script>

<template>
  <component :is="g.isFolded ? 'details' : 'div'" v-for="g in groups" :key="g.name">
    <summary v-if="g.isFolded">{{ g.name }} {{ g.items.length }} 個</summary>
    <label v-if="g.isFolded && g.restorable.length" class="all"><input type="checkbox" :checked="isAll(g.restorable)" @change="g.restorable.forEach((c) => emit('choose', c, checked($event)))" />加入全部{{ g.name }}</label>
    <label v-if="g.isFolded && g.optional.length" class="all"><input type="checkbox" :checked="isOn(g.optional)" @change="g.optional.forEach((c) => emit('toggle', c, checked($event)))" />全部{{ g.name }}</label>
    <label v-if="g.isFolded && g.ownable.length" class="all"><input type="checkbox" :checked="isAll(g.ownable)" @change="g.ownable.forEach((c) => emit('choose', c, checked($event)))" />全部{{ g.name }}改由這包管理</label>
    <ul>
      <li v-for="c in g.items" :key="key(c)">
        <strong>{{ c.title }}<small>{{ g.name }}</small></strong>
        <span v-if="c.action === Action.ActionKeep" class="muted">保留你的版本</span>
        <label v-else-if="verbs[c.action]"><input type="checkbox" :checked="!canceled.has(key(c))" @change="emit('toggle', c, checked($event))" />{{ verbs[c.action] }}</label>
        <label v-else-if="c.action === Action.ActionDeleted"><input type="checkbox" :checked="taken.has(key(c))" @change="emit('choose', c, checked($event))" />{{ c.reason ? `${c.reason}，仍要加入` : '不在 Vault 裡，加進來' }}</label>
        <span v-else-if="c.action === Action.ActionOwned" class="owned"><span class="muted">{{ c.reason }}</span><label><input type="checkbox" :checked="taken.has(key(c))" @change="emit('choose', c, checked($event))" />改由這包管理</label></span>
        <span v-else-if="c.reason" class="muted">{{ c.reason }}</span>
        <details v-if="c.action === Action.ActionMerge" class="hunks">
          <summary>看會改變的段落</summary>
          <PackHunks :hunks="c.hunks" theirs="合併後" />
        </details>
      </li>
    </ul>
  </component>
</template>

<style scoped>
ul { margin: 0; padding: 0; list-style: none; }
li, summary { padding: 9px 0; border-top: 1px solid var(--line); }
li { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 4px 14px; }
li > strong { overflow-wrap: anywhere; }
summary { cursor: pointer; }
details ul { padding-left: 16px; }
small { display: inline; margin-left: 10px; font-family: system-ui, sans-serif; font-weight: normal; letter-spacing: 0; color: #5f6269; }
label { display: inline-flex; align-items: center; gap: 8px; cursor: pointer; }
.owned { display: flex; flex-wrap: wrap; gap: 4px 18px; }
.hunks { flex-basis: 100%; }
.hunks summary { padding: 0; border: 0; color: #80602e; font-size: 15px; }
.all { padding: 0 0 9px 16px; }
input { padding: 0; accent-color: var(--ink); }
</style>
