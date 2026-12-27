<script setup lang="ts">
import AppIcon from './AppIcon.vue'
import AppLogo from './AppLogo.vue'

const groups = [
  { title: '', links: [{ to: '/', icon: 'today', label: '今日' }] },
  { title: '實踐', links: [{ to: '/rituals', icon: 'ritual', label: '儀式' }] },
  { title: '日誌', links: [{ to: '/journal', icon: 'journal', label: '儀式日誌' }, { to: '/stats', icon: 'stats', label: '練習統計' }] },
  { title: '魔法書', links: [{ to: '/decks', icon: 'deck', label: '牌組' }, { to: '/spreads', icon: 'spread', label: '牌陣' }, { to: '/rules', icon: 'rule', label: '選牌規則' }] },
  { title: '', links: [{ to: '/search', icon: 'search', label: '搜尋' }, { to: '/settings', icon: 'settings', label: '設定' }] },
] as const
</script>

<template>
  <header class="rail">
    <AppLogo class="logo" />
    <nav aria-label="主選單">
      <template v-for="(group, i) in groups" :key="i">
        <small v-if="group.title">{{ group.title }}</small>
        <hr v-else-if="i" />
        <RouterLink v-for="link in group.links" :key="link.to" v-slot="{ href, navigate, isActive, isExactActive }" :to="link.to" custom>
          <a :href="href" :aria-current="(link.to === '/' ? isExactActive : isActive) ? 'page' : undefined" @click="navigate">
            <AppIcon :name="link.icon" />{{ link.label }}
          </a>
        </RouterLink>
      </template>
    </nav>
  </header>
</template>

<style scoped>
.rail {
  position: fixed;
  inset: 0 auto 0 0;
  width: var(--side);
  padding: 30px 18px;
  overflow: auto;
  background: linear-gradient(#fffcf2ec, #f6eedfdd), url(../assets/sky.webp) left bottom / auto 100%;
  border-right: 1px solid #dacdb7;
}
.logo { padding-bottom: 25px; margin-bottom: 18px; border-bottom: 1px solid var(--line); }
nav small { font-size: 12px; color: #836133; letter-spacing: .18em; margin: 20px 14px 6px; }
nav hr { border: 0; border-top: 1px solid var(--line); margin: 24px 0 12px; }
nav a { display: flex; align-items: center; gap: 14px; padding: 10px 15px; margin: 2px 0; border-radius: 9px; font-weight: 500; letter-spacing: .07em; }
nav a:hover { background: #ede4d3; }
nav a[aria-current] { color: #fff9e9; background: #1c3455; box-shadow: 0 3px 9px #152e4b17; }
nav a[aria-current] svg { color: #eac888; }
@media (max-width: 1000px) {
  .rail { padding: 22px 12px; }
  .logo { font-size: 23px; gap: 6px; }
}
</style>
