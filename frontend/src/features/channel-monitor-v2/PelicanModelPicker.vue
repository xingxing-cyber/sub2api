<template>
  <div class="min-w-0 space-y-2">
    <div v-if="modelValue.length" class="flex flex-wrap gap-1.5">
      <button v-for="model in modelValue" :key="model" type="button" class="inline-flex max-w-full items-center gap-1.5 rounded-lg bg-primary-50 px-2 py-1 text-xs text-primary-700 dark:bg-primary-900/30 dark:text-primary-300" :title="model" :aria-label="t('channelMonitorV3.pelican.removeModel', { model })" @click="remove(model)">
        <span class="truncate">{{ model }}</span><span aria-hidden="true">×</span>
      </button>
    </div>
    <div class="flex gap-2">
      <input v-model="text" :list="listID" :placeholder="t('channelMonitorV3.pelican.modelHint')" :aria-label="t('channelMonitorV3.pelican.models')" class="input min-w-0 flex-1 !py-2 text-xs" autocomplete="off" :disabled="modelValue.length >= 6" @focus="loadOptions" @keydown.enter.prevent="add" />
      <datalist :id="listID"><option v-for="item in options" :key="item" :value="item" /></datalist>
      <button class="btn btn-secondary shrink-0 !px-3 !py-1 text-xs" type="button" :disabled="!valid" @click="add">{{ t('channelMonitorV3.pelican.addModel') }}</button>
    </div>
    <p v-if="text.trim() && !valid" class="text-xs text-amber-600">{{ t('channelMonitorV3.pelican.invalidModel') }}</p>
    <p v-if="required && !modelValue.length" class="text-xs text-amber-600">{{ t('channelMonitorV3.pelican.selectModel') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import { getModelsByPlatform } from '@/composables/useModelWhitelist'

const props = defineProps<{ modelValue: string[]; groupId?: number; required: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [models: string[]] }>()
const { t } = useI18n()
const listID = useId()
const text = ref('')
const candidates = ref<string[]>([])
let loaded = false
const validID = (id: string) => /^[a-zA-Z0-9][a-zA-Z0-9._:/+@-]{0,127}$/.test(id)
const options = computed(() => [...new Set([...candidates.value, ...getModelsByPlatform('openai')])].filter(id => validID(id) && !props.modelValue.includes(id)))
const valid = computed(() => props.modelValue.length < 6 && validID(text.value.trim()) && !props.modelValue.includes(text.value.trim()))
async function loadOptions() {
  if (loaded) return
  loaded = true
  try { candidates.value = await adminAPI.groups.getModelAllowlistCandidates(props.groupId || 0, 'openai') }
  catch { loaded = false } // Built-in suggestions and manual entry remain available.
}
function add() {
  if (!valid.value) return
  emit('update:modelValue', [...props.modelValue, text.value.trim()])
  text.value = ''
}
function remove(model: string) {
  emit('update:modelValue', props.modelValue.filter(id => id !== model))
}
</script>
