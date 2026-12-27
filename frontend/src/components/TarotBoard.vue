<script setup lang="ts">
import { computed } from 'vue'
import { imageUrl, type Card, type Draw } from '../api'
import back from '../assets/back.webp'
import { guides } from '../lib/guides'

// 牌陣上的抽牌結果。未翻開的牌只知道牌位。
const props = defineProps<{ draw: Draw; cards: (Card | null)[]; isBusy?: boolean }>()
const emit = defineEmits<{ reveal: [slot: number]; open: [card: Card, isReversed: boolean] }>()

const items = computed(() => props.draw.slots.map((slot) => {
  const i = props.draw.cards.findIndex((c) => c.slot === slot.order)
  const drawn = props.draw.cards[i]
  return { slot, drawn, card: props.cards[i] ?? null }
}))

function press({ slot, drawn, card }: (typeof items.value)[number]) {
  if (!drawn?.isRevealed) emit('reveal', slot.order)
  else if (card) emit('open', card, drawn.isReversed)
}
const face = (d: { name: string; isReversed: boolean }) => `${d.name}・${d.isReversed ? '逆位' : '正位'}`
</script>

<template>
  <div class="tarot">
    <div class="board" :style="{ aspectRatio: draw.spreadRatio || 2, backgroundImage: draw.background ? `url('${imageUrl(draw.background)}')` : undefined }">
      <svg v-if="guides[draw.guide]" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true"><path :d="guides[draw.guide]" /></svg>
      <button
        v-for="item in items" :key="item.slot.order" type="button" class="card" :disabled="isBusy"
        :aria-label="`${item.slot.name}，${item.drawn?.isRevealed ? face(item.drawn) : '點選翻開'}`"
        :style="{ left: `${item.slot.x}%`, top: `${item.slot.y}%`, width: `${draw.cardWidthPct || 12}%` }"
        @click="press(item)"
      >
        <Transition name="flip" mode="out-in">
          <img v-if="item.drawn?.isRevealed && item.card?.image" :src="imageUrl(item.card.image)" alt="" :style="{ rotate: `${item.slot.rotation + (item.drawn.isReversed ? 180 : 0)}deg` }" />
          <span v-else-if="item.drawn?.isRevealed" class="missing">{{ item.drawn.name }}</span>
          <img v-else :src="back" alt="" :style="{ rotate: `${item.slot.rotation}deg` }" />
        </Transition>
      </button>
    </div>
    <ol>
      <li v-for="item in items" :key="item.slot.order"><b>{{ item.slot.order }}</b>{{ item.slot.name }}<strong v-if="item.drawn?.isRevealed">{{ face(item.drawn) }}</strong></li>
    </ol>
  </div>
</template>

<style scoped>
.board { position: relative; width: min(100%, 72vh, 780px); margin: 20px auto; background: center / 100% 100%; }
svg { position: absolute; inset: 0; width: 100%; height: 100%; color: #b48841; opacity: .8; pointer-events: none; }
path { fill: none; stroke: currentColor; stroke-width: .36; }
.card { position: absolute; translate: -50% -50%; aspect-ratio: .586; padding: 0; border: 0; background: none; }
.card:hover img { filter: brightness(1.06); }
img { display: block; width: 100%; height: 100%; border-radius: 5%; box-shadow: 0 8px 16px #21253238; }
.missing { display: grid; place-items: center; height: 100%; padding: 6px; background: #fffaf0; border: 1px solid var(--line); border-radius: 6px; font-size: 14px; }
ol { display: flex; flex-wrap: wrap; justify-content: center; gap: 8px 18px; margin: 14px 0 0; padding: 0; list-style: none; }
li { display: flex; align-items: center; gap: 6px; }
b { display: grid; place-items: center; width: 24px; height: 24px; border: 1px solid #e0ba76; border-radius: 50%; background: var(--ink); color: #fff9eb; font: 15px Georgia, serif; }
.flip-enter-active, .flip-leave-active { transition: scale .16s ease-in-out; }
.flip-enter-from, .flip-leave-to { scale: 0 1; }
</style>
