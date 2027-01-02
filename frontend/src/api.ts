import * as Service from '../bindings/github.com/voilelab/lunaria/internal/desktop/service'
import type { Choice, DeckSummary, EntrySummary, FinishRequest, ManualEntry, MotionSource, PackPreview, PackSummary, PreferenceEdit, Preparation, Session, StartRequest, State, SyncReport, SyncRequest, SyncStatus } from '../bindings/github.com/voilelab/lunaria/internal/desktop/models'
import { Action, type Change, type Plan, type Skipped } from '../bindings/github.com/voilelab/lunaria/internal/pack/models'
import type { Choice as SyncChoice, Conflict, Deletes, Result as SyncResult } from '../bindings/github.com/voilelab/lunaria/internal/cloudsync/models'
import type { Count, Settings, Stats, Uses } from '../bindings/github.com/voilelab/lunaria/internal/practice/models'
import { Kind, Overrides, Scope, StepKind } from '../bindings/github.com/voilelab/lunaria/lunavault/models'
import type { Arcanum, Card, CardPatch, Deck, Draw, DrawnCard, Entry, EntryPatch, Hit, Progress, Prompt, Ref, Ritual, RitualEdit, Rule, Slot, Spread, SpreadEdit, Step, StepEdit, StepStatus, Usage } from '../bindings/github.com/voilelab/lunaria/lunavault/models'

export { Action, Kind, Overrides, Scope, StepKind }
export type { Arcanum, Card, CardPatch, Change, Choice, Conflict, Count, Deck, DeckSummary, Deletes, Draw, DrawnCard, Entry, EntryPatch, EntrySummary, FinishRequest, Hit, ManualEntry, MotionSource, PackPreview, PackSummary, Plan, PreferenceEdit, Preparation, Progress, Prompt, Ref, Ritual, RitualEdit, Rule, Session, Settings, Skipped, Slot, Spread, SpreadEdit, StartRequest, State, Stats, Step, StepEdit, StepStatus, SyncChoice, SyncReport, SyncRequest, SyncResult, SyncStatus, Usage, Uses }

// Go 的指標在產生的型別中可能為 null，實際上成功時一定有值
const all = <T>(list: (T | null)[]) => list.filter((item): item is T => item !== null)
const one = <T>(item: T | null) => {
  if (item === null) throw new Error('找不到物件')
  return item
}

/** 網頁版：資料存在瀏覽器，不能選資料夾。 */
export const isWeb = import.meta.env.MODE === 'web'

/** 雲端登入。token 只放在記憶體，重新開啟網頁後要再登入。 */
export interface Cloud {
  session: () => { account: string; token: string } | undefined
  login: () => Promise<void> // 離開目前的頁面
  returned: () => { error: string } | undefined // 剛從登入頁回來時有值，只回傳一次
  logout: () => Promise<void>
}

/** 瀏覽器才有的功能，由 web/start 設定，桌面版沒有。 */
export interface WebHost {
  canPickFolder: boolean
  blockedFolder: string // 啟動時還沒有授權的資料夾名稱
  isFolder: (path: string) => boolean
  imageUrl: (path: string) => string
  onVault: (path: string) => void
  onPreview: () => void
  useBrowserVault: () => void // 讓下一次選資料夾直接採用瀏覽器內的 Vault
  authorize: () => Promise<void> // 重新授權，並讓下一次選資料夾採用同一個
  cloud: Cloud
}
export let webHost: WebHost | undefined
export const setWebHost = (host: WebHost) => { webHost = host }

const opened = async (state: PromiseLike<State>) => {
  const s = await state
  webHost?.onVault(s.path)
  return s
}
const previewed = async (preview: PromiseLike<PackPreview | null>) => {
  const p = await preview
  webHost?.onPreview()
  return p
}

export const emptyPatch: EntryPatch = { weather: null, moodBefore: null, moodAfter: null, intention: null, execution: null, feeling: null, review: null }

const emptyCardPatch: CardPatch = { title: null, cardKey: null, isEnabled: null, upright: null, reversed: null, contemplation: null, notes: null }

export const api = {
  state: () => opened(Service.State()),
  chooseVault: () => opened(Service.ChooseVault()),
  createVault: () => opened(Service.CreateVault()),
  rescan: () => opened(Service.Rescan()),
  entries: () => Service.Entries(),
  entry: (id: string) => Service.Entry(id).then(one),
  decks: () => Service.Decks(),
  cards: (deckId: string) => Service.Cards(deckId).then(all),
  spreads: () => Service.Spreads().then(all),
  rituals: () => Service.Rituals().then(all),
  ritual: (id: string) => Service.Ritual(id).then(one),
  prepare: (ritualId: string, once: Overrides, deckId: string) => Service.Prepare(ritualId, once, deckId).then(one),
  start: (request: StartRequest) => Service.Start(request).then(one),
  session: (entryId: string) => Service.Session(entryId).then(one),
  draw: (entryId: string) => Service.Draw(entryId).then(one),
  reveal: (entryId: string, slots: number[]) => Service.Reveal(entryId, slots).then(one),
  saveProgress: (entryId: string, progress: Progress) => Service.SaveProgress(entryId, progress),
  finish: (entryId: string, request: FinishRequest) => Service.Finish(entryId, request),
  patchEntry: (entryId: string, version: string, patch: Partial<EntryPatch>) => Service.PatchEntry(entryId, version, { ...emptyPatch, ...patch }),
  appendReview: (entryId: string, text: string) => Service.AppendReview(entryId, text),
  motion: (id: string) => Service.Motion(id),

  arcana: () => Service.Arcana(),
  patchCard: (id: string, version: string, patch: Partial<CardPatch>) => Service.PatchCard(id, version, { ...emptyCardPatch, ...patch }),
  deck: (id: string) => Service.Deck(id).then(one),
  saveDeck: (id: string, version: string, title: string, description: string, allowReversed: boolean | null, enabled: string[]) => Service.SaveDeck(id, version, title, description, allowReversed, enabled),
  copyDeck: (id: string, title: string) => Service.CopyDeck(id, title),
  addCards: (deckId: string) => Service.AddCards(deckId),
  saveImage: (use: 'spread' | 'ritual', name: string, base64: string) => Service.SaveImage(use, name, base64),
  saveSpread: (spread: SpreadEdit) => Service.SaveSpread(spread),
  rules: () => Service.Rules().then(all),
  saveRule: (id: string, version: string, title: string, keys: string[]) => Service.SaveRule(id, version, title, keys),
  saveRitual: (ritual: RitualEdit) => Service.SaveRitual(ritual),
  usedBy: (kind: Kind, id: string) => Service.UsedBy({ kind, id }),
  delete: (kind: Kind, id: string) => Service.Delete({ kind, id }),
  preference: (scope: Scope, targetId: string) => Service.Preference(scope, targetId).then(one),
  savePreference: (scope: Scope, targetId: string, title: string, own: Overrides) => Service.SavePreference(scope, targetId, title, own),
  addEntry: (entry: ManualEntry) => Service.AddEntry(entry),
  search: (query: string) => Service.Search(query),
  stats: (from: string, to: string) => Service.Stats(from, to),

  packs: () => Service.Packs(),
  choosePack: (id: string) => previewed(Service.ChoosePack(id)),
  choosePackArchive: (id: string) => previewed(Service.ChoosePackArchive(id)),
  fetchPack: (address: string, id: string) => previewed(Service.FetchPack(address, id)),
  checkPack: (id: string) => previewed(Service.CheckPack(id)),
  retryPack: () => previewed(Service.RetryPack()),
  applyPack: (take: Ref[], cancel: Ref[] = []) => Service.ApplyPack(take, cancel),
  packUpdates: () => Service.PackUpdates(),
  dismissPack: () => Service.DismissPack(),
  setPackPaused: (id: string, isPaused: boolean) => Service.SetPackPaused(id, isPaused),

  sync: (request: SyncRequest) => Service.Sync(request),
  syncStatus: () => Service.SyncStatus(),
  cancelSync: () => Service.CancelSync(),
  forgetSync: () => Service.ForgetSync(),
}

/** 後端錯誤轉成可顯示的文字。 */
export function errorText(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}

/** 內容包預覽中來源圖片的網址。 */
export const packImageUrl = (path: string) => imageUrl('.pack/' + path)

/** Vault 內圖片的網址。 */
export function imageUrl(path: string): string {
  return webHost?.imageUrl(path) ?? '/vault/' + path.split('/').map(encodeURIComponent).join('/')
}
