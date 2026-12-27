<template>
  <div class="logo">
    <svg viewBox="0 0 60 60" width="46" fill="none" stroke="currentColor" aria-hidden="true">
      <circle cx="30" cy="30" r="13" /><circle cx="30" cy="30" r="10" />
      <path v-for="i in 24" :key="i" :transform="`rotate(${i * 15} 30 30)`" :d="`M29 16L30 ${i % 2 ? 8 : 2}L31 16Z`" fill="currentColor" />
      <path fill="currentColor" d="M30 21Q31 29 38 30Q31 31 30 39Q29 31 22 30Q29 29 30 21" />
    </svg>
    <span>Lunaria<small>月相塔羅</small></span>
  </div>
</template>

<style scoped>
.logo { display: flex; align-items: center; justify-content: center; gap: 10px; font: bold 29px Georgia, serif; letter-spacing: .025em; }
.logo svg { color: #ae813b; flex: none; }
.logo small { font: 13px var(--serif); letter-spacing: .3em; margin-top: 4px; }
</style>
