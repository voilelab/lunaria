<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import AppIcon from './AppIcon.vue'
import { store } from '../store'
import AppLogo from './AppLogo.vue'
import ModalDialog from './ModalDialog.vue'

const groups = [
  { title: '', links: [{ to: '/', icon: 'today', label: '今日' }] },
  { title: '實踐', links: [{ to: '/rituals', icon: 'ritual', label: '儀式' }] },
  { title: '日誌', links: [{ to: '/journal', icon: 'journal', label: '儀式日誌' }, { to: '/stats', icon: 'stats', label: '練習統計' }] },
  { title: '魔法書', links: [{ to: '/decks', icon: 'deck', label: '牌組' }, { to: '/spreads', icon: 'spread', label: '牌陣' }, { to: '/rules', icon: 'rule', label: '選牌規則' }] },
  { title: '', links: [{ to: '/search', icon: 'search', label: '搜尋' }, { to: '/settings', icon: 'settings', label: '設定' }] },
] as const

// 手機底部只放常用的，其他收進「更多」
const links = groups.flatMap((group) => [...group.links])
const isMain = ({ to }: { to: string }) => ['/', '/rituals', '/journal', '/decks'].includes(to)
const tabs = links.filter(isMain)
const others = links.filter((link) => !isMain(link))
const route = useRoute()
const isOther = computed(() => others.some(({ to }) => route.path.startsWith(to)))
const showsMore = ref(false)
const hasUpdate = (to: string) => to === '/settings' && store.packUpdates.length > 0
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
            <AppIcon :name="link.icon" />{{ link.label }}<i v-if="hasUpdate(link.to)" class="dot" role="img" aria-label="有更新" />
          </a>
        </RouterLink>
      </template>
    </nav>
  </header>
  <nav class="bar" aria-label="主選單">
    <RouterLink v-for="link in tabs" :key="link.to" v-slot="{ href, navigate, isActive, isExactActive }" :to="link.to" custom>
      <a :href="href" :aria-current="(link.to === '/' ? isExactActive : isActive) ? 'page' : undefined" @click="navigate"><AppIcon :name="link.icon" />{{ link.label }}</a>
    </RouterLink>
    <button type="button" aria-haspopup="dialog" :class="{ current: isOther }" @click="showsMore = true"><AppIcon class="dots" name="more" />更多<i v-if="hasUpdate('/settings')" class="dot" role="img" aria-label="有更新" /></button>
  </nav>
  <ModalDialog v-if="showsMore" title="更多" @close="showsMore = false">
    <nav class="others" aria-label="更多">
      <RouterLink v-for="link in others" :key="link.to" :to="link.to" @click="showsMore = false"><AppIcon :name="link.icon" />{{ link.label }}<i v-if="hasUpdate(link.to)" class="dot" role="img" aria-label="有更新" /></RouterLink>
    </nav>
  </ModalDialog>
</template>

<style scoped>
.rail {
  position: fixed;
  inset: 0 auto 0 0;
  width: var(--side);
  padding: 30px 18px 30px calc(18px + var(--left));
  overflow: auto;
  background: linear-gradient(#fffcf2ec, #f6eedfdd), url(../assets/sky.webp) left bottom / auto 100%;
  border-right: 1px solid #dacdb7;
}
.logo { padding-bottom: 25px; margin-bottom: 18px; border-bottom: 1px solid var(--line); }
.rail small { font-size: 12px; color: #836133; letter-spacing: .18em; margin: 20px 14px 6px; }
.rail hr { border: 0; border-top: 1px solid var(--line); margin: 24px 0 12px; }
.rail a, .others a { display: flex; align-items: center; gap: 14px; padding: 10px 15px; margin: 2px 0; border-radius: 9px; font-weight: 500; letter-spacing: .07em; }
.rail a:hover, .others a:hover { background: #ede4d3; }
.rail a[aria-current], .others a[aria-current] { color: #fff9e9; background: #1c3455; box-shadow: 0 3px 9px #152e4b17; }
.rail a[aria-current] svg, .others a[aria-current] svg { color: #eac888; }
.dot { width: 9px; height: 9px; margin-left: auto; background: #b5552f; border-radius: 50%; }
.bar { display: none; }
@media (max-width: 1000px) {
  .rail { padding: 22px 12px 22px calc(12px + var(--left)); }
  .logo { font-size: 23px; gap: 6px; }
}
@media (max-width: 700px) {
  .rail { display: none; }
  .bar { position: fixed; z-index: 2; inset: auto 0 0; display: grid; grid-auto-flow: column; grid-auto-columns: 1fr; height: var(--bar); padding-bottom: var(--bottom); background: #fffcf4; border-top: 1px solid #dacdb7; }
  .bar a, .bar button { position: relative; display: grid; justify-items: center; align-content: center; gap: 2px; padding: 0; border: 0; border-radius: 0; background: none; color: #5f6269; font-size: 12px; line-height: 1.4; }
  .bar [aria-current], .bar .current { color: var(--ink); font-weight: bold; }
  .bar [aria-current] svg, .bar .current svg { color: var(--gold); }
  .bar .dot { position: absolute; top: 9px; left: calc(50% + 12px); }
  .dots { stroke-width: 3; }
}
</style>
