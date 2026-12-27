<script setup lang="ts">
import { ref } from 'vue'
import { errorText, imageUrl } from '../api'
import { uploadImage } from '../lib/form'

const props = defineProps<{ use: 'spread' | 'ritual'; label: string }>()
const model = defineModel<string>({ required: true })
const input = ref<HTMLInputElement>()
const isBusy = ref(false)
const error = ref('')

async function pick() {
  const file = input.value?.files?.[0]
  if (!file) return
  isBusy.value = true
  error.value = ''
  try {
    model.value = await uploadImage(props.use, file)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    isBusy.value = false
    input.value!.value = ''
  }
}
</script>

<template>
  <div class="picker">
    <span>{{ label }}</span>
    <img v-if="model" :src="imageUrl(model)" alt="" />
    <div class="actions">
      <button type="button" :disabled="isBusy" @click="input?.click()">{{ model ? '更換圖片' : '選擇圖片' }}</button>
      <button v-if="model" type="button" class="plain" @click="model = ''">移除圖片</button>
      <input ref="input" type="file" accept="image/png,image/jpeg,image/webp,image/gif" hidden :aria-label="label" @change="pick" />
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
  </div>
</template>

<style scoped>
.picker { display: grid; gap: 6px; justify-items: start; }
.picker > span { font-size: 15px; color: #5f6269; }
img { max-width: 100%; max-height: 140px; border-radius: 8px; }
</style>
