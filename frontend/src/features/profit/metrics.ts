import type { ProfitRange, Summary } from '@/api/profit'

export const presets = ['today', 'yesterday', 'week', 'month30', 'month', 'previous'] as const
export type Preset = (typeof presets)[number]
export const day = 86400000
export function beijing(now = new Date()) {
  return new Date(+now + 8 * 3600000).toISOString().slice(0, 19)
}
export function period(key: Preset, now = new Date()): ProfitRange {
  const today = Date.parse(beijing(now).slice(0, 10))
  const iso = (ms: number) => new Date(ms).toISOString().slice(0, 10)
  const start = Date.parse(iso(today).slice(0, 8) + '01')
  if (key === 'previous') return { from: iso(start - day).slice(0, 8) + '01', to: iso(start - day) }
  if (key === 'month') return { from: iso(start), to: iso(today) }
  const offset = { today: 0, yesterday: 1, week: 6, month30: 29 }[key]
  return { from: iso(today - offset * day), to: iso(key === 'yesterday' ? today - day : today) }
}
export function buckets(range: ProfitRange) {
  if (range.from === range.to) return Array.from({ length: 24 }, (_, i) => String(i).padStart(2, '0') + ':00')
  const start = Date.parse(range.from)
  return Array.from({ length: 1 + (Date.parse(range.to) - start) / day }, (_, i) =>
    new Date(start + i * day).toISOString().slice(0, 10)
  )
}
export const money = (n: number) =>
  (n < 0 ? '−' : '') +
  '¥' +
  Math.abs(n).toLocaleString('en-US', {
    minimumFractionDigits: 2,
    maximumFractionDigits: Math.abs(n) < 1 ? 10 : 2
  })
export const percent = (n: number, base: number) => (base > 0 ? `${((n / base) * 100).toFixed(2)}%` : '—')
export const known = (s: Summary) => s.count > s.missing
export const amount = (s: Summary, k: 'profit' | 'cost') => (known(s) ? money(s[k]) : '—')
export const tone = (profit: number, revenue: number) =>
  profit < 0 ? 'negative' : profit === 0 ? '' : profit < revenue * 0.05 ? 'thin' : 'positive'
export const formatTime = (iso: string) => beijing(new Date(iso)).replace('T', ' ')
// A flat multiplier and a price per image cannot be applied to the same denominator.
export function saleUnits(row: Summary) {
  if (!row.image_requests) return row.base
  return row.image_requests === row.count ? row.image_count : 0
}
export function simulate(row: Summary, rate: number, target: number) {
  const units = saleUnits(row)
  if (
    !known(row) ||
    units <= 0 ||
    row.missing ||
    !(rate > 0 && rate <= 10000 && target >= 0 && target < 100)
  )
    return null
  const revenue = Number((units * rate).toFixed(10))
  const floor = row.cost / units / (1 - target / 100)
  const precision = row.image_requests ? 1e8 : 1e4
  return {
    revenue,
    profit: Number((revenue - row.cost).toFixed(10)),
    floor: Math.ceil(floor * precision - 1e-9) / precision
  }
}
