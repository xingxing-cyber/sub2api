<template>
  <section class="card p-5">
    <h2>{{ t('profit.groups') }}</h2>
    <p class="hint mb-4 mt-1">{{ t('profit.expand') }}</p>
    <div class="overflow-x-auto">
      <table>
        <thead>
          <tr>
            <th
              v-for="key in [
                'group',
                'count',
                ...(report.total.image_requests ? ['images'] : []),
                'revenue',
                'pending',
                'average',
                'cost',
                'profit',
                'margin',
                'lossCount'
              ]"
              :key="key"
            >
              {{ t(`profit.${key}`) }}
            </th>
          </tr>
        </thead>
        <tbody>
          <template v-for="g in report.groups" :key="g.group_id">
            <tr
              v-for="r in expanded === g.group_id ? [g, ...(details.get(g.group_id) || [])] : [g]"
              :key="r.account_id"
              :class="{ sub: r.account_id }"
            >
              <td>
                <button
                  v-if="!r.account_id"
                  class="font-semibold"
                  :aria-expanded="expanded === g.group_id"
                  @click="expanded = expanded === g.group_id ? null : g.group_id"
                >
                  {{ expanded === g.group_id ? '▾' : '▸' }}
                  {{ g.group_name || (g.group_id ? `#${g.group_id}` : t('profit.noGroup')) }}
                </button>
                <span v-else class="pl-4">#{{ r.account_id }} {{ names.get(r.account_id) }}</span>
              </td>
              <td>{{ r.count.toLocaleString() }}</td>
              <td v-if="report.total.image_requests">{{ r.image_count ? r.image_count.toLocaleString() : '—' }}</td>
              <td>{{ money(r.revenue) }}</td>
              <td :class="{ thin: r.missing }">{{ money(r.pending) }}</td>
              <td>
                <template v-if="r.image_requests">
                  {{ r.image_requests === r.count && !r.missing && r.image_count
                    ? t('profit.perImage', { price: Number((r.cost / r.image_count).toFixed(8)) })
                    : '—' }}
                </template>
                <template v-else>{{ r.base > 0 ? Number((r.cost / r.base).toFixed(6)) + '×' : '—' }}</template>
              </td>
              <td>{{ amount(r, 'cost') }}</td>
              <td :class="tone(r.profit, r.covered)">{{ amount(r, 'profit') }}</td>
              <td :class="tone(r.profit, r.covered)">{{ percent(r.profit, r.covered) }}</td>
              <td>
                <button
                  v-if="r.losses"
                  class="negative underline underline-offset-4"
                  @click="emit('losses', g.group_id, r.account_id)"
                >
                  {{ r.losses }} ↗</button
                ><span v-else>—</span>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
    <p v-if="!report.groups.length" class="blank">{{ t('profit.empty') }}</p>
  </section>
</template>
<script setup lang="ts">
import { ref, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ProfitReport, Summary } from '@/api/profit'
import { money, amount, tone, percent } from './metrics'
const props = defineProps<{ report: ProfitReport; names: Map<number, string> }>()
const emit = defineEmits<{ losses: [group: number, account: number] }>()
const { t } = useI18n()
const expanded = ref<number | null>(null)
const details = computed(() => {
  const map = new Map<number, Summary[]>()
  for (const row of props.report.accounts) {
    if (!map.has(row.group_id)) map.set(row.group_id, [])
    map.get(row.group_id)!.push(row)
  }
  return map
})
</script>
