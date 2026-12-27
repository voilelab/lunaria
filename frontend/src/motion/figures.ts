// 人物、羅盤與大天使等固定造型。
import { Brush, clamp, colors, ease, mix, tau, type Points } from './brush'

const { sin, cos, PI, hypot } = Math
const { gold, white, dim, ink } = colors
const compassNames = '東南西北'

/** 背面示範，畫面右側就是練習者的右手。 */
export function body(b: Brush, left: readonly [number, number], right: readonly [number, number], spread = 0) {
  b.oval(0, 106, 62, '#7085a0', 1, false, 7)
  for (const side of [-1, 1]) {
    const shift = side < 0 ? spread : 0
    const x = side * 15 - shift
    b.lines([[side * 10, 16], [side * 12 - shift * .45, 59], [x, 100], [x + side * 5, 103]], '#89a7c7', 13)
  }
  b.path('M-9 -60Q-31 -56 -23 -37L-17 -5Q-24 21 -18 30Q0 37 18 30Q24 21 17 -5L23 -37Q31 -56 9 -60Z', '#7291ba', 1, true)
  b.lines([[0, -69], [0, -52]], '#aac1d9', 14)
  b.oval(0, -78, 14, '#c0d1df', 1, true, 17)
  b.path('M-13 -74Q-22 -100 2 -96Q20 -94 12 -71Q4 -71 -4 -79L-10 -72Z', '#516787', 1, true)
  for (const [side, [x, y]] of [[-1, left], [1, right]] as const) {
    const [ax, ay] = [side * 21, -48]
    const h = hypot(x - ax, y - ay) || 1
    const k = Math.sqrt(Math.max(0, 40 ** 2 - (h * h) / 4))
    const elbow = [(ax + x) / 2 + (side * Math.abs(y - ay)) / h * k, (ay + y) / 2 + Math.abs(x - ax) / h * k] as const
    b.lines([[ax, ay], elbow, [x, y]], '#a4bfd9', 12)
    b.dot(x, y, 6, white)
  }
}

export function bodySide(b: Brush) {
  b.oval(0, -78, 14, white, 1, true, 18)
  b.path('M11 -82L20 -74L11 -73Z', white, 1, true)
  b.lines([[0, -57], [0, 13], [0, 96], [15, 96]], '#829fc4', 19)
}

export function lunge(b: Brush, t: number) {
  const up = ease(t * 4)
  const push = ease((t - .28) * 4) * (1 - ease((t - .73) * 4))
  b.oval(0, 93, 86, dim, 1, false, 7)
  b.lines([[0, 9], [3, 50], [9, 88], [22, 88]], '#7392af', 13)
  b.lines([[0, 9], [mix(-8, 43, push), 46], [mix(-16, 48, push), 88], [mix(-3, 62, push), 88]], gold, 13)
  b.group(0, 10, () => {
    b.ctx.rotate(push * .36)
    b.lines([[0, 0], [0, -66]], '#89a7c7', 30)
    b.oval(3, -92, 15, white, 1, true, 18)
    for (const side of [-1, 1]) {
      const x = mix(10, side * 6, up) * (1 - push) + (71 + side * 3) * push
      const y = mix(5, -90, up) * (1 - push) - (87 + side * 4) * push
      b.lines([[0, -60], [mix(20, 34, push), mix(-25, -76, push)], [x, y]], '#b7cce2', 11)
      b.dot(x, y, 5, white)
    }
  })
  b.text('左腳', 17 + 41 * push, 119, 15, gold)
}

export function sitting(b: Brush, t: number) {
  const rise = .5 - .5 * cos(tau * t)
  b.oval(0, 85, 101, dim, 1, false, 9)
  b.oval(0, -4, 95 + 28 * rise, gold, 1.5)
  b.glow(0, -10, 80 + 50 * rise, colors.blue)
  b.lines([[-7, 48], [-72, 54], [31, 75]], '#96aec9', 21)
  b.lines([[7, 48], [72, 54], [-31, 75]], '#b2c8da', 21)
  b.group(0, 4 - 6 * rise, () => {
    b.path('M-23 -39Q0 -47 23 -39L28 48Q0 61 -28 48Z', '#819dc4', 1, true)
    b.oval(0, -65, 18, white, 1, true, 22)
    for (const side of [-1, 1]) {
      b.lines([[22 * side, -32], [34 * side, 12], [62 * side, 37]], '#aac6dc', 14)
      b.dot(62 * side, 37, 7, white)
    }
    b.glow(0, 0, 16 + 25 * rise)
  })
}

/** 沿著點描繪，f 是完成比例。 */
export function trace(b: Brush, points: Points, f: number, color: string) {
  b.lines(points, '#627693', 2)
  const v = clamp(f) * (points.length - 1)
  const i = Math.min(points.length - 2, Math.floor(v))
  const [p, q] = [points[i], points[i + 1]]
  const x = mix(p[0], q[0], v - i)
  const y = mix(p[1], q[1], v - i)
  b.ctx.shadowColor = color
  b.ctx.shadowBlur = 12
  b.lines([...points.slice(0, i + 1), [x, y]], color, 3)
  b.ctx.shadowBlur = 0
  b.glow(x, y, 18, color)
  b.dot(x, y, 3, white)
}

export interface CompassState {
  facing: number // 0 東、1 南、2 西、3 北
  isPlain: boolean // 只指方向，不畫路線
  enter: number // 走到東方的進度
  leave: number // 由北方回到祭壇的進度
}

export function compass(b: Brush, s: CompassState) {
  b.oval(0, 0, 64, dim)
  b.oval(0, 0, 60, '#556886')
  for (let i = 0; i < 32; i++) {
    const t = (i * tau) / 32
    b.lines([[sin(t) * 56, -cos(t) * 56], [sin(t) * 60, -cos(t) * 60]], dim)
  }
  for (let i = 0; i < 4; i++) {
    const t = (i * tau) / 4
    b.text(compassNames[i], sin(t) * 83, 6 - cos(t) * 81, 17, Math.abs((s.facing - i) % 4) < .05 ? gold : white)
  }
  const t = (s.facing * PI) / 2
  if (s.isPlain) {
    b.dot(0, 0, 6, white)
    b.lines([[0, 0], [sin(t) * 59, -cos(t) * 59]], gold, 2)
    b.ctx.rotate(t)
    b.ctx.translate(0, -59)
  } else {
    b.arc(60, -PI / 2, t - PI / 2, white, 2.5)
    b.path('M-9 -8H9V8H-9Z', gold)
    b.text('壇', 0, 27, 12)
    b.ctx.rotate(t)
    b.ctx.translate(0, -mix(mix(23, 60, ease(s.enter)), 23, ease(s.leave)))
  }
  b.glow(0, 0, 20)
  b.path('M0 -12L8 8L0 5L-8 8Z', gold, 1, true)
}

export function pillar(b: Brush, heights: readonly number[], index: number, f: number, label: string) {
  b.lines([[0, -120], [0, mix(heights[index - 1] ?? -120, heights[index], f)]], white, 3)
  heights.slice(0, index + 1).forEach((y, i) => {
    const r = i === index ? f : 1
    b.glow(0, y, 25 * r + .01, white)
    b.dot(0, y, 7 * r, white)
  })
  if (label) {
    b.text(label, 129, heights[index] + 6, 18, gold)
    b.lines([[22, heights[index]], [75, heights[index]]], gold)
  }
}

export function orbit(b: Brush, t: number, direction: number) {
  b.oval(0, -5, 83, dim, 1, false, 103)
  const x = 83 * sin(tau * t) * direction
  const y = -5 - 103 * cos(tau * t)
  b.glow(x, y, 28)
  b.dot(x, y, 6, white)
}

export function spiral(b: Brush, p: number) {
  const t = Math.min(1, 2 * p)
  const u = 2 * p - 1
  if (u > 0) for (let i = 0; i < 6; i++) b.glow(124 * (i - 2.5) * .33 * sin(PI * u), -108 - 84 * u + 290 * u * u, 16)
  const points = Array.from({ length: 130 }, (_, i) => {
    const q = (t * i) / 129
    return [52 * cos(tau * 5 * q), 98 - 206 * q] as const
  })
  b.lines(points, gold, 2)
  if (p < .5) b.glow(...points[129], 22)
}

const figures = ['raphael', 'gabriel', 'michael', 'uriel']

export function angel(b: Brush, t: number, figure: string, color: string, trim: string) {
  const i = Math.max(0, figures.indexOf(figure))
  b.glow(0, -54, 130, color)
  for (let j = 0; j < 14; j++) {
    const x = ((j * 83) % 292) - 146
    const y = ((j * 57 + t * 155) % 210) - 102
    if (i === 0) b.path(`M${((j * 83 + t * 214) % 290) - 156} ${j * 14 - 93}q25 -11 52 0t38 0`, white + '70', 1.5)
    if (i === 1) b.lines([[x, y], [x, y + 20]], color + '99', 2)
    if (i === 2) b.dot(x, -y, 1 + (j % 3), gold)
    if (i === 3) b.path(`M${x} 106q5 -22 ${6 * sin(t * tau + j)} -39`, color, 2)
  }
  for (const side of [-1, 1]) {
    b.group(0, -23, () => {
      b.ctx.scale(side, 1)
      b.ctx.rotate(.04 * sin(t * tau))
      for (let k = 0; k < 10; k++) {
        b.group(0, 0, () => {
          b.ctx.rotate(k * .101)
          const plume = 'M9 7Q56 -53 126 -73Q91 -3 9 22Z'
          b.path(plume, '#e7dfc5', 1, true)
          b.path(plume, '#9d8766', .9)
          b.path('M26 5Q84 -28 113 -60', '#bea978')
        }, 1 - k * .039)
      }
    })
  }
  b.oval(0, -72, 31, gold, 2)
  b.oval(0, -72, 35, white)
  b.path('M0 -85Q-24 -92 -24 -39H24Q20 -92 0 -85Z', '#916336', 1, true)
  b.oval(0, -69, 13, white, 1, true, 17)
  b.path('M-12 -51Q-32 -49 -48 8L-24 15L-41 90Q0 102 41 90L24 15L48 8Q32 -49 12 -51Z', color, 1, true)
  b.path('M-13 -48L0 -20L14 -48M0 -20V95M-24 -8Q0 1 24 -8M-40 87Q0 97 40 87', trim, 6)
  b.path('M-11 1L-24 82M10 1L23 82', white + '99', 2)
  b.group(45, -3, () => {
    if (i === 0) {
      b.lines([[0, -73], [0, 78]], gold, 4)
      b.dot(0, -76, 6, gold)
      for (const side of [-1, 1]) {
        b.group(0, 0, () => {
          b.ctx.scale(side, 1)
          b.path('M0 29C40 2 -34 -6 1 -30Q23 -45 8 -53', trim, 3)
          b.path('M0 -57Q22 -74 32 -68L7 -54Z', white, 2)
        })
      }
    } else if (i === 1) {
      b.path('M-19 -37H19Q16 -13 0 -13Q-16 -13 -19 -37M0 -13V5M-13 5H13', gold, 5)
      b.dot(0, -26, 4, trim)
    } else if (i === 2) {
      b.path('M0 -88L7 -13H-7Z', white, 1, true)
      b.path('M-17 -13H17M0 -13V15', gold, 5)
      b.path(`M-6 -20Q-26 -40 -10 -61Q-13 -50 -6 -45Q-14 -68 4 ${-94 + 6 * sin(t * 30)}Q0 -70 13 -60Q25 -41 6 -19`, '#ff9b39', 4)
    } else {
      for (let j = -1; j <= 1; j++) {
        b.group(0, 0, () => {
          b.ctx.rotate(j * .29)
          b.lines([[0, 13], [0, -69]], gold, 2)
          for (let k = 0; k < 6; k++) b.lines([[-7, -40 - 5 * k], [0, -32 - 5 * k], [7, -40 - 5 * k]], gold, 3)
        })
      }
    }
    b.dot(-3, 1, 6, white)
  })
}

export function cards(b: Brush, t: number) {
  for (let i = -3; i <= 3; i++) {
    b.group(0, 0, () => {
      b.ctx.rotate(i * (.07 + .14 * sin(PI * t)))
      b.path('M-23 -174H23V-98H-23Z', ink, 1, true)
      b.path('M-23 -174H23V-98H-23ZM0 -154L12 -136L0 -118L-12 -136Z', gold, 1.5)
    })
  }
}

export function ripples(b: Brush, t: number) {
  for (let i = 0; i < 5; i++) {
    const a = (t + i / 5) % 1
    b.group(0, 0, () => b.oval(0, 0, 86 * a + 10, gold, 1.5, false, 49 * a + 6), 1, .95 - a * .9)
  }
  b.glow(0, 0, 22)
}

export function writing(b: Brush, t: number) {
  for (let i = 0; i < 3; i++) b.lines([[200, 32 + i * 28], [400, 32 + i * 28]], dim)
  const y = 32 + 28 * Math.floor(3 * t)
  const x = 200 + 200 * ((3 * t) % 1)
  b.lines([[200, y], [x, y]], gold, 3)
  b.glow(x, y, 17)
  b.group(x, y, () => b.path('M0 0Q8 -36 49 -29Q34 -5 12 -7ZM0 0L32 -22', gold, 2))
}
