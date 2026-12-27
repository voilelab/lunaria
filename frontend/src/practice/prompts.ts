import type { Prompt, Step } from '../api'

/** 提示在步驟中出現的秒數，不適用時為 null。規則與 lunavault.Prompt.At 相同。 */
export function promptStart(p: Prompt, total: number): number | null {
  switch (p.from) {
    case 'always': return 0
    case 'start': return total <= 0 || p.value < total ? p.value : null
    case 'end': return total > 0 && p.value <= total ? total - p.value : null
    case 'percent': return total > 0 ? (total * p.value) / 100 : null
    default: return null
  }
}

/** 目前要顯示的提示：沒寫時間的一律顯示，其餘只顯示最近的一則。 */
export function promptsAt(step: Step, elapsed: number): string[] {
  const always: string[] = []
  let latest: { start: number; text: string } | undefined
  for (const p of step.prompts ?? []) {
    const start = promptStart(p, step.seconds ?? 0)
    if (p.from === 'always') always.push(p.text)
    else if (start !== null && start <= elapsed && (!latest || start >= latest.start)) latest = { start, text: p.text }
  }
  return latest ? [...always, latest.text] : always
}
