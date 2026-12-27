// 基本筆刷與數值工具。
export const tau = Math.PI * 2
export const colors: Record<string, string> = { gold: '#f8d389', white: '#fff5da', blue: '#78d5ff', dim: '#8da7c2', ink: '#132541' }

export const clamp = (x: number) => Math.min(1, Math.max(0, x))
export const ease = (x: number) => .5 - .5 * Math.cos(Math.PI * clamp(x))
export const mix = (a: number, b: number, f: number) => a + (b - a) * f

export type Points = readonly (readonly [number, number])[]

export class Brush {
  constructor(readonly ctx: CanvasRenderingContext2D) {}

  group(x: number, y: number, draw: () => void, scale = 1, alpha = 1) {
    const { ctx } = this
    ctx.save()
    ctx.translate(x, y)
    ctx.scale(scale, scale)
    ctx.globalAlpha *= clamp(alpha)
    draw()
    ctx.restore()
  }

  private finish(color: string | CanvasGradient, width: number, isFilled: boolean) {
    const { ctx } = this
    if (isFilled) {
      ctx.fillStyle = color
      ctx.fill()
    } else {
      ctx.strokeStyle = color
      ctx.lineWidth = width
      ctx.stroke()
    }
  }

  path(d: string, color: string = colors.gold, width = 1, isFilled = false) {
    const { ctx } = this
    const p = new Path2D(d)
    if (isFilled) {
      ctx.fillStyle = color
      ctx.fill(p)
    } else {
      ctx.strokeStyle = color
      ctx.lineWidth = width
      ctx.stroke(p)
    }
  }

  lines(points: Points, color: string = colors.gold, width = 1) {
    this.ctx.beginPath()
    for (const [x, y] of points) this.ctx.lineTo(x, y)
    this.finish(color, width, false)
  }

  arc(radius: number, start: number, end: number, color: string, width: number) {
    this.ctx.beginPath()
    this.ctx.arc(0, 0, radius, start, end)
    this.finish(color, width, false)
  }

  oval(x: number, y: number, rx: number, color: string | CanvasGradient = colors.gold, width = 1, isFilled = false, ry = rx) {
    this.ctx.beginPath()
    this.ctx.ellipse(x, y, rx, ry, 0, 0, tau)
    this.finish(color, width, isFilled)
  }

  dot(x: number, y: number, radius: number, color: string | CanvasGradient) {
    this.oval(x, y, radius, color, 1, true)
  }

  /** color 必須是六位十六進位色碼。 */
  glow(x: number, y: number, radius: number, color: string = colors.gold) {
    const g = this.ctx.createRadialGradient(x, y, 0, x, y, radius)
    g.addColorStop(0, color)
    g.addColorStop(.24, color + '96')
    g.addColorStop(1, color + '00')
    this.dot(x, y, radius, g)
  }

  text(text: string, x: number, y: number, size = 16, color: string = colors.white) {
    const { ctx } = this
    ctx.font = `${size}px Georgia, "Noto Serif TC", serif`
    ctx.fillStyle = color
    ctx.textAlign = 'center'
    ctx.fillText(text, x, y)
  }
}
