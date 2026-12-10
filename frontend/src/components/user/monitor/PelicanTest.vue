<template>
  <section class="mt-4 border-t border-gray-200/70 pt-3 dark:border-dark-700/60" :aria-label="t('channelMonitorV3.pelican.title')">
    <div v-if="models.length > 1" class="mb-3 grid grid-cols-2 gap-2" :aria-label="t('channelMonitorV3.pelican.models')">
      <button v-for="item in models" :key="item.model" type="button" class="min-w-0 rounded-lg border px-2 py-2 text-left" :class="item.model === selectedModel ? 'border-primary-500 bg-primary-50 dark:bg-primary-900/20' : 'border-gray-200 dark:border-dark-600'" :aria-pressed="item.model === selectedModel" @click="selectModel(item.model)">
        <span class="block truncate text-[10px] font-semibold text-gray-800 dark:text-gray-100">{{ item.model }}</span>
        <span class="mt-1 block text-[10px] text-gray-500 dark:text-gray-400">{{ t(`channelMonitorV3.pelican.states.${statusOf(item)}`) }}</span>
      </button>
    </div>
    <div class="flex gap-3">
      <button v-if="artwork?.html || artwork?.svg" type="button" class="relative h-16 w-20 shrink-0 self-start overflow-hidden rounded-xl border border-gray-200 bg-white dark:border-dark-700" :aria-label="t('channelMonitorV3.pelican.view')" @click="openHistory">
        <iframe v-if="artwork.html" :key="artwork.id" :srcdoc="staticPreview" :title="t('channelMonitorV3.pelican.artwork')" sandbox="" referrerpolicy="no-referrer" tabindex="-1" aria-hidden="true" loading="lazy" class="pointer-events-none absolute left-0 top-0 h-[640px] w-[800px] origin-top-left scale-[0.1] border-0" />
        <img v-else-if="artwork.svg" :src="svgImage(artwork.svg, true)" :alt="t('channelMonitorV3.pelican.artwork')" class="h-16 w-full object-contain" />
      </button>
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-center gap-2 text-xs font-semibold text-gray-800 dark:text-gray-100">
          {{ t('channelMonitorV3.pelican.title') }}
          <span class="rounded px-1.5 py-0.5 text-[10px]" :class="statusClass">{{ statusLabel }}</span>
        </div>
        <p class="mt-1 text-[10px] text-gray-500 dark:text-gray-400">{{ selectedModel }} · {{ scheduleLabel }}</p>
        <p v-if="artwork" class="mt-1 text-[10px] tabular-nums text-gray-500 dark:text-gray-400">{{ time(artwork.checked_at) }} · {{ (artwork.latency_ms / 1000).toFixed(1) }}s</p>
        <p v-if="isPrevious" class="mt-1 text-[10px] text-amber-700 dark:text-amber-400">{{ t('channelMonitorV3.pelican.previous') }}</p>
        <div class="mt-2 flex flex-wrap items-center gap-3">
          <button type="button" class="text-[11px] text-primary-600 hover:underline dark:text-primary-400" @click="openHistory">{{ t('channelMonitorV3.pelican.view') }} ↗</button>
          <button v-if="canRun && groupId" type="button" class="rounded-lg border border-primary-200 px-2.5 py-1 text-[11px] font-medium text-primary-700 disabled:cursor-wait disabled:opacity-50 dark:border-primary-800 dark:text-primary-300" :disabled="runDisabled" @click="testNow">{{ runLabel }}</button>
        </div>
        <p v-if="runError" role="alert" class="mt-1 text-xs text-red-600">{{ runError }}</p>
      </div>
    </div>
    <BaseDialog :show="opened" :title="`${groupName} · ${t('channelMonitorV3.pelican.title')}`" width="wide" :close-on-click-outside="true" @close="closeHistory">
      <div class="grid items-start gap-5 md:grid-cols-[minmax(0,1fr)_200px]">
        <div class="min-w-0 space-y-3">
          <div v-if="selected?.html || selected?.svg" class="overflow-hidden rounded-xl border border-gray-200 bg-white dark:border-dark-700">
            <iframe v-if="opened && selected.html" :key="selected.id" :srcdoc="animatedPreview" :title="t('channelMonitorV3.pelican.artwork')" sandbox="allow-scripts" referrerpolicy="no-referrer" class="h-[320px] w-full border-0 sm:h-[420px]" />
            <img v-else-if="selected.svg" :src="svgImage(selected.svg)" :alt="t('channelMonitorV3.pelican.artwork')" class="h-[320px] w-full object-contain sm:h-[420px]" />
          </div>
          <div v-else class="grid h-[320px] place-items-center rounded-xl bg-gray-50 p-8 text-center text-sm text-gray-500 dark:bg-dark-800 sm:h-[420px]">{{ selected ? recordLabel(selected) : t('channelMonitorV3.pelican.empty') }}</div>
          <p v-if="selected?.svg && !selected.html" class="text-[11px] text-gray-500">{{ t('channelMonitorV3.pelican.legacy') }}</p>
          <p class="text-[11px] leading-relaxed text-gray-400 dark:text-gray-500">{{ t('channelMonitorV3.pelican.notice') }}</p>
        </div>
        <aside class="min-w-0 space-y-4 border-t border-gray-100 pt-4 dark:border-dark-700 md:border-l md:border-t-0 md:pl-4 md:pt-0">
          <div v-if="models.length > 1" class="flex flex-wrap gap-1.5" :aria-label="t('channelMonitorV3.pelican.models')">
            <button v-for="item in models" :key="item.model" type="button" class="rounded-lg border px-2 py-1.5 text-[11px]" :class="item.model === selectedModel ? 'border-primary-500 bg-primary-50 text-primary-700 dark:bg-primary-900/20' : 'border-gray-200 text-gray-600 dark:border-dark-600 dark:text-gray-300'" :aria-pressed="item.model === selectedModel" @click="selectModel(item.model)">{{ item.model }}</button>
          </div>
          <div class="space-y-1.5 text-xs text-gray-500 dark:text-gray-400">
            <div class="font-medium text-gray-800 dark:text-gray-200">{{ selected ? recordLabel(selected) : statusLabel }}</div>
            <div class="tabular-nums">{{ selected ? time(selected.checked_at) : '—' }}</div>
            <div>{{ scheduleLabel }}<span v-if="selected?.latency_ms"> · {{ (selected.latency_ms / 1000).toFixed(1) }}s</span></div>
          </div>
          <button v-if="canRun && groupId" type="button" class="btn btn-secondary w-full !px-3 !py-2 text-xs disabled:opacity-50" :disabled="runDisabled" @click="testNow">{{ runLabel }}</button>
          <p v-if="runError" role="alert" class="text-xs text-red-600">{{ runError }}</p>
          <div class="space-y-2 border-t border-gray-100 pt-3 dark:border-dark-700">
            <div class="text-[11px] font-medium text-gray-500 dark:text-gray-400">{{ t('channelMonitorV3.pelican.history') }}</div>
            <p v-if="loading" role="status" class="text-xs text-gray-500">{{ t('common.loading') }}</p>
            <p v-if="error" role="alert" class="text-xs text-red-600">{{ t('channelMonitorV3.pelican.loadFailed') }}</p>
            <div class="flex max-h-48 flex-col gap-1.5 overflow-y-auto pr-1 md:max-h-[232px]" :aria-label="t('channelMonitorV3.pelican.history')">
              <button v-for="item in records" :key="item.id" type="button" class="rounded-lg border px-2.5 py-2 text-left text-[11px] leading-relaxed" :class="item.id === selected?.id ? 'border-primary-500 bg-primary-50 text-primary-700 dark:bg-primary-900/20' : 'border-gray-200 text-gray-600 dark:border-dark-600 dark:text-gray-300'" :aria-pressed="item.id === selected?.id" @click="selected = item">{{ time(item.checked_at) }} · {{ recordLabel(item) }}</button>
            </div>
          </div>
        </aside>
      </div>
    </BaseDialog>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DOMPurify from 'dompurify'
import { pelicanHTMLDocument, pelicanStaticHTMLDocument } from '@/utils/pelicanArtwork'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { getPelicanHistory, runPelicanNow, type PelicanRecord, type PelicanSummary } from '@/api/channelMonitorV2'

const props = defineProps<{ summary?: PelicanSummary; summaries?: PelicanSummary[]; groupId?: number; groupName: string; canRun?: boolean; historyLoader?: (id: number, signal?: AbortSignal, model?: string) => Promise<PelicanRecord[]> }>()
const { t } = useI18n()
const opened = ref(false)
const loading = ref(false)
const error = ref(false)
const records = ref<PelicanRecord[]>([])
const selected = ref<PelicanRecord | null>(null)
let controller: AbortController | null = null
const selectedModel = ref(props.summaries?.[0]?.model || props.summary?.model || 'gpt-6.2-sol')
const updated = ref<Record<string, PelicanSummary>>({})
const starting = ref(false)
const runningModel = ref<string | null>(null)
const runError = ref('')
let runController: AbortController | null = null
let runTimer: ReturnType<typeof setTimeout> | null = null
const models = computed(() => (props.summaries?.length ? props.summaries : props.summary ? [props.summary] : []).map(item => {
  const local = updated.value[item.model]
  if (!local) return item
  const localID = local.latest?.id || 0
  const remoteID = item.latest?.id || 0
  return localID > remoteID || (localID === remoteID && (local.latest?.status !== 'running' || item.latest?.status === 'running')) ? { ...local, interval_seconds: item.interval_seconds, auto_enabled: item.auto_enabled } : item
}))
const activeSummary = computed(() => models.value.find(item => item.model === selectedModel.value))
const artwork = computed(() => activeSummary.value?.artwork)
const staticPreview = computed(() => artwork.value?.html ? pelicanStaticHTMLDocument(artwork.value.html) : '')
const animatedPreview = computed(() => opened.value && selected.value?.html ? pelicanHTMLDocument(selected.value.html) : '')
const scheduleLabel = computed(() => activeSummary.value?.auto_enabled === false ? t('channelMonitorV3.pelican.autoPaused') : t('channelMonitorV3.pelican.everyHours', { hours: (activeSummary.value?.interval_seconds || 3600) / 3600 }))
function statusOf(summary?: PelicanSummary) {
  const latest = summary?.latest
  if (latest && summary?.auto_enabled !== false && Date.now() - Date.parse(latest.checked_at) > (summary?.interval_seconds || 3600) * 2000) return 'stale'
  return latest?.status || 'pending'
}
const status = computed(() => statusOf(activeSummary.value))
const runDisabled = computed(() => starting.value || runningModel.value !== null || status.value === 'running')
const runLabel = computed(() => starting.value ? t('channelMonitorV3.pelican.starting') : runningModel.value === selectedModel.value || status.value === 'running' ? t('channelMonitorV3.pelican.states.running') : t('channelMonitorV3.pelican.runNow'))
const statusLabel = computed(() => t(`channelMonitorV3.pelican.states.${status.value}`))
const statusClass = computed(() => status.value === 'success' ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300' : 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300')
const isPrevious = computed(() => artwork.value && activeSummary.value?.latest?.id !== artwork.value.id)
function time(value: string) { return new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false }).format(new Date(value)) }
function recordLabel(item: PelicanRecord) { return t(`channelMonitorV3.pelican.states.${item.status}`) }
const imageCache = new Map<string, string>()
function svgImage(svg: string, still = false) {
  const key = `${still ? 'static:' : 'animated:'}${svg}`
  const cached = imageCache.get(key)
  if (cached) return cached
  const clean = DOMPurify.sanitize(svg, { USE_PROFILES: { svg: true, svgFilters: false }, ADD_TAGS: ['animate', 'animateTransform', 'animateMotion', 'mpath'], ADD_ATTR: ['attributeName', 'attributeType', 'from', 'to', 'by', 'values', 'keyTimes', 'keySplines', 'keyPoints', 'calcMode', 'dur', 'begin', 'end', 'repeatCount', 'repeatDur', 'additive', 'accumulate', 'restart'], FORBID_TAGS: ['style', 'a', 'foreignObject', 'image', 'script', ...(still ? ['animate', 'animateTransform', 'animateMotion', 'set', 'discard', 'mpath'] : [])], FORBID_ATTR: ['style'] })
  // An image document is isolated from the app; never v-html model output.
  const result = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(clean)}`
  if (imageCache.size >= 25) imageCache.clear()
  imageCache.set(key, result)
  return result
}
async function openHistory() {
  if (opened.value) return
  opened.value = true
  await loadHistory()
}
async function selectModel(model: string) {
  if (selectedModel.value === model) return
  selectedModel.value = model
  if (opened.value) await loadHistory()
}
async function loadHistory() {
  controller?.abort()
  loading.value = false
  selected.value = artwork.value || activeSummary.value?.latest || null
  records.value = selected.value ? [selected.value] : []
  error.value = false
  if (!props.groupId) return
  const request = new AbortController()
  controller = request
  loading.value = true
  try {
    const result = await (props.historyLoader || getPelicanHistory)(props.groupId, request.signal, selectedModel.value)
    if (request.signal.aborted) return
    records.value = result
    selected.value = result.find(item => item.id === selected.value?.id) || result.find(item => item.status === 'success') || result[0] || null
  } catch {
    if (!request.signal.aborted) error.value = true
  } finally { if (controller === request) loading.value = false }
}
function closeHistory() { controller?.abort(); opened.value = false; loading.value = false }
async function testNow() {
  if (!props.canRun || !props.groupId || runDisabled.value) return
  const groupId = props.groupId
  const model = selectedModel.value
  controller?.abort()
  loading.value = false
  const request = new AbortController()
  runController = request
  starting.value = true
  runError.value = ''
  let started = false
  try {
    const run = await runPelicanNow(groupId, model, request.signal)
    started = true
    starting.value = false
    runningModel.value = model
    const previous = models.value.find(item => item.model === model)
    updated.value[model] = { ...previous, model, interval_seconds: previous?.interval_seconds || 3600, latest: { id: run.round_id, model, checked_at: new Date().toISOString(), status: 'running', latency_ms: 0 }, artwork: previous?.artwork || null }
    const deadline = Date.now() + 13 * 60_000
    while (!request.signal.aborted && Date.now() < deadline) {
      const history = await (props.historyLoader || getPelicanHistory)(groupId, request.signal, model)
      if (request.signal.aborted) return
      const current = history.find(item => item.id === run.round_id)
      if (current) {
        const artwork = history.find(item => item.status === 'success') || previous?.artwork || null
        updated.value[model] = { ...previous, model, interval_seconds: previous?.interval_seconds || 3600, latest: history[0] || current, artwork }
        if (opened.value && selectedModel.value === model) {
          records.value = history
          if (current.status !== 'running') selected.value = current.status === 'success' ? current : artwork || current
        }
        if (current.status !== 'running') return
      }
      await new Promise<void>(resolve => { runTimer = setTimeout(resolve, 3000) })
    }
    if (!request.signal.aborted) runError.value = t('channelMonitorV3.pelican.pollingFailed')
  } catch (e: unknown) {
    if (request.signal.aborted) return
    const code = (e as { response?: { status?: number } }).response?.status
    runError.value = t(`channelMonitorV3.pelican.${started ? 'pollingFailed' : code === 429 ? 'runCooldown' : code === 409 ? 'runBusy' : 'runFailed'}`)
  } finally {
    if (runController === request) { starting.value = false; runningModel.value = null }
  }
}
onBeforeUnmount(() => { controller?.abort(); runController?.abort(); if (runTimer) clearTimeout(runTimer); imageCache.clear() })
</script>
