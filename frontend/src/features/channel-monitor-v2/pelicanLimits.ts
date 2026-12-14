import type { PelicanConfig } from '@/api/channelMonitorV2'

export const pelicanDefaults = {
  attempt_timeout_minutes: 12,
  round_timeout_minutes: 25,
  max_concurrency: 4,
  reasoning_effort: 'high'
} as const

export const pelicanFields = [
  { key: 'attempt_timeout_minutes', label: 'attemptMinutes', max: 30 },
  { key: 'round_timeout_minutes', label: 'roundMinutes', max: 45 },
  { key: 'max_concurrency', label: 'concurrency', max: 8 }
] as const

export function validPelicanLimits(config: PelicanConfig) {
  const values = { ...pelicanDefaults, ...config }
  return values.attempt_timeout_minutes <= values.round_timeout_minutes && pelicanFields.every(({ key, max }) => {
    const n = values[key]
    return Number.isInteger(n) && n >= 1 && n <= max
  })
}
