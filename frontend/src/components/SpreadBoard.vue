<script setup lang="ts">
import { imageUrl, type Slot } from '../api'
import { guides } from '../lib/guides'

// 牌位示意圖。數字保持正立，不隨牌旋轉。
defineProps<{ slots: Slot[]; ratio: number; cardWidth: number; guide?: string; background?: string; isMini?: boolean }>()
</script>

<template>
  <div class="board" :class="{ mini: isMini }" :style="{ aspectRatio: ratio || 2, backgroundImage: background ? `url('${imageUrl(background)}')` : undefined }">
    <svg v-if="guide && guides[guide]" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true"><path :d="guides[guide]" /></svg>
    <span v-for="slot in slots" :key="slot.order" class="card" :style="{ left: `${slot.x}%`, top: `${slot.y}%`, width: `${cardWidth}%`, rotate: `${slot.rotation}deg` }">
      <b v-if="!isMini" :style="{ rotate: `${-slot.rotation}deg` }">{{ slot.order }}</b>
    </span>
  </div>
</template>

<style scoped>
.board { position: relative; width: 100%; background: #f6eedf center / 100% 100%; border-radius: 9px; }
svg { position: absolute; inset: 0; width: 100%; height: 100%; color: #b48841; opacity: .8; }
path { fill: none; stroke: currentColor; stroke-width: .36; }
.card { position: absolute; translate: -50% -50%; aspect-ratio: .586; display: grid; place-items: center; container-type: inline-size; background: linear-gradient(#142a4f88, #142a4f88), url(../assets/back.webp) center / 100% 100%; border: 1px solid #d4b06f; border-radius: 6%; box-shadow: 0 2px 4px #182c5033; }
.mini .card { background: #182c50; }
b { display: grid; place-items: center; width: clamp(16px, 46cqw, 44px); aspect-ratio: 1; background: #fff6da; color: var(--ink); border: 1px solid #bf964b; border-radius: 50%; font: clamp(12px, 30cqw, 26px) Georgia, serif; }
</style>
