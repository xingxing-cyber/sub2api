<template>
  <section class="card overflow-hidden !rounded-3xl !border-0 shadow-sm ring-1 ring-gray-900/5 dark:!bg-dark-800 dark:ring-dark-700" :aria-label="t('channelMonitorV3.pelican.settingsTitle')">
    <div class="card-header flex items-center justify-between gap-3 !py-4">
      <div>
        <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('channelMonitorV3.pelican.settingsTitle') }}</h3>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('channelMonitorV3.pelican.settingsHint') }}</p>
      </div>
      <Toggle :model-value="config.enabled" :aria-label="t('channelMonitorV3.pelican.autoToggle')" @update:model-value="setConfig({ enabled: $event })" />
    </div>
    <div class="space-y-4 px-5 py-4">
      <div class="grid items-start gap-4 sm:grid-cols-2">
        <label class="space-y-1.5 text-xs text-gray-600 dark:text-gray-300">
          <span>{{ t('channelMonitorV3.pelican.defaultInterval') }}</span>
          <select class="input" :value="config.interval_minutes" @change="setConfig({ interval_minutes: Number(($event.target as HTMLSelectElement).value) })">
            <option v-for="minutes in intervals" :key="minutes" :value="minutes">{{ intervalLabel(minutes) }}</option>
          </select>
        </label>
        <fieldset class="min-w-0 space-y-2">
          <legend class="text-xs text-gray-600 dark:text-gray-300">{{ t('channelMonitorV3.pelican.defaultModels') }}</legend>
          <PelicanModelPicker :model-value="config.models" :required="config.enabled" @update:model-value="setConfig({ models: $event })" />
        </fieldset>
      </div>
      <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <label v-for="field in pelicanFields" :key="field.key" class="space-y-1.5 text-xs text-gray-600 dark:text-gray-300">
          <span>{{ t(`channelMonitorV3.pelican.${field.label}`) }}</span>
          <input class="input" type="number" min="1" :max="field.max" step="1" :name="field.key"
            :value="config[field.key] ?? pelicanDefaults[field.key]"
            @input="setConfig({ [field.key]: ($event.target as HTMLInputElement).valueAsNumber })" />
        </label>
        <label class="space-y-1.5 text-xs text-gray-600 dark:text-gray-300">
          <span>{{ t('channelMonitorV3.pelican.effort') }}</span>
          <select class="input" :value="config.reasoning_effort ?? pelicanDefaults.reasoning_effort"
            @change="setConfig({ reasoning_effort: ($event.target as HTMLSelectElement).value as PelicanConfig['reasoning_effort'] })">
            <option v-for="effort in ['low', 'medium', 'high', 'xhigh']" :key="effort" :value="effort">{{ effort }}</option>
          </select>
        </label>
      </div>
      <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
        <p :class="validPelicanLimits(config) ? 'text-gray-500' : 'text-red-600'">{{ t('channelMonitorV3.pelican.limitHint') }}</p>
        <button class="text-primary-600" type="button" @click="setConfig(pelicanDefaults)">{{ t('channelMonitorV3.pelican.resetLimits') }}</button>
      </div>
      <div v-if="canEditPrompt && defaultPrompt" class="space-y-2">
        <div class="flex items-center justify-between gap-3 text-xs">
          <label for="pelican-prompt" class="font-medium text-gray-700 dark:text-gray-200">{{ t('channelMonitorV3.pelican.prompt') }}</label>
          <button type="button" class="text-primary-600 disabled:opacity-50" :disabled="prompt === defaultPrompt" @click="setConfig({ prompt: defaultPrompt })">{{ t('channelMonitorV3.pelican.restorePrompt') }}</button>
        </div>
        <textarea id="pelican-prompt" class="input min-h-36 resize-y text-sm leading-relaxed" rows="6" maxlength="6000" :value="prompt" @input="setConfig({ prompt: ($event.target as HTMLTextAreaElement).value })" />
        <div class="flex justify-between gap-2 text-xs text-gray-500"><span :class="{ 'text-amber-600': !prompt.trim() }">{{ t('channelMonitorV3.pelican.promptHint') }}</span><span class="tabular-nums">{{ prompt.length }}/6000</span></div>
      </div>
      <p class="rounded-xl bg-gray-50 px-3 py-2 text-xs leading-relaxed text-gray-500 dark:bg-dark-900 dark:text-gray-400">{{ t('channelMonitorV3.pelican.costHint') }}</p>
    </div>
    <div class="max-h-[420px] divide-y divide-gray-100 overflow-y-auto border-t border-gray-100 dark:divide-dark-700 dark:border-dark-700">
      <div v-for="group in groups" :key="group.id" class="space-y-3 px-5 py-4" :data-pelican-group="group.id">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="min-w-0 text-sm font-medium text-gray-800 dark:text-gray-100">{{ group.name }} <span class="text-xs font-normal text-gray-400">#{{ group.id }}</span></div>
          <label class="inline-flex items-center gap-2 text-xs text-gray-500 dark:text-gray-400">
            <input type="checkbox" :checked="!!override(group.id)" @change="toggleOverride(group.id)">
            {{ t('channelMonitorV3.pelican.customRule') }}
          </label>
        </div>
        <div v-if="override(group.id)" class="flex flex-wrap items-center gap-4">
          <label class="inline-flex items-center gap-2 text-xs text-gray-600 dark:text-gray-300">
            <input type="checkbox" :checked="override(group.id)!.enabled" @change="setRule(group.id, { enabled: ($event.target as HTMLInputElement).checked })">
            {{ t('channelMonitorV3.pelican.autoToggle') }}
          </label>
          <select class="input !w-auto !py-1.5 text-xs" :aria-label="`${group.name} ${t('channelMonitorV3.pelican.defaultInterval')}`" :value="override(group.id)!.interval_minutes" @change="setRule(group.id, { interval_minutes: Number(($event.target as HTMLSelectElement).value) })">
            <option v-for="minutes in intervals" :key="minutes" :value="minutes">{{ intervalLabel(minutes) }}</option>
          </select>
          <PelicanModelPicker class="w-full sm:min-w-64 sm:flex-1" :group-id="group.id" :model-value="override(group.id)!.models" :required="override(group.id)!.enabled" @update:model-value="setRule(group.id, { models: $event })" />
        </div>
        <p v-else class="break-words text-xs text-gray-400">{{ t('channelMonitorV3.pelican.inheritRule') }} · {{ intervalLabel(config.interval_minutes) }} · {{ config.models.join(' / ') }}</p>
      </div>
      <p v-if="!groups.length" class="px-5 py-4 text-xs text-gray-500">{{ t('channelMonitorV3.pelican.noGroups') }}</p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import PelicanModelPicker from './PelicanModelPicker.vue'
import { pelicanDefaults, pelicanFields, validPelicanLimits } from './pelicanLimits'
import Toggle from '@/components/common/Toggle.vue'
import type { PelicanConfig, PelicanRule } from '@/api/channelMonitorV2'

const props = defineProps<{ modelValue?: PelicanConfig; canEditPrompt?: boolean; defaultPrompt?: string; groups: { id: number; name: string }[] }>()
const emit = defineEmits<{ 'update:modelValue': [value: PelicanConfig] }>()
const { t } = useI18n()
const prompt = computed(() => config.value.prompt ?? props.defaultPrompt ?? '')
const intervals = [60, 120, 240, 360, 720, 1440]
const config = computed<PelicanConfig>(() => props.modelValue ? { ...props.modelValue, groups: props.modelValue.groups || [] } : { enabled: false, interval_minutes: 60, models: [], groups: [] })
function intervalLabel(minutes: number) { return t('channelMonitorV3.pelican.everyHours', { hours: minutes / 60 }) }
function setConfig(patch: Partial<PelicanConfig>) { emit('update:modelValue', { ...config.value, ...patch }) }
function override(id: number) { return config.value.groups.find(rule => rule.group_id === id) }
function toggleOverride(id: number) {
  const rules = config.value.groups.filter(rule => rule.group_id !== id)
  if (!override(id)) rules.push({ group_id: id, enabled: true, interval_minutes: config.value.interval_minutes, models: [...config.value.models] })
  setConfig({ groups: rules })
}
function setRule(id: number, patch: Partial<PelicanRule>) { setConfig({ groups: config.value.groups.map(rule => rule.group_id === id ? { ...rule, ...patch } : rule) }) }
</script>
