// 動畫 JSON 的格式。時間一律是進度百分比，座標以 600 × 280 的畫布為準。
export type Point = [number, number]
export type Range = [number, number]

/** 固定值，或依時間移動的值。 */
export type Track<T> = T | { from: T; moves: { time: Range; to: T; ease?: 'linear' }[] }

export interface Layer {
  type: string
  x: number
  y: number
  time?: Range
  opacity?: Track<number>
  scale?: Track<number>
  [setting: string]: unknown
}

export interface Motion {
  schema: number
  id: string
  title: string
  seconds: number
  height?: number
  /** 由儀式步驟決定的參數，例如方位。 */
  param?: string
  variants?: Record<string, Record<string, unknown>>
  defaults?: Record<string, unknown>
  /** 計時暫停時顯示的說明。 */
  idle?: string
  captions: { at: number; text: string }[]
  layers: Layer[]
}

/** 結構已由後端檢查，這裡只確認每種元件都畫得出來。 */
export function parseMotion(source: string, types: readonly string[]): Motion {
  const m = JSON.parse(source) as Motion
  const unknown = m.layers.find((l) => !types.includes(l.type))
  if (unknown) throw new Error(`無法辨識的元件：${unknown.type}`)
  return m
}
