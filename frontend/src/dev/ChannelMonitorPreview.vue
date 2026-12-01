<template>
  <div class="min-h-screen bg-[#f0f7f6] text-gray-900 dark:bg-dark-900 dark:text-gray-100">
    <header class="flex flex-wrap items-center justify-between gap-3 bg-white px-6 py-4 dark:bg-dark-800">
      <strong>渠道状态</strong>
      <div class="flex flex-wrap items-center gap-3 text-xs">
        <span class="text-gray-500">本地预览 · 全部数据及作品为示例</span>
        <select v-model="scenario" aria-label="预览检测状态" class="input !w-auto !py-1"><option value="success">生成成功</option><option value="failed">本轮失败</option><option value="running">检测中</option><option value="unavailable">无可用账号</option><option value="pending">等待检测</option></select>
        <button class="btn btn-secondary !px-3 !py-1" @click="dark = !dark">{{ dark ? '浅色' : '深色' }}</button>
      </div>
    </header>
    <main class="mx-auto max-w-[1680px] space-y-6 p-5 sm:p-8">
      <section class="glass-card overflow-hidden rounded-2xl">
        <div class="p-5"><h1 class="flex items-center gap-3 text-xl font-bold"><Icon name="chart" />渠道状态</h1><div class="mt-2 text-xs text-gray-500">● 更新至 {{ timeLabel }} · 示例</div></div>
        <div class="flex flex-wrap items-center gap-3 border-t border-gray-100 p-4 text-xs dark:border-dark-700"><button v-for="option in ranges" :key="option" class="tab !px-3 !py-1" :class="range === option ? 'tab-active' : ''" @click="range = option">{{ option }}</button><span class="text-gray-500">V2 被动用量 · 缓存率与可用率</span></div>
      </section>
      <h2 class="flex items-center gap-2 font-semibold"><ProviderIcon provider="openai" :size="22" /> OpenAI <span class="badge badge-gray">4</span></h2>
      <div class="grid grid-cols-1 gap-5 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
        <ChannelMonitorV3Card v-for="(row, i) in rows" :key="row.group_id" :row="row" :user-rate-multiplier="rates[i]" :countdown-seconds="36" :timeline-length="length" :history-loader="loadHistory" />
      </div>
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import ChannelMonitorV3Card from '@/components/user/monitor/ChannelMonitorV3Card.vue'
import ProviderIcon from '@/components/user/monitor/ProviderIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import type { MonitorMatrixRow, MonitorMetric, PelicanRecord } from '@/api/channelMonitorV2'
import artwork from './pelican.svg?raw'
const ranges = ['90m', '24h', '7d', '30d']
const range = ref('90m')
const scenario = ref('success')
const dark = ref(false)
watch(dark, value => document.documentElement.classList.toggle('dark', value))
const rates = [0.1, 0.13, 0.25, 0.07]
const length = computed(() => ({ '90m': 18, '24h': 24, '7d': 14, '30d': 30 })[range.value] || 18)
const now = Date.now()
const timeLabel = new Date(now).toLocaleString('zh-CN')
function record(index: number, hours = 0): PelicanRecord {
  return { id: index * 100 + hours + 1, checked_at: new Date(now - hours * 3600_000).toISOString(), status: 'success', latency_ms: 8600 + index * 2100, svg: artwork }
}
function metrics(i: number): MonitorMetric {
  return { success_requests: i === 2 ? 0 : 100, error_requests: 0, request_count: i === 2 ? 0 : 100, token_count: 1000, rpm: 2, tpm: 30, error_rate: 0, cache_rate: [0.938, 0.927, 0, 0.933][i]!, ttft: { sample_count: 10, p50_ms: i === 2 ? null : 3000, p95_ms: 5000, avg_ms: 3200 }, duration: { sample_count: 10, p50_ms: 20000, p95_ms: 30000, avg_ms: 22000 }, cache_rate_numerator: 900, cache_rate_denominator: 1000, output_tps: i === 2 ? null : [55, 55, 0, 60][i] }
}
const rows = computed<MonitorMatrixRow[]>(() => ['GPTPlus号池（不降）', 'GPT特惠pro（不降）', '正价pro', '永远0.09（不降）'].map((name, i) => {
  const metric = metrics(i)
  const health = { overall: i === 2 ? 'unknown' as const : 'healthy' as const, error_rate: i === 2 ? 'unknown' as const : 'healthy' as const, ttft: i === 2 ? 'unknown' as const : 'healthy' as const, minimum_sample: 5 }
  const latest = record(i)
  if (scenario.value !== 'success') { latest.status = scenario.value === 'pending' ? 'unavailable' : scenario.value as PelicanRecord['status']; delete latest.svg }
  return { platform: 'openai', group_id: i + 1, group_name: name, metrics: metric, health,
    buckets: Array.from({ length: length.value }, (_, j) => ({ bucket_start: new Date(now - (length.value - j) * 300000).toISOString(), metrics: metric, health })),
    pelican: { model: 'gpt-6.2-sol', interval_seconds: 3600, latest: scenario.value === 'pending' ? null : latest, artwork: scenario.value === 'pending' || scenario.value === 'unavailable' ? null : scenario.value === 'success' ? record(i) : record(i, 1) } }
}))
async function loadHistory(id: number) {
  const item = rows.value.find(row => row.group_id === id)?.pelican?.latest
  return [...(item ? [item] : []), ...Array.from({ length: 6 }, (_, i) => record(id - 1, i + 1))]
}
</script>
