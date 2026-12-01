import type { WheelConfig } from '@/api/dailyWheel'
interface PrizeForm { id: string; name: string; amount_usd: string; percent: string }
export function percentToBPS(value: string): number | null {
  if (!/^(0|[1-9]\d{0,2})(\.\d{1,2})?$/.test(value)) return null
  const [whole, fraction = ''] = value.split('.')
  return Number(whole) * 100 + Number(fraction.padEnd(2, '0'))
}
function cents(value: string): number | null {
  if (!/^(0|[1-9]\d{0,6})(\.\d{1,2})?$/.test(value)) return null
  const [whole, fraction = ''] = value.split('.')
  return Number(whole) * 100 + Number(fraction.padEnd(2, '0'))
}
export function validateWheelForm(config: Pick<WheelConfig, 'enabled' | 'daily_budget_usd'>, prizes: PrizeForm[]): string | null {
  const budget = cents(config.daily_budget_usd)
  if (budget === null || budget <= 0 || budget > 100000000) return 'invalidBudget'
  if (!prizes.length || prizes.length > 12) return 'invalidPrizes'
  const ids = new Set<string>(); let total = 0
  for (const prize of prizes) {
    const amount = cents(prize.amount_usd), probability = percentToBPS(prize.percent)
    if (!/^[a-zA-Z0-9_-]{1,64}$/.test(prize.id) || ids.has(prize.id) || !prize.name.trim() || [...prize.name].length > 80 || /[\0\r\n]/.test(prize.name)) return 'invalidPrizes'
    ids.add(prize.id)
    if (amount === null || amount <= 0 || amount > 100000) return 'invalidAmount'
    if (config.enabled && amount > budget) return 'invalidBudget'
    if (probability === null || probability <= 0 || probability > 10000) return 'invalidProbability'
    total += probability
  }
  return total === 10000 ? null : 'invalidProbability'
}
