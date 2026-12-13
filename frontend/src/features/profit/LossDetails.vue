<template>
  <section class="card p-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2>{{ t('profit.losses') }}</h2>
      <div class="flex flex-wrap gap-2">
        <select
          v-model="group"
          class="input !w-auto max-w-full"
          :aria-label="t('profit.group')"
          @change="account = 0"
        >
          <option :value="-1">{{ t('profit.allGroups') }}</option>
          <option v-for="r in report.groups" :key="r.group_id" :value="r.group_id">
            {{ r.group_name || `#${r.group_id}` }}
          </option>
        </select>
        <select v-model="account" class="input !w-auto max-w-full" :aria-label="t('profit.account')">
          <option :value="0">{{ t('profit.allAccounts') }}</option>
          <option v-for="id in ids" :key="id" :value="id">#{{ id }} {{ names.get(id) }}</option>
        </select>
      </div>
    </div>
    <p class="hint my-3">{{ t('profit.lossHint') }}</p>
    <p v-if="loading || error || !rows.length" class="blank">
      {{ t(loading ? 'profit.loading' : error ? 'profit.error' : 'profit.noLoss') }}
    </p>
    <div v-else class="overflow-x-auto">
      <table>
        <thead>
          <tr>
            <th
              v-for="k in ['time', 'group', 'account', 'model', 'tier', 'revenue', 'cost', 'profit']"
              :key="k"
            >
              {{ t(`profit.${k}`) }}
            </th>
          </tr>
        </thead>
        <tbody>
          <template v-for="r in rows.slice(0, 50)" :key="r.id">
            <tr class="cursor-pointer" @click="open = open === r.id ? 0 : r.id">
              <td>
                <button :aria-expanded="open === r.id">
                  {{ open === r.id ? '▾' : '▸' }} {{ formatTime(r.created_at) }}
                </button>
              </td>
              <td>{{ groups.get(r.group_id) || `#${r.group_id}` }}</td>
              <td>#{{ r.account_id }} {{ names.get(r.account_id) }}</td>
              <td>{{ r.model }}</td>
              <td>{{ r.tier || '—' }}</td>
              <td>{{ money(r.revenue) }}</td>
              <td>{{ r.estimated ? '≈' : '' }}{{ money(r.cost) }}</td>
              <td class="negative">{{ money(r.profit) }}</td>
            </tr>
            <tr v-if="open === r.id" class="sub">
              <td colspan="8">
                <div class="grid grid-cols-3 gap-2 text-left">
                  <span
                    v-for="[k, v] in Object.entries({
                      log: r.id,
                      user: r.user_id,
                      upstream: r.upstream,
                      ...(r.image_price != null
                        ? { images: r.image_count, imagePrice: r.image_price, imageSale: Number((r.revenue / r.image_count).toFixed(8)) }
                        : { sale: r.rate, buyBase: money(r.base), rate: r.buy }),
                      io: `${r.input} / ${r.output}`,
                      cache: `${r.read} / ${r.write}`
                    })"
                    :key="k"
                    >{{ t(`profit.${k}`) }} · {{ v }}</span
                  >
                </div>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
    <div v-if="pages.length > 1 || rows.length > 50" class="paging">
      <button
        class="btn btn-secondary"
        :disabled="loading || pages.length < 2"
        @click="paginate(false)"
      >
        {{ t('profit.prev') }}</button
      >{{ pages.length
      }}<button
        class="btn btn-secondary"
        :disabled="loading || rows.length <= 50"
        @click="paginate(true)"
      >
        {{ t('profit.next') }}
      </button>
    </div>
  </section>
</template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { profitAPI, type Loss, type ProfitReport, type ProfitRange } from '@/api/profit'
import { money, formatTime } from './metrics'
const props = defineProps<{
  report: ProfitReport
  names: Map<number, string>
  range: ProfitRange
  initial: { group: number; account: number }
}>()
const { t } = useI18n()
const group = ref(props.initial.group),
  account = ref(props.initial.account),
  pages = ref([0]),
  open = ref(0)
const rows = ref<Loss[]>([]),
  loading = ref(false),
  error = ref(false)
const groups = computed(() => new Map(props.report.groups.map((g) => [g.group_id, g.group_name])))
const ids = computed(() => [
  ...new Set(
    props.report.accounts
      .filter((r) => group.value < 0 || group.value === r.group_id)
      .map((r) => r.account_id)
  )
])
let seq = 0
function paginate(next: boolean) {
  if (next) pages.value.push(rows.value[49].id)
  else pages.value.pop()
  void load()
}
async function load() {
  const current = ++seq
  open.value = 0
  rows.value = []
  error.value = false
  loading.value = true
  try {
    const result = await profitAPI.losses({
      ...props.range,
      group: group.value,
      account: account.value,
      before: pages.value[pages.value.length - 1]
    })
    if (current === seq) rows.value = result
  } catch {
    if (current === seq) error.value = true
  } finally {
    if (current === seq) loading.value = false
  }
}
watch(
  [group, account],
  () => {
    pages.value = [0]
    void load()
  },
  { immediate: true }
)
</script>
