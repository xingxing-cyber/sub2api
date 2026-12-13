<template>
  <section class="card p-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2>{{ t('profit.costs') }}</h2>
        <p class="hint mt-1">{{ t('profit.accountHint') }}</p>
      </div>
      <button
        class="btn btn-primary"
        :disabled="!selected.length || loading || selected.length > 2000"
        @click="edit(selected)"
      >
        {{ t('profit.batch', { n: selected.length }) }}
      </button>
    </div>
    <div class="my-4 flex flex-wrap items-center gap-3 text-sm">
      <input
        v-model.trim="query"
        type="search"
        class="input min-w-48 flex-1"
        :placeholder="t('profit.search')"
        :aria-label="t('profit.search')"
      />
      <select v-model="group" class="input !w-auto max-w-full" :aria-label="t('profit.group')">
        <option value="">{{ t('profit.allGroups') }}</option>
        <option v-for="[id, name] in groups" :key="id" :value="id">{{ name }}</option>
      </select>
      <select v-model="host" class="input !w-auto max-w-full" :aria-label="t('profit.host')">
        <option value="*">{{ t('profit.allHosts') }}</option>
        <option v-for="h in hosts" :key="h" :value="h">{{ h || t('profit.unknown') }}</option>
      </select>
      <label><input v-model="missing" type="checkbox" /> {{ t('profit.onlyMissing') }}</label>
      <label><input v-model="archived" type="checkbox" /> {{ t('profit.showArchived') }}</label>
    </div>
    <div class="hint mb-2 flex flex-wrap items-center gap-3">
      <label
        ><input
          type="checkbox"
          :checked="!!filtered.length && selected.length === filtered.length"
          :indeterminate="!!selected.length && selected.length < filtered.length"
          :disabled="loading || !filtered.length || filtered.length > 2000"
          @change="selectAll"
        />
        {{ t('profit.select') }} · {{ filtered.length }}</label
      >
      <span v-if="filtered.length > 2000">{{ t('profit.limit') }}</span>
      <button v-if="selected.length" class="link" @click="ids = []">{{ t('profit.reset') }}</button>
    </div>
    <div class="overflow-x-auto">
      <table>
        <thead>
          <tr>
            <th v-for="key in ['account', 'host', 'group', 'now', 'cost', 'effective', 'detail']" :key="key">
              {{ t(`profit.${key}`) }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="a in visible" :key="a.id">
            <td>
              <label class="flex items-center gap-2"
                ><input v-model="ids" :value="a.id" type="checkbox" :disabled="loading" /><span
                  class="max-w-52 truncate"
                  :title="a.name"
                  >#{{ a.id }} {{ a.name }}</span
                ><small v-if="a.archived">{{ t('profit.archived') }}</small></label
              >
            </td>
            <td>{{ a.host || '—' }}</td>
            <td>
              <div class="max-w-48 truncate" :title="Object.values(a.groups).join(' · ')">
                {{ Object.values(a.groups).join(' · ') || '—' }}
              </div>
            </td>
            <td>
              <div v-if="a.multiplier != null">{{ a.estimated ? '≈' : '' }}{{ Number(a.multiplier) }}×</div>
              <div v-if="a.image_price != null">{{ a.image_estimated ? '≈' : '' }}{{ perImage(a.image_price) }}</div>
              <span v-if="a.multiplier == null && a.image_price == null" class="thin">{{ t('profit.missing') }}</span>
            </td>
            <td>{{ periodCost.has(a.id) ? money(periodCost.get(a.id)!) : '—' }}</td>
            <td>
              <div v-if="a.multiplier != null && a.effective_at">{{ formatTime(a.effective_at) }}</div>
              <div v-if="a.image_price != null && a.image_effective_at">{{ formatTime(a.image_effective_at) }}</div>
              <span v-if="a.multiplier == null && a.image_price == null">—</span>
              <div v-if="a.next" class="hint">{{ t('profit.scheduled') }} {{ formatTime(a.next) }}</div>
            </td>
            <td>
              <button class="link mr-3" :disabled="loading" @click="edit([a])">{{ t('profit.edit') }}</button
              ><button class="link" :disabled="loading" @click="history(a)">{{ t('profit.history') }}</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="loading || !filtered.length" class="blank">
      {{ t(loading ? 'profit.loading' : 'profit.noAccounts') }}
    </p>
    <div v-if="filtered.length > size" class="paging">
      <button class="btn btn-secondary" :disabled="page === 1" @click="page--">{{ t('profit.prev') }}</button
      >{{ page }} / {{ Math.ceil(filtered.length / size)
      }}<button class="btn btn-secondary" :disabled="page * size >= filtered.length" @click="page++">
        {{ t('profit.next') }}
      </button>
    </div>
    <BaseDialog :show="!!past" :title="`${t('profit.history')} · ${past?.name || ''}`" @close="past = null">
      <p v-if="!rules.length" class="py-5 text-sm">
        {{ t(reading ? 'profit.loading' : 'profit.noHistory') }}
      </p>
      <div
        v-for="r in rules"
        :key="r.id"
        class="space-y-1 border-b border-gray-100 py-3 text-sm dark:border-dark-700"
        :class="{ 'opacity-60': r.superseded }"
      >
        <div class="flex items-center justify-between">
          <b>{{ t(r.mode === 'image' ? 'profit.byImage' : 'profit.byRate') }} · {{ rulePrice(r) }}</b
          ><span v-if="r.superseded">{{ t('profit.replaced') }}</span
          ><button v-else class="text-primary-600" @click="correct(r)">{{ t('profit.historyUse') }}</button>
        </div>
        <div>{{ t('profit.effective') }} · {{ formatTime(r.effective_at) }}</div>
        <p class="text-xs text-gray-500">
          {{ t('profit.actor') }} #{{ r.actor }} · {{ formatTime(r.created_at) }}
        </p>
        <p class="break-words">{{ r.note }}</p>
      </div>
    </BaseDialog>
    <BaseDialog
      :show="!!targets.length"
      :title="t('profit.editTitle')"
      :show-close-button="!saving"
      @close="close"
    >
      <form class="space-y-4 text-sm" @submit.prevent="save">
        <div>
          <b>{{ t('profit.selected', { n: targets.length }) }}</b>
          <p class="mt-1 max-h-24 overflow-y-auto break-words text-xs text-gray-500">
            {{ targets.map((a) => `#${a.id} ${a.name}`).join(' · ') }}
          </p>
        </div>
        <fieldset>
          <legend class="mb-2">{{ t('profit.mode') }}</legend>
          <div class="grid grid-cols-2 gap-3">
            <label v-for="method in methods" :key="method" class="flex cursor-pointer items-center gap-2 rounded-lg border p-3"
              :class="mode === method ? 'border-primary-500 bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300' : 'border-gray-200 dark:border-dark-600'">
              <input v-model="mode" type="radio" :value="method" name="purchase-mode" @change="resetValue" />
              {{ t(method === 'image' ? 'profit.byImage' : 'profit.byRate') }}
            </label>
          </div>
          <p class="hint mt-2">{{ t(mode === 'image' ? 'profit.imageHint' : 'profit.rateHint') }}</p>
        </fieldset>
        <label class="block"
          >{{ t('profit.effective')
          }}<input v-model="at" class="input mt-1" type="datetime-local" step="1" required
        /></label>
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('profit.ruleHint') }}</p>
        <label class="block"><input v-model="clear" type="checkbox" /> {{ t('profit.clear') }}</label>
        <template v-if="!clear">
          <label class="block"
            >{{ t(mode === 'image' ? 'profit.imagePrice' : 'profit.rate')
            }}<input
              v-model.trim="rate"
              class="input mt-1"
              type="text"
              inputmode="decimal"
              :placeholder="mode === 'image' ? '0.005' : '0.12'"
              required
          /></label>
          <p v-if="rate && !valid" class="text-rose-500">{{ t('profit.invalid') }}</p>
          <label class="block"
            ><input type="checkbox" v-model="estimated" /> {{ t('profit.estimated') }}</label
          >
        </template>
        <label class="block"
          >{{ t('profit.note') }}<input v-model.trim="note" class="input mt-1" maxlength="160"
        /></label>
        <div class="flex justify-end gap-3">
          <button type="button" class="btn btn-secondary" :disabled="saving" @click="close">
            {{ t('profit.cancel') }}</button
          ><button type="submit" class="btn btn-primary" :disabled="!valid || saving || !at">
            {{ t('profit.save') }}
          </button>
        </div>
      </form>
    </BaseDialog>
  </section>
</template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { profitAPI, type CostAccount, type CostRule, type CostMode, type ProfitReport } from '@/api/profit'
import { beijing, formatTime, known, money } from './metrics'
const props = defineProps<{ accounts: CostAccount[]; loading: boolean; report?: ProfitReport }>()
const emit = defineEmits<{ saved: []; saving: [value: boolean] }>()
const { t } = useI18n(),
  app = useAppStore()
const size = 30,
  page = ref(1),
  ids = ref<number[]>([])
const host = ref('*'),
  group = ref(''),
  query = ref(''),
  missing = ref(false),
  archived = ref(false)
const active = computed(() => props.accounts.filter((a) => archived.value || !a.archived))
const groups = computed(() => new Map(active.value.flatMap((a) => Object.entries(a.groups))))
const hosts = computed(() => [...new Set(active.value.map((a) => a.host))].sort())
const pendingIds = computed(() => new Set(props.report?.accounts.filter((r) => r.missing).map((r) => r.account_id)))
const filtered = computed(() =>
  active.value.filter(
    (a) =>
      (!missing.value || (a.multiplier == null && a.image_price == null) || pendingIds.value.has(a.id)) &&
      (!group.value || group.value in a.groups) &&
      (host.value === '*' || host.value === a.host) &&
      `${a.id} ${a.name} ${a.host}`.toLowerCase().includes(query.value.toLowerCase())
  )
)
const periodCost = computed(() => {
  const costs = new Map<number, number>()
  for (const r of props.report?.accounts || [])
    if (known(r)) costs.set(r.account_id, (costs.get(r.account_id) || 0) + r.cost)
  return costs
})
const visible = computed(() => filtered.value.slice((page.value - 1) * size, page.value * size))
const selected = computed(() => {
  const set = new Set(ids.value)
  return filtered.value.filter((a) => set.has(a.id))
})
watch(filtered, () => {
  page.value = 1
  ids.value = []
})
watch(archived, () => {
  group.value = ''
  host.value = '*'
})
function selectAll() {
  ids.value = selected.value.length === filtered.value.length ? [] : filtered.value.map((a) => a.id)
}
const targets = ref<CostAccount[]>([]),
  past = ref<CostAccount | null>(null),
  rules = ref<CostRule[]>([])
const methods: CostMode[] = ['multiplier', 'image']
const mode = ref<CostMode>('multiplier')
const perImage = (value: string) => t('profit.perImage', { price: Number(value) })
function rulePrice(r: CostRule) {
  const price = r.mode === 'image' ? r.image_price : r.multiplier
  if (!price) return t('profit.missing')
  return (r.estimated ? '≈' : '') + (r.mode === 'image' ? perImage(price) : Number(price) + '×')
}
const saving = ref(false),
  reading = ref(false),
  estimated = ref(false),
  clear = ref(false),
  at = ref(''),
  rate = ref(''),
  note = ref('')
const valid = computed(
  () =>
    clear.value ||
    (/^(0|[1-9]\d{0,4})(\.\d{1,8})?$/.test(rate.value) &&
      Number(rate.value) > 0 &&
      Number(rate.value) <= 10000)
)
async function history(a: CostAccount) {
  past.value = a
  rules.value = []
  reading.value = true
  try {
    const result = await profitAPI.history(a.id)
    if (past.value?.id === a.id) rules.value = result
  } catch {
    past.value = null
    app.showError(t('profit.error'))
  } finally {
    reading.value = false
  }
}
function edit(list: CostAccount[]) {
  targets.value = list
  at.value = beijing()
  mode.value = list.every((a) => a.image_price != null && a.multiplier == null) ? 'image' : 'multiplier'
  note.value = ''
  resetValue()
}
function resetValue() {
  rate.value = ''
  estimated.value = false
  clear.value = false
}
function correct(r: CostRule) {
  if (!past.value) return
  edit([past.value])
  past.value = null
  at.value = beijing(new Date(r.effective_at))
  estimated.value = r.estimated
  note.value = r.note
  mode.value = r.mode
  rate.value = r.image_price || r.multiplier || ''
  clear.value = !rate.value
}
function close() {
  if (!saving.value) targets.value = []
}
async function save() {
  if (!valid.value || saving.value || !targets.value.length) return
  saving.value = true
  emit('saving', true)
  try {
    await profitAPI.save({
      targets: targets.value.map(({ id, revision }) => ({ id, revision })),
      effective_at: new Date(at.value + '+08:00').toISOString(),
      mode: mode.value,
      multiplier: !clear.value && mode.value === 'multiplier' ? rate.value : '',
      image_price: !clear.value && mode.value === 'image' ? rate.value : '',
      clear: clear.value,
      estimated: !clear.value && estimated.value,
      note: note.value
    })
    targets.value = []
    ids.value = []
    app.showSuccess(t('profit.updated'))
    emit('saved')
  } catch {
    app.showError(t('profit.saveError'))
  } finally {
    saving.value = false
    emit('saving', false)
  }
}
</script>
