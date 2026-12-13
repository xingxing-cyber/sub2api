<template>
  <section class="grid grid-cols-2 gap-3 xl:grid-cols-4">
    <article v-for="(item, i) in metrics" :key="item.key" class="card p-4 sm:p-5">
      <div class="flex items-center justify-between gap-1 text-sm text-gray-500 dark:text-gray-400">
        {{ t(`profit.${item.key}`) }}
        <svg
          class="h-5 w-5"
          viewBox="0 0 24 24"
          fill="none"
          stroke-width="1.8"
          stroke-linecap="round"
          stroke-linejoin="round"
          :stroke="item.color"
          aria-hidden="true"
        >
          <path :d="icons[i]" />
        </svg>
      </div>
      <div class="my-2 break-words text-xl font-bold tracking-tight sm:text-2xl" :class="item.tone">
        {{ item.value }}
      </div>
      <p class="hint">{{ item.caption }}</p>
    </article>
  </section>
  <section class="grid gap-4 xl:grid-cols-3">
    <article class="card min-w-0 p-5 xl:col-span-2">
      <div class="mb-5 flex flex-wrap items-center justify-between gap-3">
        <h2>{{ t('profit.trend') }}</h2>
        <div class="flex gap-4 text-xs">
          <span v-for="s in chart.datasets" :key="s.label" class="flex items-center gap-1.5"
            ><i class="h-2 w-2 rounded-full" :style="{ backgroundColor: s.borderColor }" />{{ s.label }}</span
          >
        </div>
      </div>
      <div class="relative h-64">
        <Line v-if="total.count" :data="chart" :options="options" />
        <p v-else class="blank">{{ t('profit.empty') }}</p>
      </div>
    </article>
    <article class="card p-5">
      <div class="mb-4 flex items-center justify-between">
        <h2>{{ t('profit.ranking') }}</h2>
        <button class="link" @click="emit('groups')">{{ t('profit.more') }} →</button>
      </div>
      <div v-for="r in ranked" :key="r.group_id" class="mb-3">
        <div class="mb-1.5 flex justify-between gap-3 text-sm">
          <span class="truncate">{{ r.group_name || `#${r.group_id}` }}</span
          ><strong :class="tone(r.profit, r.covered)">{{ amount(r, 'profit') }}</strong>
        </div>
        <div class="h-1.5 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
          <div
            class="h-full rounded-full"
            :class="r.profit < 0 ? 'bg-rose-500' : 'bg-emerald-500'"
            :style="{ width: (Math.abs(r.profit) / max) * 100 + '%' }"
          />
        </div>
      </div>
      <p v-if="!ranked.length" class="blank">{{ total.count ? t('profit.missing') : t('profit.empty') }}</p>
      <p v-if="worst" class="mt-4 border-t border-gray-100 pt-3 text-sm dark:border-dark-700">
        {{ worst.group_name || `#${worst.group_id}` }}
        <strong class="negative float-right">{{ money(worst.profit) }}</strong>
      </p>
    </article>
  </section>
  <section class="card p-5">
    <div class="grid grid-cols-1 gap-4 sm:grid-cols-3">
      <div v-for="[key, value] in cash" :key="key">
        <div class="hint">{{ t(`profit.${key}`) }}</div>
        <strong class="mt-1 block text-lg">{{ value }}</strong>
      </div>
    </div>
    <p class="hint mt-4">{{ t('profit.cash') }}</p>
  </section>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Chart,
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Tooltip,
  type ChartOptions
} from 'chart.js'
import { Line } from 'vue-chartjs'
import type { ProfitReport, ProfitRange } from '@/api/profit'
import { money, amount, tone, known, percent, buckets, beijing } from './metrics'
Chart.register(CategoryScale, LinearScale, PointElement, LineElement, Tooltip)
const props = defineProps<{ report: ProfitReport; range: ProfitRange }>()
const emit = defineEmits<{ groups: [] }>()
const { t } = useI18n()
const total = computed(() => props.report.total)
const icons = [
  'M3 5h18v14H3zM3 10h18M7 15h3',
  'M4 6h14v14H4zM4 6l12-3v3M20 11h-7v5h7z',
  'M3 18l6-7 4 4 8-10m-6 0h6v6',
  'M5 19L19 5M8 6a2 2 0 1 1-4 0 2 2 0 1 1 4 0m12 12a2 2 0 1 1-4 0 2 2 0 1 1 4 0'
]
const colors = ['#4f7ef3', '#e39a34', '#10b981', '#9672ee']
const metrics = computed(() => {
  const r = total.value,
    style = tone(r.profit, r.covered)
  return [
    {
      key: 'revenue',
      value: money(r.revenue),
      caption: `${t('profit.count')} · ${r.count.toLocaleString()}`,
      color: colors[0],
      tone: ''
    },
    {
      key: 'cost',
      value: amount(r, 'cost'),
      caption: `${t('profit.pending')} · ${money(r.pending)}`,
      color: colors[1],
      tone: ''
    },
    {
      key: 'profit',
      value: amount(r, 'profit'),
      caption: `${t('profit.covered')} · ${money(r.covered)}`,
      color: colors[2],
      tone: style
    },
    {
      key: 'margin',
      value: percent(r.profit, r.covered),
      caption: `${t('profit.lossCount')} · ${r.losses}`,
      color: colors[3],
      tone: style
    }
  ]
})
const cash = computed(() => [
  [
    'recharge',
    Object.entries(props.report.recharges)
      .map(([code, n]) => (code === 'CNY' ? money(n) : `${code} ${n.toFixed(2)}`))
      .join(' · ') || money(0)
  ],
  ['grants', money(props.report.bonus)],
  ['wheel', money(props.report.wheel)]
])
const sorted = computed(() => props.report.groups.filter(known).sort((a, b) => b.profit - a.profit))
const ranked = computed(() => sorted.value.slice(0, 5))
const worst = computed(() =>
  sorted.value.length > 5 && sorted.value[sorted.value.length - 1].profit < 0
    ? sorted.value[sorted.value.length - 1]
    : null
)
const max = computed(() => Math.max(...ranked.value.map((r) => Math.abs(r.profit)), 1e-12))
const chart = computed(() => {
  const rows = new Map(props.report.trend.map((r) => [r.bucket, r]))
  const current = beijing()
  const labels = buckets(props.range).filter((d) =>
    d.length === 10 ? d <= current.slice(0, 10) : `${props.range.from}T${d}` <= current
  )
  return {
    labels: labels.map((d) => (d.length === 10 ? d.slice(5) : d)),
    datasets: (['revenue', 'cost', 'profit'] as const).map((key, i) => ({
      label: t(`profit.${key}`),
      borderColor: colors[i],
      backgroundColor: colors[i],
      pointRadius: labels.length > 31 ? 0 : 2,
      pointHoverRadius: 4,
      borderWidth: 2.3,
      tension: 0.2,
      data: labels.map((d) => {
        const r = rows.get(d)
        return !r ? 0 : key === 'revenue' || known(r) ? r[key] : null
      })
    }))
  }
})
const options: ChartOptions<'line'> = {
  responsive: true,
  maintainAspectRatio: false,
  animation: false,
  interaction: { mode: 'index', intersect: false },
  plugins: {
    legend: { display: false },
    tooltip: { callbacks: { label: (c) => `${c.dataset.label}  ${money(Number(c.raw))}` } }
  },
  scales: {
    x: { grid: { display: false }, ticks: { maxRotation: 0, maxTicksLimit: 7 } },
    y: { beginAtZero: true, grid: { color: 'rgba(128,143,168,.14)' }, ticks: { maxTicksLimit: 6 } }
  }
}
</script>
