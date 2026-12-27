import { Body, Illumination, MoonPhase } from 'astronomy-engine'

const names = ['新月', '娥眉月', '上弦月', '盈凸月', '滿月', '虧凸月', '下弦月', '殘月']

export interface Moon {
  name: string
  percent: number // 亮面比例
  isWaning: boolean
}

export function moonAt(date: Date): Moon {
  const angle = MoonPhase(date)
  return {
    name: names[Math.round(angle / 45) % 8],
    percent: Math.round(Illumination(Body.Moon, date).phase_fraction * 100),
    isWaning: angle > 180,
  }
}
