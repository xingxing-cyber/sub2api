import { apiClient } from './client'

export interface ProfitRange {
  from: string
  to: string
}
export interface Summary {
  image_count: number
  image_requests: number
  bucket: string
  group_id: number
  group_name: string
  account_id: number
  count: number
  missing: number
  estimated: number
  losses: number
  revenue: number
  pending: number
  covered: number
  cost: number
  profit: number
  base: number
}
export interface ProfitReport {
  total: Summary
  trend: Summary[]
  groups: Summary[]
  accounts: Summary[]
  recharges: Record<string, number>
  wheel: number
  bonus: number
}
export type CostMode = 'multiplier' | 'image'
export interface CostAccount {
  image_price: string | null
  image_estimated: boolean
  image_effective_at: string | null
  id: number
  name: string
  host: string
  revision: number
  groups: Record<string, string>
  archived: boolean
  multiplier: string | null
  estimated: boolean
  effective_at: string | null
  next: string | null
}
export interface CostChange {
  mode: CostMode
  image_price: string
  targets: Pick<CostAccount, 'id' | 'revision'>[]
  effective_at: string
  multiplier: string
  estimated: boolean
  clear: boolean
  note: string
}
export interface CostRule {
  mode: CostMode
  image_price: string | null
  id: number
  effective_at: string
  multiplier: string | null
  estimated: boolean
  note: string
  actor: number
  created_at: string
  superseded: boolean
}
export interface Loss {
  image_price: number | null
  image_count: number
  id: number
  created_at: string
  group_id: number
  user_id: number
  account_id: number
  model: string
  upstream: string
  tier: string
  rate: number
  buy: number
  base: number
  revenue: number
  cost: number
  profit: number
  input: number
  output: number
  read: number
  write: number
  estimated: boolean
}
const path = '/admin/profit'
export const profitAPI = {
  report: async (params: ProfitRange) =>
    (await apiClient.get<ProfitReport>(`${path}/report`, { params })).data,
  accounts: async () => (await apiClient.get<CostAccount[]>(`${path}/accounts`)).data,
  history: async (id: number) => (await apiClient.get<CostRule[]>(`${path}/accounts/${id}/history`)).data,
  save: async (change: CostChange) => (await apiClient.post(`${path}/rates`, change)).data,
  losses: async (params: ProfitRange & { group: number; account: number; before: number }) =>
    (await apiClient.get<Loss[]>(`${path}/losses`, { params })).data
}
