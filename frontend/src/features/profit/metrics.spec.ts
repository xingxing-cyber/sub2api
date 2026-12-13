import { describe, expect, it } from 'vitest'
import { amount, period, simulate, percent } from './metrics'
import type { Summary } from '@/api/profit'

const group: Summary = {
  bucket: '',
  group_name: 'Pro',
  group_id: 1,
  account_id: 0,
  count: 3,
  image_count: 0,
  image_requests: 0,
  estimated: 0,
  missing: 0,
  losses: 0,
  revenue: 150,
  covered: 150,
  pending: 0,
  base: 1000,
  cost: 130,
  profit: 20
}
describe('wallet analysis', () => {
  it('does not price unknown usage as free or simulate incomplete periods', () => {
    const unknown = { ...group, missing: 3, covered: 0, cost: 0, profit: 0, pending: 150 }
    expect(amount(unknown, 'profit')).toBe('—')
    expect(percent(0, 0)).toBe('—')
    expect(simulate({ ...group, missing: 1 }, 0.14, 10)).toBeNull()
  })
  it('rounds the sale floor up and preserves loss signs', () => {
    expect(simulate(group, 0.14, 10)).toEqual({ revenue: 140, profit: 10, floor: 0.1445 })
    expect(simulate(group, 0.12, 10)?.profit).toBe(-10)
    expect(simulate(group, 0.13, 0)?.profit).toBe(0)
    expect(simulate(group, 0.13, 100)).toBeNull()
  })
  it('simulates a four-image request by quantity and rejects a mixed group', () => {
    const batch = { ...group, count: 1, image_requests: 1, image_count: 4, base: 0, cost: 0.02 }
    expect(simulate(batch, 0.02, 75)).toEqual({ revenue: 0.08, profit: 0.06, floor: 0.02 })
    expect(simulate({ ...batch, count: 2, base: 10 }, 0.02, 75)).toBeNull()
  })
  it('uses Shanghai month boundaries even for overseas browsers', () => {
    const clock = new Date('2026-12-31T16:01:00Z')
    expect(period('today', clock)).toEqual({ from: '2027-01-01', to: '2027-01-01' })
    expect(period('previous', clock)).toEqual({ from: '2026-12-01', to: '2026-12-31' })
    expect(period('week', clock)).toEqual({ from: '2026-12-26', to: '2027-01-01' })
  })
})
