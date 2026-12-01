import { apiClient } from './client'
import type { BasePaginationResponse } from '@/types'

export interface WheelPrize { id: string; name: string; amount_usd: string; probability_bps: number }
export interface WheelConfig { enabled: boolean; daily_budget_usd: string; prizes: WheelPrize[]; version: number }
export interface WheelDraw { id: number; user_id: number; activity_date: string; config_version: number; prize_id: string; prize_name: string; amount_usd: string; created_at: string }
export interface WheelStatus { enabled: boolean; available: boolean; reason: string; config_version: number; prizes: WheelPrize[]; activity_date: string; resets_at: string; today: WheelDraw | null }
export interface WheelResult { draw: WheelDraw; replayed: boolean }
export interface WheelAdmin { config: WheelConfig; activity_date: string; spent_usd: string; draw_count: number }
const userPath = '/rewards/daily-wheel'
const adminPath = '/admin/rewards/daily-wheel'
export const dailyWheelAPI = {
  status: async () => (await apiClient.get<WheelStatus>(userPath)).data,
  spin: async (version: number, day: string) => (await apiClient.post<WheelResult>(`${userPath}/spin`, { config_version: version, activity_date: day })).data,
  history: async (page = 1) => (await apiClient.get<BasePaginationResponse<WheelDraw>>(`${userPath}/history`, { params: { page, page_size: 10 } })).data,
  admin: async () => (await apiClient.get<WheelAdmin>(adminPath)).data,
  update: async (config: WheelConfig) => (await apiClient.put<WheelConfig>(adminPath, config)).data,
  adminHistory: async (page = 1) => (await apiClient.get<BasePaginationResponse<WheelDraw>>(`${adminPath}/history`, { params: { page, page_size: 20 } })).data,
}
