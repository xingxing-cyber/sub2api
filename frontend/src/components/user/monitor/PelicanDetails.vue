<template>
  <details v-if="record.details" class="rounded-xl border border-gray-200 text-xs dark:border-dark-600">
    <summary class="cursor-pointer px-3 py-2 font-medium text-gray-700 dark:text-gray-200">
      {{ t('channelMonitorV3.pelican.details') }} · {{ record.model }} · {{ t(`channelMonitorV3.pelican.states.${record.status}`) }}
    </summary>
    <div class="space-y-2 border-t border-gray-100 p-3 text-gray-600 dark:border-dark-700 dark:text-gray-300">
      <div class="flex flex-wrap gap-x-5 gap-y-1 tabular-nums">
        <span>{{ t('channelMonitorV3.pelican.starts') }} {{ clock(record.details.started_at) }}</span>
        <template v-if="record.status !== 'running'">
          <span>{{ t('channelMonitorV3.pelican.ends') }} {{ clock(record.checked_at) }}</span>
          <span>{{ t('channelMonitorV3.pelican.elapsed') }} {{ duration(Date.parse(record.checked_at) - Date.parse(record.details.started_at)) }}</span>
        </template>
      </div>
      <ul v-if="record.details.attempts.length" class="max-h-40 divide-y divide-gray-100 overflow-y-auto dark:divide-dark-700">
        <li v-for="(attempt, index) in record.details.attempts" :key="index" class="flex items-center gap-3 py-1.5">
          <span v-if="attempt.account_id" class="shrink-0 tabular-nums">{{ t('channelMonitorV3.pelican.account') }} #{{ attempt.account_id }}</span>
          <span v-if="attempt.duration_ms" class="tabular-nums text-gray-500">{{ duration(attempt.duration_ms) }}</span>
          <span class="ml-auto text-right" :class="attempt.error ? 'text-amber-700 dark:text-amber-300' : 'text-emerald-600'">{{ reason(attempt.error) }}</span>
        </li>
      </ul>
      <p v-else-if="record.status !== 'running'">{{ t(record.status === 'unavailable' ? 'channelMonitorV3.pelican.states.unavailable' : 'channelMonitorV3.pelican.noDetails') }}</p>
    </div>
  </details>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { PelicanRecord } from '@/api/channelMonitorV2'

defineProps<{ record: PelicanRecord }>()
const { t, te } = useI18n()
const formatter = new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false })
function clock(value: string) { return formatter.format(new Date(value)) }
function duration(ms: number) {
  const tenths = Math.round(Math.max(0, ms) / 100)
  const seconds = ((tenths % 600) / 10).toFixed(1)
  return tenths < 600 ? `${seconds}s` : `${Math.floor(tenths / 600)}m ${seconds}s`
}
function reason(code?: string) {
  if (!code) return t('channelMonitorV3.pelican.states.success')
  const http = /^upstream_http_([45]\d{2})$/.exec(code)
  if (http) return t('channelMonitorV3.pelican.reasons.http', { code: http[1] })
  const key = `channelMonitorV3.pelican.reasons.${code}`
  return t(te(key) ? key : 'channelMonitorV3.pelican.reasons.unknown')
}
</script>
