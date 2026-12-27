<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, Kind, type Arcanum, type Rule } from '../api'
import DeleteButton from '../components/DeleteButton.vue'
import ModalDialog from '../components/ModalDialog.vue'
import ProblemList from '../components/ProblemList.vue'
import { useAction } from '../lib/form'
import { useLoad } from '../store'

const { data: rules, error } = useLoad(api.rules)
const { data: arcana } = useLoad(api.arcana)
const nameOf = (key: string) => arcana.value?.find((a) => a.key === key)?.name ?? key

const editing = ref<{ rule?: Rule; title: string; keys: string[] }>()
const { isBusy, error: saveError, run } = useAction()
// 不在大阿卡納清單的身分也列出，才不會在儲存時遺失
const options = computed<Arcanum[]>(() => {
  const known = arcana.value ?? []
  return [...known, ...(editing.value?.rule?.includeKeys ?? []).filter((k) => !known.some((a) => a.key === k)).map((key) => ({ key, name: key }))]
})
function edit(rule?: Rule) {
  saveError.value = ''
  editing.value = { rule, title: rule?.title ?? '', keys: [...(rule?.includeKeys ?? [])] }
}
async function save() {
  const { rule, title, keys } = editing.value!
  // 沒動過的規則保留原本的順序
  const original = rule?.includeKeys ?? []
  const isSame = original.length === keys.length && original.every((k) => keys.includes(k))
  const sorted = isSame ? original : options.value.map((a) => a.key).filter((k) => keys.includes(k))
  if (await run(() => api.saveRule(rule?.id ?? '', rule?.version ?? '', title, sorted))) editing.value = undefined
}
</script>

<template>
  <div class="row head"><h1>選牌規則</h1><button type="button" @click="edit()">新增規則</button></div>
  <p class="muted">規則決定抽牌時能抽到哪些牌，可在儀式步驟或練習偏好中選用。</p>
  <p v-if="error" role="alert">{{ error }}</p>
  <section v-for="r in rules" :key="r.id" class="paper">
    <div class="row"><h2>{{ r.title }}</h2><button v-if="!r.readOnly" type="button" :aria-label="`編輯${r.title}`" @click="edit(r)">編輯</button></div>
    <p>{{ r.includeKeys.map(nameOf).join('、') }}</p>
    <ProblemList :problems="r.problems" />
  </section>

  <ModalDialog v-if="editing" :title="editing.rule ? '編輯規則' : '新增規則'" @close="editing = undefined">
    <form @submit.prevent="save">
      <label class="field"><span>規則名稱</span><input v-model="editing.title" required /></label>
      <fieldset>
        <legend>可用的牌 · {{ editing.keys.length }} 張</legend>
        <label v-for="a in options" :key="a.key"><input v-model="editing.keys" type="checkbox" :value="a.key" />{{ a.name }}</label>
      </fieldset>
      <p v-if="saveError" role="alert">{{ saveError }}</p>
      <div class="actions">
        <button type="submit" class="primary" :disabled="isBusy || !editing.keys.length">儲存</button>
        <DeleteButton v-if="editing.rule" :id="editing.rule.id" :kind="Kind.KindRule" @deleted="editing = undefined" />
      </div>
    </form>
  </ModalDialog>
</template>

<style scoped>
h1, h2, section p { margin: 0; }
section { display: grid; gap: 10px; margin-bottom: 16px; }
form { display: grid; gap: 16px; }
fieldset { display: grid; grid-template-columns: repeat(auto-fill, minmax(120px, 1fr)); gap: 8px; margin: 0; padding: 14px; border: 1px solid var(--line); border-radius: 10px; }
fieldset label { display: flex; align-items: center; gap: 8px; }
</style>
