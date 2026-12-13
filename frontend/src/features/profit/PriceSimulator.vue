<template>
  <section class="card space-y-5 p-5">
    <div>
      <h2>{{ t('profit.simulate') }}</h2>
      <p class="hint mt-1">{{ t(mixed ? 'profit.mixed' : image ? 'profit.simImage' : 'profit.simHint') }}</p>
    </div>
    <p v-if="!row" class="blank">{{ t('profit.empty') }}</p>
    <template v-else>
      <div class="grid gap-4 text-sm md:grid-cols-3">
        <label
          >{{ t('profit.group')
          }}<select class="input mt-2" v-model="id">
            <option v-for="g in groups" :key="g.group_id" :value="g.group_id">
              {{ g.group_name || `#${g.group_id}` }}
            </option>
          </select></label
        >
        <label v-if="!mixed"
          >{{ t(image ? 'profit.imageSale' : 'profit.sale')
          }}<input
            type="number"
            :step="image ? 0.00000001 : 0.0001"
            :min="image ? 0.00000001 : 0.0001"
            max="10000"
            class="input mt-2"
            v-model.number="rate"
        /></label>
        <label v-if="!mixed"
          >{{ t('profit.target')
          }}<input type="number" step="0.1" min="0" max="99.99" class="input mt-2" v-model.number="target"
        /></label>
      </div>
      <div v-if="result" class="space-y-5">
        <div class="grid gap-3 sm:grid-cols-3">
          <div
            v-for="[key, value] in [
              image ? ['images', row.image_count.toLocaleString()] : ['base', money(row.base)],
              [image ? 'imageFloor' : 'floor', formatSale(result.floor)],
              ['change', money(result.profit - row.profit)]
            ]"
            :key="key"
            class="rounded-xl bg-primary-50 p-4 dark:bg-primary-900/20"
          >
            <p class="hint">{{ t(`profit.${key}`) }}</p>
            <b class="mt-1 block text-xl">{{ value }}</b>
          </div>
        </div>
        <div class="overflow-x-auto">
          <table>
            <thead>
              <tr>
                <th v-for="k in ['compare', image ? 'imageSale' : 'sale', 'revenue', 'cost', 'profit', 'margin']" :key="k">
                  {{ t(`profit.${k}`) }}
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="r in scenarios" :key="r.label">
                <td>{{ t(image && r.label === 'floor' ? 'profit.imageFloor' : `profit.${r.label}`) }}</td>
                <td>{{ formatSale(r.rate) }}</td>
                <td>{{ money(r.revenue) }}</td>
                <td>{{ money(row.cost) }}</td>
                <td :class="tone(r.profit, r.revenue)">{{ money(r.profit) }}</td>
                <td>{{ percent(r.profit, r.revenue) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
      <p v-else-if="!mixed" class="thin text-sm">{{ t(row.missing ? 'profit.simMissing' : 'profit.simInvalid') }}</p>
    </template>
  </section>
</template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Summary } from '@/api/profit'
import { saleUnits, simulate, percent, money, tone } from './metrics'
const props = defineProps<{ groups: Summary[] }>()
const { t } = useI18n()
const id = ref(props.groups[0]?.group_id),
  rate = ref<number | ''>(0.15),
  target = ref<number | ''>(10)
const row = computed(() => props.groups.find((r) => r.group_id === id.value))
const image = computed(() => !!row.value?.image_requests && row.value.image_requests === row.value.count)
const mixed = computed(() => !!row.value?.image_requests && !image.value)
const formatSale = (value: number | '') => image.value ? t('profit.perImage', { price: value }) : value + '×'
watch(
  row,
  (r) => {
    if (r && saleUnits(r)) rate.value = Number((r.covered / saleUnits(r)).toFixed(image.value ? 8 : 6))
  },
  { immediate: true }
)
const result = computed(() =>
  row.value && target.value !== '' && rate.value !== '' ? simulate(row.value, rate.value, target.value) : null
)
const scenarios = computed(() => {
  const r = row.value,
    s = result.value
  if (!r || !s) return []
  const minimumRevenue = s.floor * saleUnits(r)
  return [
    { label: 'current', rate: Number((r.revenue / saleUnits(r)).toFixed(image.value ? 8 : 6)), revenue: r.revenue, profit: r.profit },
    { label: 'planned', rate: rate.value, revenue: s.revenue, profit: s.profit },
    { label: 'floor', rate: s.floor, revenue: minimumRevenue, profit: minimumRevenue - r.cost }
  ]
})
</script>
