<template>
  <AppLayout>
    <div class="profit-page space-y-4">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <nav class="profit-tabs" :aria-label="t('profit.title')">
          <button v-for="key in tabs" :key="key" :aria-pressed="tab === key" @click="tab = key">
            {{ t(`profit.${key}`) }}
          </button>
        </nav>
        <div class="flex items-center gap-2">
          <select v-model="preset" class="input !w-auto" :aria-label="t('profit.time')">
            <option v-for="key in [...presets, 'custom']" :key="key" :value="key">
              {{ t(`profit.${key}`) }}
            </option>
          </select>
          <button class="btn btn-secondary" :disabled="loading || saving" @click="refresh">
            {{ t('profit.refresh') }}
          </button>
        </div>
      </header>
      <div class="flex flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-gray-400">
        <span>{{ t('profit.time') }}</span>
        <template v-if="preset === 'custom'"
          ><input v-model="custom.from" type="date" class="input !w-auto" :aria-label="t('profit.from')" /> —
          <input v-model="custom.to" type="date" class="input !w-auto" :aria-label="t('profit.to')"
        /></template>
        <span v-else>{{ range.from }} — {{ range.to }}</span>
        <span v-if="report" class="ml-auto">{{
          t('profit.coverage', {
            known: report.total.count - report.total.missing,
            total: report.total.count,
            estimate: report.total.estimated
          })
        }}</span>
      </div>
      <p v-if="accountError" role="alert" class="negative">{{ t('profit.error') }}</p>
      <p v-else-if="!valid" role="alert" class="negative">{{ t('profit.rangeError') }}</p>
      <CostEditor
        v-else-if="tab === 'costs'"
        :accounts="accounts"
        :report="report"
        :loading="loadingAccounts"
        @saved="refresh"
        @saving="saving = $event"
      />
      <p v-else-if="error" role="alert" class="negative">{{ t('profit.error') }}</p>
      <p v-else-if="!report || loadingAccounts" class="card p-10 text-center text-sm" role="status">
        {{ t('profit.loading') }}
      </p>
      <template v-else>
        <div
          v-if="report.total.missing || unpriced"
          class="flex flex-wrap items-center gap-2 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-900 dark:border-amber-800 dark:bg-amber-900/20 dark:text-amber-200"
        >
          <span>{{
            report.total.missing
              ? t('profit.warning', { count: report.total.missing, money: money(report.total.pending) })
              : t('profit.unpriced', { n: unpriced })
          }}</span>
          <button class="ml-auto font-semibold underline underline-offset-4" @click="tab = 'costs'">
            {{ t('profit.setup') }} →
          </button>
        </div>
        <ProfitOverview v-if="tab === 'overview'" :report="report" :range="range" @groups="tab = 'groups'" />
        <GroupProfits v-else-if="tab === 'groups'" :report="report" :names="names" @losses="openLosses" />
        <LossDetails
          v-else-if="tab === 'losses'"
          :key="version"
          :range="range"
          :report="report"
          :names="names"
          :initial="lossFilter"
        />
        <PriceSimulator v-else :groups="report.groups" />
        <p class="hint">{{ t('profit.basis') }}</p>
      </template>
    </div>
  </AppLayout>
</template>
<script setup lang="ts">
import { computed, ref, watch, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import { profitAPI, type CostAccount, type ProfitReport } from '@/api/profit'
import { day, period, money, presets, type Preset } from '@/features/profit/metrics'
import ProfitOverview from '@/features/profit/ProfitOverview.vue'
import GroupProfits from '@/features/profit/GroupProfits.vue'
import CostEditor from '@/features/profit/CostEditor.vue'
import LossDetails from '@/features/profit/LossDetails.vue'
import PriceSimulator from '@/features/profit/PriceSimulator.vue'
import '@/features/profit/profit.css'

const { t } = useI18n()
const tabs = ['overview', 'groups', 'costs', 'losses', 'simulate'] as const
const tab = ref<(typeof tabs)[number]>('overview')
const preset = ref<Preset | 'custom'>('today')
const custom = ref(period('week'))
const now = ref(new Date())
const range = computed(() =>
  preset.value === 'custom' ? { ...custom.value } : period(preset.value, now.value)
)
const valid = computed(() => {
  const span = Date.parse(range.value.to) - Date.parse(range.value.from)
  return span >= 0 && span < 92 * day
})
const version = ref(0),
  error = ref(false),
  accountError = ref(false),
  saving = ref(false)
const loadingAccounts = ref(false),
  loadingReport = ref(false)
const loading = computed(() => loadingAccounts.value || loadingReport.value)
const report = ref<ProfitReport>(),
  accounts = ref<CostAccount[]>([])
const names = computed(() => new Map(accounts.value.map((a) => [a.id, a.name])))
const unpriced = computed(() => accounts.value.filter((a) => !a.archived && a.multiplier == null && a.image_price == null).length)
const lossFilter = ref({ group: -1, account: 0 })
function openLosses(group: number, account: number) {
  lossFilter.value = { group, account }
  tab.value = 'losses'
}
watch(tab, (_, old) => {
  if (old === 'losses') lossFilter.value = { group: -1, account: 0 }
})
let generation = 0
watch([range, version], async () => {
  const id = ++generation
  report.value = undefined
  error.value = false
  loadingReport.value = valid.value
  if (!valid.value) return
  try {
    const result = await profitAPI.report(range.value)
    if (generation === id) report.value = result
  } catch {
    if (generation === id) error.value = true
  } finally {
    if (generation === id) loadingReport.value = false
  }
})
async function refresh() {
  now.value = new Date()
  version.value++
  accountError.value = false
  loadingAccounts.value = true
  try {
    accounts.value = await profitAPI.accounts()
  } catch {
    accountError.value = true
  } finally {
    loadingAccounts.value = false
  }
}
onMounted(refresh)
onUnmounted(() => {
  generation++
})
</script>
