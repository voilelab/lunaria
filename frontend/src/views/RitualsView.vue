<script setup lang="ts">
import { computed } from 'vue'
import { api, type Ritual } from '../api'
import { useLoad } from '../store'

const { data: rituals, error } = useLoad(api.rituals)

// 依資料夾分組，順序與檔案一致
const groups = computed(() => {
  const map = new Map<string, Ritual[]>()
  for (const r of rituals.value ?? []) {
    const folder = r.path.split('/').slice(0, -1).filter((part) => part !== '儀式').join(' · ') || '其他'
    map.set(folder, [...(map.get(folder) ?? []), r])
  }
  return [...map].sort(([a], [b]) => Number(b === '基本') - Number(a === '基本'))
})
</script>

<template>
  <div class="row head"><h1>儀式</h1><RouterLink class="button" to="/rituals/new">新增儀式</RouterLink></div>
  <p v-if="error" role="alert">{{ error }}</p>
  <p v-else-if="rituals && !rituals.length" class="muted">Vault 裡還沒有儀式。</p>
  <section v-for="[name, list] in groups" :key="name" class="paper">
    <h2>{{ name }}</h2>
    <div class="list">
      <RouterLink v-for="r in list" :key="r.id" :to="`/rituals/${r.id}`">
        <strong>{{ r.title }}</strong>
        <span class="muted">{{ r.steps.length }} 步<template v-if="r.problems.length">　·　需要檢查</template></span>
        <span>{{ r.intro }}</span>
      </RouterLink>
    </div>
  </section>
</template>

<style scoped>
.head { margin-bottom: 22px; }
h1 { margin: 0; }
section { margin-bottom: 20px; }
.list { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr)); gap: 0 26px; }
.list a { display: grid; gap: 2px; padding: 13px 0; border-top: 1px solid var(--line); }
.list a:hover strong { color: #986629; }
strong { font: bold 18px var(--serif); }
</style>
