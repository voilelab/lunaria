import { computed, onUnmounted, reactive, ref, shallowRef } from 'vue'
import { api, emptyPatch, errorText, Kind, type EntryPatch, type Progress, type Session, type StepStatus } from '../api'
import { scheduleChime } from '../lib/sound'
import { refresh } from '../store'
import { promptStart } from './prompts'

interface StepState {
  title: string
  ms: number
  note: string
  status: StepStatus
}

const DONE = '完成' as StepStatus
const ENDED_EARLY = '提前結束' as StepStatus
const SAVE_INTERVAL = 15_000
const AWAY = 300_000 // 沒有計時的步驟，間隔過長視為電腦睡眠，不計入時間

/** 執行中的練習。進度隨時寫回日誌，離開後可以接續。 */
export function usePractice(id: string) {
  const session = shallowRef<Session>()
  const steps = reactive<StepState[]>([])
  const index = ref(0)
  const isRunning = ref(false)
  const error = ref('')
  const saveError = ref('')
  const isBusy = ref(false)
  let hasPaused = false
  let since = 0
  let lastSave = Date.now()
  let isClosed = false
  let chimes: (() => void)[] = []

  const step = computed(() => session.value?.steps[index.value])
  const current = computed(() => steps[index.value])
  const total = computed(() => step.value?.seconds ?? 0)
  const isTimeUp = computed(() => total.value > 0 && current.value.ms >= total.value * 1000)
  const isLast = computed(() => index.value === steps.length - 1)
  const draw = computed(() => session.value?.entry?.draw ?? null)
  // 後面的步驟要看牌時，必須先全部翻開
  const blockedBy = computed(() => {
    if (step.value?.kind !== 'tarot') return ''
    if (!draw.value) return '請先抽牌'
    const needsCards = session.value!.steps.slice(index.value).some((s) => s.art)
    return needsCards && draw.value.cards.some((c) => !c.isRevealed) ? '翻開所有的牌後繼續' : ''
  })

  function accrue() {
    if (!isRunning.value) return
    const now = Date.now()
    const gap = Math.max(0, now - since) // 時鐘往回調時不扣時間
    if (total.value || gap < AWAY) current.value.ms += gap
    since = now
    if (isTimeUp.value) {
      current.value.ms = total.value * 1000
      isRunning.value = false
    }
  }

  function silence() {
    chimes.forEach((stop) => stop())
    chimes = []
  }

  function run() {
    if (isTimeUp.value || !step.value) return
    since = Date.now()
    isRunning.value = true
    silence()
    const settings = session.value!.settings
    const elapsed = current.value.ms
    if (settings.bell && total.value) chimes.push(scheduleChime(total.value * 1000 - elapsed))
    if (settings.promptBell) {
      for (const p of step.value.prompts ?? []) {
        const start = promptStart(p, total.value)
        if (start && start * 1000 > elapsed) chimes.push(scheduleChime(start * 1000 - elapsed, 480))
      }
    }
  }

  function hold() {
    accrue()
    isRunning.value = false
    silence()
  }

  function pause() {
    hold()
    hasPaused = true
    void save()
  }

  const progress = (): Progress => ({
    currentStep: index.value + 1,
    isPaused: hasPaused,
    steps: steps.map((s) => ({ title: s.title, seconds: s.ms > 0 ? Math.round(s.ms / 1000) : null, status: s.status, note: s.note })),
  })

  // 依序寫入，等待中的只保留最新一次
  let writing: Promise<void> | undefined
  let isPending = false
  function save(): Promise<void> {
    if (isClosed) return Promise.resolve()
    isPending = true
    writing ??= (async () => {
      while (isPending && !isClosed) {
        isPending = false
        lastSave = Date.now()
        try {
          await api.saveProgress(id, progress())
          saveError.value = ''
        } catch (e) {
          saveError.value = errorText(e)
        }
      }
      writing = undefined
    })()
    return writing
  }

  function go(next: number) {
    hold()
    index.value = next
    run()
    void save()
  }

  function forward() {
    if (blockedBy.value) return false
    accrue()
    current.value.status = total.value && !step.value!.limit && !isTimeUp.value ? ENDED_EARLY : DONE
    if (isLast.value) {
      hold()
      void save()
      return true
    }
    go(index.value + 1)
    return false
  }

  const back = () => { if (index.value) go(index.value - 1) }

  async function act(action: () => PromiseLike<Session>) {
    if (isBusy.value) return
    isBusy.value = true
    error.value = ''
    try {
      session.value = await action()
    } catch (e) {
      error.value = errorText(e)
    } finally {
      isBusy.value = false
    }
  }

  const drawCards = () => act(() => api.draw(id))
  const reveal = (slots: number[]) => act(() => api.reveal(id, slots))

  /** 結束並保存。失敗時丟出錯誤，練習仍可繼續。 */
  async function finish(isEarly: boolean, patch: Partial<EntryPatch>) {
    hold()
    await writing
    await api.finish(id, { progress: progress(), isEarly, patch: { ...emptyPatch, ...patch } })
    isClosed = true
    refresh()
  }

  async function discard() {
    hold()
    await writing
    await api.delete(Kind.KindEntry, id)
    isClosed = true
    refresh()
  }

  async function load() {
    try {
      const s = await api.session(id)
      if (isClosed) return
      steps.push(...s.entry!.steps.map((r) => ({ title: r.title, ms: (r.seconds ?? 0) * 1000, note: r.note, status: r.status })))
      hasPaused = s.entry!.isPaused
      index.value = Math.min(Math.max(s.entry!.currentStep - 1, 0), Math.max(steps.length - 1, 0))
      session.value = s
      if (s.entry!.status !== 'in_progress') {
        isClosed = true
        return
      }
      // 接續計時步驟時先暫停，等使用者準備好
      if (!s.blocked && (!total.value || current.value.ms === 0)) run()
    } catch (e) {
      error.value = errorText(e)
    }
  }

  const timer = setInterval(() => {
    if (!isRunning.value) return
    accrue()
    if (isTimeUp.value) {
      void save()
      if (session.value!.settings.autoAdvance && !isLast.value) forward()
    } else if (Date.now() - lastSave > SAVE_INTERVAL) void save()
  }, 100)

  onUnmounted(() => {
    clearInterval(timer)
    if (!session.value) isClosed = true
    hold()
    void save().then(refresh)
  })
  void load()

  return { session, steps, index, step, current, total, isRunning, isTimeUp, isLast, draw, blockedBy, error, saveError, isBusy, run, hold, pause, forward, back, save, drawCards, reveal, finish, discard }
}
