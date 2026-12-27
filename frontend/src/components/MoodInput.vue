<script setup lang="ts">
import { useId } from 'vue'

const model = defineModel<string>({ required: true })
const id = useId()
const moods = ['平靜', '喜悅', '期待', '專注', '疲憊', '焦慮', '低落', '煩躁']
</script>

<template>
  <input v-model="model" :list="id" placeholder="選擇或自由填寫" />
  <datalist :id="id"><option v-for="m in moods" :key="m" :value="m" /></datalist>
</template>
