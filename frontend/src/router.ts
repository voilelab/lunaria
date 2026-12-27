import { createRouter, createWebHashHistory } from 'vue-router'
import DeckView from './views/DeckView.vue'
import DecksView from './views/DecksView.vue'
import JournalView from './views/JournalView.vue'
import PrepareView from './views/PrepareView.vue'
import RitualEditView from './views/RitualEditView.vue'
import RitualView from './views/RitualView.vue'
import RitualsView from './views/RitualsView.vue'
import RulesView from './views/RulesView.vue'
import SearchView from './views/SearchView.vue'
import SessionView from './views/SessionView.vue'
import SettingsView from './views/SettingsView.vue'
import SpreadEditView from './views/SpreadEditView.vue'
import SpreadsView from './views/SpreadsView.vue'
import StatsView from './views/StatsView.vue'
import TodayView from './views/TodayView.vue'

export const router = createRouter({
  history: createWebHashHistory(),
  scrollBehavior: (_to, _from, saved) => saved ?? { top: 0 },
  routes: [
    { path: '/', name: 'today', component: TodayView },
    { path: '/rituals', name: 'rituals', component: RitualsView },
    { path: '/rituals/new', name: 'ritual-new', component: RitualEditView },
    { path: '/rituals/:id/edit', name: 'ritual-edit', component: RitualEditView, props: true },
    { path: '/rituals/:id', name: 'ritual', component: RitualView, props: true },
    { path: '/rituals/:id/start', name: 'prepare', component: PrepareView, props: true },
    { path: '/session/:id', name: 'session', component: SessionView, props: true, meta: { isFocused: true } },
    { path: '/journal/:id?', name: 'journal', component: JournalView, props: true },
    { path: '/decks', name: 'decks', component: DecksView },
    { path: '/decks/:id', name: 'deck', component: DeckView, props: true },
    { path: '/spreads', name: 'spreads', component: SpreadsView },
    { path: '/spreads/new', name: 'spread-new', component: SpreadEditView },
    { path: '/spreads/:id/edit', name: 'spread-edit', component: SpreadEditView, props: true },
    { path: '/rules', name: 'rules', component: RulesView },
    { path: '/stats', name: 'stats', component: StatsView },
    { path: '/search', name: 'search', component: SearchView },
    { path: '/settings', name: 'settings', component: SettingsView },
    { path: '/:rest(.*)', redirect: '/' },
  ],
})
