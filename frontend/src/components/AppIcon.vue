<script setup lang="ts">
const paths = {
  today: 'M20 15A9 9 0 0 1 9 3A9 9 0 1 0 20 15Z M17 3V9 M14 6H20',
  ritual: 'M12 2L18 20L3 9H21L6 20Z',
  journal: 'M3 5H21V21H3Z M7 3V7 M17 3V7 M3 10H21 M8 14H9 M14 14H15 M8 17H9',
  deck: 'M5 3H19V21H5Z M8 6H16V18H8Z M12 9V15 M9 12H15',
  spread: 'M4 5H10V13H4Z M14 5H20V13H14Z M9 15H15V22H9Z',
  settings: 'M12 2L21 7V17L12 22L3 17V7Z M16 12A4 4 0 1 1 8 12A4 4 0 1 1 16 12',
  stats: 'M4 21V11H8V21Z M10 21V4H14V21Z M16 21V14H20V21Z',
  rule: 'M4 6L6 8L9 4 M4 13L6 15L9 11 M4 20L6 22L9 18 M12 6H21 M12 13H21 M12 20H21',
  search: 'M17 10A7 7 0 1 1 3 10A7 7 0 1 1 17 10 M15 15L21 21',
  more: 'M5 12H5.01 M12 12H12.01 M19 12H19.01',
  card: 'M4 7L13 4L17 18L8 21Z M13 6H21V20H15',
}
defineProps<{ name: keyof typeof paths }>()
</script>

<template>
  <svg class="icon" aria-hidden="true" viewBox="0 0 24 24"><path :d="paths[name]" /></svg>
</template>

<style scoped>
.icon {
  width: 20px;
  height: 20px;
  flex: none;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.55;
  stroke-linejoin: round;
  stroke-linecap: round;
}
</style>
