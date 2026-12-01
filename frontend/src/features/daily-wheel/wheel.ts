import type { WheelPrize } from '@/api/dailyWheel'

// Equal-size display sectors never encode odds. Repeated sectors are decorative;
// the server picks the prize using the published basis-point probabilities.
export function wheelSectors(prizes: WheelPrize[]): WheelPrize[] {
  if (!prizes.length) return []
  const count = prizes.length <= 4 ? 8 : prizes.length
  return Array.from({ length: count }, (_, index) => prizes[index % prizes.length])
}
export function landingRotation(current: number, index: number, count: number): number {
  const target = (360 - ((index + 0.5) * 360 / count)) % 360
  const normalized = ((current % 360) + 360) % 360
  return current + 360 * 5 + ((target - normalized + 360) % 360)
}
export function wheelGradient(count: number): string {
  const colors = ['#ece5fa', '#e5effb', '#f5e4ec', '#e2eee9', '#f3e9d4', '#e0eaf4', '#e7e5f8', '#d7c7f1']
  if (!count) return '#ececf3'
  return `conic-gradient(${Array.from({ length: count }, (_, i) => `${colors[i % colors.length]} ${i * 360 / count}deg ${(i + 1) * 360 / count}deg`).join(',')})`
}
