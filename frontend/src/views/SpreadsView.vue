<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { api, Kind, type Spread } from '../api'
import DeleteButton from '../components/DeleteButton.vue'
import ModalDialog from '../components/ModalDialog.vue'
import ProblemList from '../components/ProblemList.vue'
import SpreadBoard from '../components/SpreadBoard.vue'
import { useLoad } from '../store'

const { data: spreads, error } = useLoad(api.spreads)
const selected = ref<Spread>()
const wanted = useRoute().query.open // 由搜尋結果直接開啟
const stop = watch(spreads, (list) => {
  if (!list) return
  selected.value = list.find((s) => s.id === wanted)
  stop()
})
</script>

<template>
  <div class="row head"><h1>牌陣</h1><RouterLink class="button" to="/spreads/new">新增牌陣</RouterLink></div>
  <p v-if="error" role="alert">{{ error }}</p>
  <p v-else-if="spreads && !spreads.length" class="muted">Vault 裡還沒有牌陣。</p>
  <div class="list">
    <button v-for="s in spreads" :key="s.id" type="button" class="paper" @click="selected = s">
      <span class="preview"><SpreadBoard :style="{ width: `min(100%, ${150 * (s.aspectRatio || 2)}px)` }" :slots="s.slots" :ratio="s.aspectRatio" :card-width="s.cardWidthPct" :guide="s.guide" :background="s.background" is-mini /></span>
      <strong>{{ s.title }}</strong><small>{{ s.slots.length }} 個牌位</small>
    </button>
  </div>
  <ModalDialog v-if="selected" :title="selected.title" @close="selected = undefined">
    <div class="large"><SpreadBoard :slots="selected.slots" :ratio="selected.aspectRatio" :card-width="selected.cardWidthPct" :guide="selected.guide" :background="selected.background" /></div>
    <ol><li v-for="s in selected.slots" :key="s.order"><b>{{ s.order }}</b>{{ s.name }}</li></ol>
    <ProblemList :problems="selected.problems" />
    <div class="actions tools">
      <RouterLink v-if="!selected.readOnly" class="button" :to="`/spreads/${selected.id}/edit`">編輯</RouterLink>
      <RouterLink class="button" :to="{ path: '/spreads/new', query: { from: selected.id } }">複製</RouterLink>
      <DeleteButton v-if="!selected.readOnly" :id="selected.id" :kind="Kind.KindSpread" note="已完成的日誌會保留牌位。" @deleted="selected = undefined" />
    </div>
  </ModalDialog>
</template>

<style scoped>
.head { margin-bottom: 22px; }
h1 { margin: 0; }
.tools { margin-top: 18px; }
.list { display: grid; grid-template-columns: repeat(auto-fill, minmax(230px, 1fr)); gap: 16px; }
.list button { text-align: left; padding: 16px; }
.preview { display: grid; place-items: center; height: 150px; overflow: hidden; margin-bottom: 12px; background: #f6eedf; border-radius: 9px; }
strong { font: bold 18px var(--serif); }
.large { width: min(100%, 70vh); margin: auto; }
ol { display: flex; flex-wrap: wrap; gap: 10px 18px; margin: 18px 0 0; padding: 0; list-style: none; }
li { display: flex; align-items: center; gap: 6px; }
b { display: grid; place-items: center; width: 24px; height: 24px; border: 1px solid #bf964b; border-radius: 50%; background: #fff6da; font: 16px Georgia, serif; }
</style>
