import { Brush, clamp, colors, ease, mix, type Points } from './brush'
import * as figures from './figures'
import type { Layer, Motion, Point, Range, Track } from './format'

export const width = 600
export const defaultHeight = 280

interface Scene {
  brush: Brush
  now: number // 0 到 100
  layer: Layer
}

const during = (now: number, [a, b]: Range) => (now - a) / (b - a)
const lerp = <T extends number | Point>(a: T, b: T, f: number): T =>
  (Array.isArray(a) ? [mix(a[0], (b as Point)[0], f), mix(a[1], (b as Point)[1], f)] : mix(a as number, b as number, f)) as T

/** 取得某一刻的值，依序套用已開始的移動。 */
function at<T extends number | Point>(track: Track<T> | undefined, now: number, fallback: T): T {
  if (track === undefined) return fallback
  if (typeof track !== 'object' || Array.isArray(track)) return track as T
  const { from, moves } = track as Exclude<Track<T>, T>
  let value = from
  for (const m of moves) {
    if (now >= m.time[0]) value = lerp(value, m.to, m.ease === 'linear' ? clamp(during(now, m.time)) : ease(during(now, m.time)))
  }
  return value
}

const color = (name: unknown, fallback = 'white') => {
  const text = typeof name === 'string' ? name : fallback
  return colors[text] ?? (/^#[0-9a-f]{6}$/i.test(text) ? text : colors[fallback])
}
const progress = ({ now, layer }: Scene, key: string, fallback: number) => (layer[key] ? during(now, layer[key] as Range) : fallback)
const local = ({ now, layer }: Scene) => during(now, layer.time ?? [0, 100])

const parts: Record<string, (s: Scene) => void> = {
  text: ({ brush, layer }) => brush.text(String(layer.text), 0, 0, (layer.size as number) ?? 16, color(layer.color)),
  line: ({ brush, layer, now }) => brush.lines([at(layer.start as Track<Point>, now, [0, 0]), at(layer.end as Track<Point>, now, [0, 0])], color(layer.color), (layer.width as number) ?? 1),
  path: ({ brush, layer }) => brush.path(String(layer.d), color(layer.color, 'gold'), (layer.width as number) ?? 1, layer.fill === true),
  glow: ({ brush, layer, now }) => {
    const [x, y] = at(layer.at as Track<Point>, now, [0, 0])
    const radius = at(layer.radius as Track<number>, now, 25)
    brush.glow(x, y, radius, color(layer.color, 'gold'))
    if (layer.mirror && x > 0) brush.glow(-x, y, radius, color(layer.color, 'gold'))
  },
  trace: (s) => {
    const shapes = s.layer.shapes as Points[]
    const f = clamp(progress(s, 'draw', 1)) * shapes.length
    shapes.forEach((points, i) => {
      if (i > f) s.brush.lines(points, colors.dim)
      else figures.trace(s.brush, points, f - i, color(s.layer.color, 'gold'))
    })
  },
  body: ({ brush, layer, now }) => {
    if (layer.view === 'side') figures.bodySide(brush)
    else figures.body(brush, at(layer.left as Track<Point>, now, [-33, 28]), at(layer.right as Track<Point>, now, [33, 28]), layer.spread as number)
  },
  lunge: (s) => figures.lunge(s.brush, local(s)),
  sitting: (s) => figures.sitting(s.brush, local(s)),
  aura: (s) => {
    const wave = Math.cos(Math.PI * 2 * local(s))
    s.brush.glow(0, -14, 80 - 45 * wave)
    s.brush.oval(0, -14, 91 - 24 * wave)
  },
  arrow: (s) => {
    s.brush.ctx.rotate((ease(progress(s, 'turn', 0)) * Math.PI) / 2)
    s.brush.path('M0 -72L36 12L0 -2L-36 12Z', colors.gold, 2, true)
  },
  compass: (s) => figures.compass(s.brush, {
    facing: Number(s.layer.facing ?? 0) + ease(progress(s, 'turn', 0)),
    isPlain: s.layer.plain === true,
    enter: progress(s, 'enter', 1),
    leave: progress(s, 'leave', 0),
  }),
  pillar: (s) => {
    const heights = s.layer.heights as number[]
    figures.pillar(s.brush, heights, (s.layer.index as number) ?? heights.length - 1, ease(progress(s, 'grow', 1)), String(s.layer.label ?? ''))
  },
  orbit: (s) => figures.orbit(s.brush, local(s), s.layer.direction as number),
  spiral: (s) => figures.spiral(s.brush, local(s)),
  angel: (s) => s.brush.group(0, 0, () => figures.angel(s.brush, local(s), String(s.layer.figure), color(s.layer.color), color(s.layer.trim)), .92),
  cards: (s) => figures.cards(s.brush, local(s)),
  ripples: (s) => figures.ripples(s.brush, local(s)),
  writing: (s) => figures.writing(s.brush, local(s)),
}

export const layerTypes = Object.keys(parts)

/** 選出參數對應的版本。沒有指定時依序示範全部。 */
function variantAt(m: Motion, value: string, position: number) {
  const names = Object.keys(m.variants ?? {})
  if (!m.param || !names.length) return { vars: { ...m.defaults }, now: position * 100 }
  let index = names.indexOf(value)
  let now = position * 100
  if (index < 0) {
    index = Math.min(names.length - 1, Math.floor(position * names.length))
    now = (position * names.length - index) * 100
  }
  return { vars: { index, ...m.defaults, ...m.variants![names[index]] } as Record<string, unknown>, now }
}

function fill(text: string, vars: Record<string, unknown>, depth = 0): string {
  return text.replace(/\{(\w+)\}/g, (_, key: string) => (key in vars && depth < 4 ? fill(String(vars[key]), vars, depth + 1) : ''))
}

/** 整個值就是一個變數時保留原本型別，例如時間範圍。 */
function settle(layer: Layer, vars: Record<string, unknown>): Layer {
  return Object.fromEntries(Object.entries(layer).map(([key, v]) => {
    if (typeof v !== 'string') return [key, v]
    const whole = /^\{(\w+)\}$/.exec(v)
    const value = whole ? vars[whole[1]] : v
    return [key, typeof value === 'string' ? fill(value, vars) : value]
  })) as Layer
}

/** 某一刻的說明文字。 */
export function captionAt(m: Motion, position: number, value = ''): string {
  const { vars, now } = variantAt(m, value, position)
  let text = ''
  for (const c of m.captions) if (c.at <= now + 1e-9) text = c.text
  return fill(text, vars)
}

/** 畫出某一刻。position 為 0 到 1，同樣的輸入永遠得到同一張圖。 */
export function drawMotion(ctx: CanvasRenderingContext2D, m: Motion, position: number, value = '', scale = 2) {
  const brush = new Brush(ctx)
  const { vars, now } = variantAt(m, value, position)
  const height = m.height ?? defaultHeight
  ctx.setTransform(scale, 0, 0, scale, 0, 0)
  ctx.lineCap = 'round'
  ctx.lineJoin = 'round'
  const sky = ctx.createRadialGradient(300, 126, 0, 300, 125, 309)
  sky.addColorStop(0, '#294968')
  sky.addColorStop(1, '#0c1b35')
  ctx.fillStyle = sky
  ctx.fillRect(0, 0, width, height)
  for (let i = 1; i < 90; i++) brush.dot((71 * i) % 600, (i * i * 3) % 279, i % 4 === 0 ? 1.1 : .6, '#edd6a17a')
  for (const raw of m.layers) {
    const layer = settle(raw, vars)
    const [start, end] = layer.time ?? [0, 100]
    if (now < start || (now >= end && end < 100)) continue
    brush.group(layer.x, layer.y, () => parts[layer.type]({ brush, now, layer }), at(layer.scale, now, 1), at(layer.opacity, now, 1))
  }
}
