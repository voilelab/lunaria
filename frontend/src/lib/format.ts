import type { EntrySummary, Step } from '../api'

const pad = (n: number) => String(n).padStart(2, '0')

export const dayKey = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`

export function duration(seconds: number): string {
  const h = Math.floor(seconds / 3600)
  const rest = `${pad(Math.floor(seconds / 60) % 60)}:${pad(seconds % 60)}`
  return h ? `${h}:${rest}` : rest
}

export const weathers = ['晴天', '多雲', '陰天', '小雨', '大雨', '雷雨', '起霧', '下雪']

const statuses: Record<string, string> = { draft: '草稿', in_progress: '進行中', completed: '已完成', ended_early: '提前結束' }
export const statusText = (status: string) => statuses[status] ?? status

export const entrySummary = (e: EntrySummary) => (e.status === 'in_progress' ? '進行中' : e.detail || statusText(e.status))

export const stepKinds: Record<string, string> = {
  text: '文字引導', timer: '倒數計時', breath: '呼吸引導', image: '圖片',
  tarot: '塔羅抽牌', input: '觀察筆記', manual: '自由執行', star: '驅逐五芒星',
}

export function stepLabel(step: Step): string {
  const label = stepKinds[step.kind] ?? step.kind
  return step.seconds ? `${label} · ${duration(step.seconds)}` : label
}

export function promptTime(from: string, value: number): string {
  if (from === 'percent') return `${value}%`
  if (from === 'end') return `結束前 ${duration(value)}`
  return from === 'start' ? duration(value) : ''
}

/** 內建動畫的名稱。 */
export const motions: Record<string, string> = {
  rest: '放鬆觀想', scan: '金光掃描', breathing: '呼吸', cross: '卡巴拉十字', star: '五芒星', hex: '六芒星', angel: '四方大天使', arms: 'INRI 手勢',
  lvx: '光之符號 LVX', light: '召光 IAO', axis: '中柱光球', fade: '收攝中柱', lr: '光體循環 · 左右', fb: '光體循環 · 前後', spiral: '光體循環 · 螺旋',
  deal: '抽牌', card: '凝視牌面', ink: '書寫',
}

/** 從日期字串取得當地日期，避免時區位移。 */
export const parseDay = (key: string) => new Date(`${key}T12:00:00`)

export function shiftDay(key: string, days: number): string {
  const d = parseDay(key)
  d.setDate(d.getDate() + days)
  return dayKey(d)
}

export function hours(seconds: number): string {
  if (seconds >= 3600) return `${Math.floor(seconds / 3600)} 時 ${Math.floor(seconds / 60) % 60} 分`
  return seconds >= 60 ? `${Math.floor(seconds / 60)} 分` : `${seconds} 秒`
}
