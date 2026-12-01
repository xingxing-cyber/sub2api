<template>
  <AppLayout>
    <div class="mx-auto max-w-5xl space-y-5">
      <section class="card p-5">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-3"><div><h2 class="text-lg font-semibold">{{ t('dailyWheel.admin.title') }}</h2><p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('dailyWheel.admin.description') }}</p></div><button class="btn btn-secondary" :disabled="loading || saving" @click="load">{{ t('dailyWheel.refresh') }}</button></div>
        <div v-if="!config" role="status">{{ loading ? t('common.loading') : t('dailyWheel.loadFailed') }}</div>
        <form v-else @submit.prevent="save">
          <fieldset :disabled="saving || loading" class="space-y-5">
            <label class="flex items-center gap-3"><input v-model="config.enabled" type="checkbox" class="h-4 w-4" /><span>{{ t('dailyWheel.admin.enabled') }}</span></label>
            <div class="grid gap-4 sm:grid-cols-3">
              <label class="block"><span class="input-label">{{ t('dailyWheel.admin.budget') }}</span><input v-model="config.daily_budget_usd" inputmode="decimal" type="text" class="input" required /></label>
              <div><span class="input-label">{{ t('dailyWheel.admin.spent') }}</span><p class="py-2 text-lg tabular-nums">${{ summary?.spent_usd }}</p></div>
              <div><span class="input-label">{{ t('dailyWheel.admin.draws') }}</span><p class="py-2 text-lg tabular-nums">{{ summary?.draw_count }} <span class="text-xs text-gray-500">{{ summary?.activity_date }}</span></p></div>
            </div>
            <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('dailyWheel.admin.budgetHelp') }}</p>
            <div class="overflow-x-auto">
              <table class="w-full text-left text-sm"><thead><tr class="border-b border-gray-200 dark:border-dark-700"><th class="p-2">{{ t('dailyWheel.admin.name') }}</th><th class="p-2">{{ t('dailyWheel.admin.amount') }}</th><th class="p-2">{{ t('dailyWheel.admin.probability') }}</th><th class="p-2"><span class="sr-only">{{ t('dailyWheel.admin.remove') }}</span></th></tr></thead>
                <tbody><tr v-for="prize in prizes" :key="prize.id" class="border-b border-gray-100 dark:border-dark-700"><td class="p-2"><input v-model="prize.name" class="input min-w-36" :aria-label="t('dailyWheel.admin.name')" maxlength="80" required /></td><td class="p-2"><input v-model="prize.amount_usd" class="input min-w-24" type="text" inputmode="decimal" :aria-label="t('dailyWheel.admin.amount')" required /></td><td class="p-2"><input v-model="prize.percent" class="input min-w-24" type="text" inputmode="decimal" :aria-label="t('dailyWheel.admin.probability')" required /></td><td class="p-2"><button type="button" class="btn btn-secondary" :disabled="prizes.length <= 1" @click="remove(prize.id)">{{ t('dailyWheel.admin.remove') }}</button></td></tr></tbody>
              </table>
            </div>
            <div class="flex flex-wrap items-center justify-between gap-3"><button type="button" class="btn btn-secondary" :disabled="prizes.length >= 12" @click="add">{{ t('dailyWheel.admin.add') }}</button><span class="text-sm" :class="probabilityTotal === 10000 ? 'text-emerald-600' : 'text-red-600'">{{ t('dailyWheel.admin.total', { value: probabilityTotal === null ? '—' : probabilityTotal / 100 }) }}</span></div>
            <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('dailyWheel.admin.rulesHelp') }}</p>
            <div v-if="validationError" role="alert" class="text-sm text-red-600">{{ validationError }}</div>
            <button type="submit" class="btn btn-primary" :disabled="Boolean(validationError) || saving">{{ saving ? t('dailyWheel.admin.saving') : t('dailyWheel.admin.save') }}</button>
          </fieldset>
        </form>
      </section>
      <section class="card p-5"><h3 class="mb-4 font-semibold">{{ t('dailyWheel.admin.records') }}</h3>
        <div v-if="!records.length" class="py-5 text-center text-sm text-gray-500">{{ t('dailyWheel.empty') }}</div>
        <div v-else class="overflow-x-auto"><table class="w-full text-left text-sm"><thead><tr><th class="p-2">{{ t('dailyWheel.admin.user') }}</th><th class="p-2">{{ t('dailyWheel.admin.name') }}</th><th class="p-2">{{ t('dailyWheel.admin.amount') }}</th><th class="p-2">{{ t('dailyWheel.admin.date') }}</th><th class="p-2">{{ t('dailyWheel.admin.version') }}</th></tr></thead><tbody><tr v-for="draw in records" :key="draw.id" class="border-t border-gray-100 dark:border-dark-700"><td class="p-2">#{{ draw.user_id }}</td><td class="p-2">{{ draw.prize_name }}</td><td class="p-2">${{ draw.amount_usd }}</td><td class="p-2">{{ formatDate(draw.created_at) }}</td><td class="p-2">{{ draw.config_version }}</td></tr></tbody></table></div>
        <div v-if="total > 20" class="mt-4 flex items-center justify-end gap-3"><button class="btn btn-secondary" :disabled="page === 1 || loading || saving" @click="loadRecords(page - 1)">{{ t('dailyWheel.previous') }}</button><span>{{ page }}</span><button class="btn btn-secondary" :disabled="page * 20 >= total || loading || saving" @click="loadRecords(page + 1)">{{ t('dailyWheel.next') }}</button></div>
      </section>
    </div>
  </AppLayout>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useAppStore } from '@/stores/app'
import { dailyWheelAPI, type WheelAdmin, type WheelConfig, type WheelDraw } from '@/api/dailyWheel'
import { validateWheelForm, percentToBPS } from '@/features/daily-wheel/config'
const { t, locale } = useI18n(), app = useAppStore()
const config = ref<WheelConfig | null>(null), summary = ref<WheelAdmin | null>(null)
const prizes = ref<Array<{ id: string; name: string; amount_usd: string; percent: string }>>([])
const records = ref<WheelDraw[]>([]), page = ref(1), total = ref(0), loading = ref(false), saving = ref(false)
let alive = true, nextID = 0
const probabilityTotal = computed(() => { const values = prizes.value.map(p => percentToBPS(p.percent)); return values.some(v => v === null) ? null : values.reduce<number>((sum, value) => sum + (value ?? 0), 0) })
const validationError = computed(() => { if (!config.value) return ''; const key = validateWheelForm(config.value, prizes.value); return key ? t(`dailyWheel.admin.${key}`) : '' })
const formatDate = (date: string) => new Intl.DateTimeFormat(locale.value, { timeZone: 'Asia/Shanghai', dateStyle: 'short', timeStyle: 'short' }).format(new Date(date))
async function loadRecords(next = 1) { try { const data = await dailyWheelAPI.adminHistory(next); if (!alive) return; records.value = data.items; total.value = data.total; page.value = next } catch { if (alive) app.showError(t('dailyWheel.historyFailed')) } }
async function load() { loading.value = true; try { const data = await dailyWheelAPI.admin(); if (!alive) return; summary.value = data; config.value = data.config; prizes.value = data.config.prizes.map(p => ({ ...p, percent: String(p.probability_bps / 100) })); await loadRecords(1) } catch { if (alive) app.showError(t('dailyWheel.loadFailed')) } finally { if (alive) loading.value = false } }
function add() { if (prizes.value.length >= 12) return; let id: string; do { id = `prize_${Date.now().toString(36)}_${++nextID}` } while (prizes.value.some(p => p.id === id)); prizes.value.push({ id, name: t('dailyWheel.admin.newPrize'), amount_usd: '0.01', percent: '1' }) }
function remove(id: string) { prizes.value = prizes.value.filter(p => p.id !== id) }
async function save() {
  if (!config.value || validationError.value || saving.value) return
  saving.value = true
  try { await dailyWheelAPI.update({ ...config.value, prizes: prizes.value.map(p => ({ id: p.id, name: p.name.trim(), amount_usd: p.amount_usd, probability_bps: percentToBPS(p.percent)! })) }); if (alive) { app.showSuccess(t('dailyWheel.admin.saved')); await load() } }
  catch (error) { if (alive) app.showError((error as { reason?: string }).reason === 'WHEEL_CONFIG_CHANGED' ? t('dailyWheel.errors.WHEEL_CONFIG_CHANGED') : t('dailyWheel.operationFailed')) }
  finally { if (alive) saving.value = false }
}
onMounted(() => { void load() }); onBeforeUnmount(() => { alive = false })
</script>
