<template>
  <section v-if="models.length" class="mt-4 border-t border-gray-200/70 pt-3 dark:border-dark-700/60" :aria-label="t('channelMonitorV3.pelican.title')">
    <select v-if="models.length > 2" :aria-label="t('channelMonitorV3.pelican.models')" class="input mb-3 !py-2 text-xs" :value="selectedModel" @change="selectModel(($event.target as HTMLSelectElement).value)">
      <option v-for="item in models" :key="item.model" :value="item.model">{{ item.model }} · {{ t(`channelMonitorV3.pelican.states.${statusOf(item)}`) }}</option>
    </select>
    <div v-else-if="models.length > 1" class="mb-3 grid grid-cols-2 gap-2" :aria-label="t('channelMonitorV3.pelican.models')">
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
        <p v-if="waiting" class="mt-1 text-[11px] tabular-nums text-amber-700 dark:text-amber-300">{{ waiting }}</p>
        <p v-if="artwork" class="mt-1 text-[10px] tabular-nums text-gray-500 dark:text-gray-400">{{ time(artwork.checked_at) }} · {{ (artwork.latency_ms / 1000).toFixed(1) }}s</p>
        <p v-if="isPrevious" class="mt-1 text-[10px] text-amber-700 dark:text-amber-400">{{ t('channelMonitorV3.pelican.previous') }}</p>
        <div class="mt-2 flex flex-wrap items-center gap-3">
          <button type="button" class="text-[11px] text-primary-600 hover:underline dark:text-primary-400" @click="openHistory">{{ t('channelMonitorV3.pelican.view') }} ↗</button>
          <button v-if="canRun && groupId" type="button" class="rounded-lg border border-primary-200 px-2.5 py-1 text-[11px] font-medium text-primary-700 disabled:cursor-wait disabled:opacity-50 dark:border-primary-800 dark:text-primary-300" :disabled="runDisabled" @click="testNow">{{ runLabel }}</button>
        </div>
        <p v-if="runError" role="alert" class="mt-1 text-xs text-red-600">{{ runError }}</p>
      </div>
    </div>
    <BaseDialog :show="opened" :title="`${groupName} · ${t('channelMonitorV3.pelican.title')}`" :width="expanded ? 'full' : 'wide'" :close-on-click-outside="true" @close="closeHistory">
      <div class="space-y-3">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <select v-if="models.length > 2" class="input min-w-0 !w-auto max-w-full !py-1.5 text-xs" :aria-label="t('channelMonitorV3.pelican.models')" :value="selectedModel" @change="selectModel(($event.target as HTMLSelectElement).value)">
            <option v-for="item in models" :key="item.model" :value="item.model">{{ item.model }}</option>
          </select>
          <div v-else-if="models.length === 2" class="flex min-w-0 max-w-full rounded-xl bg-gray-100 p-1 dark:bg-dark-900">
            <button v-for="item in models" :key="item.model" type="button" class="min-w-0 truncate rounded-lg px-3 py-1.5 text-xs font-medium" :class="item.model === selectedModel ? 'bg-white text-primary-700 shadow-sm dark:bg-dark-700 dark:text-primary-300' : 'text-gray-500 dark:text-gray-400'" :title="item.model" :aria-pressed="item.model === selectedModel" @click="selectModel(item.model)">{{ item.model }}</button>
          </div>
          <div v-else class="flex min-w-0 items-center gap-2">
            <span class="truncate text-sm font-semibold dark:text-gray-100">{{ selectedModel }}</span>
            <span v-if="selected" class="shrink-0 rounded-full px-2 py-1 text-[11px] font-medium" :class="selected.status === 'success' ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300' : 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'">{{ recordLabel(selected) }}</span>
          </div>
          <div class="flex items-center gap-3 text-xs">
            <span class="hidden text-gray-500 sm:inline">{{ scheduleLabel }}</span>
            <button v-if="canRun && groupId" type="button" class="btn btn-primary !rounded-lg !px-3 !py-2 text-xs" :disabled="runDisabled" @click="testNow">{{ runLabel }}</button>
            <button type="button" class="rounded-lg border border-gray-200 px-3 py-2 text-gray-600 hover:bg-gray-50 dark:border-dark-600 dark:text-gray-200 dark:hover:bg-dark-700" :aria-pressed="expanded" @click="expanded = !expanded">{{ t(expanded ? 'channelMonitorV3.pelican.shrink' : 'channelMonitorV3.pelican.enlarge') }}</button>
          </div>
        </div>
        <p v-if="runError" role="alert" class="text-xs text-red-600">{{ runError }}</p>
        <p v-if="waiting || (displayArt && selected?.id !== displayArt.id)" class="flex flex-wrap justify-between gap-2 text-xs tabular-nums text-amber-700 dark:text-amber-300">
          <span v-if="waiting">{{ waiting }}</span>
          <span v-if="displayArt && selected?.id !== displayArt.id">{{ t('channelMonitorV3.pelican.lastGood', { time: time(displayArt.checked_at) }) }}</span>
        </p>
        <div ref="stage" class="pelican-stage relative grid place-items-center overflow-hidden rounded-2xl border border-gray-200 bg-slate-50 dark:border-dark-700 dark:bg-dark-900" :class="{ 'is-expanded': expanded }">
          <iframe v-if="opened && displayArt?.html" :key="displayArt.id" @load="relayout" :srcdoc="animatedPreview" :title="t('channelMonitorV3.pelican.artwork')" sandbox="allow-scripts" referrerpolicy="no-referrer" class="absolute left-1/2 top-1/2 max-w-none border-0 bg-white" :style="frameStyle" />
          <img v-else-if="displayArt?.svg" :src="svgImage(displayArt.svg)" :alt="t('channelMonitorV3.pelican.artwork')" class="absolute inset-0 h-full w-full object-contain" />
          <p v-else class="p-5 text-center text-sm text-gray-500 dark:text-gray-400">{{ selected ? recordLabel(selected) : t('channelMonitorV3.pelican.empty') }}</p>
        </div>
        <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
          <h4 class="font-semibold text-gray-800 dark:text-gray-100">{{ t('channelMonitorV3.pelican.history') }} <span class="ml-1 font-normal text-gray-400">{{ t('channelMonitorV3.pelican.beijing') }}</span></h4>
          <span v-if="selected" class="tabular-nums text-gray-500 dark:text-gray-400">{{ time(selected.checked_at) }}<span v-if="selected.latency_ms"> · {{ (selected.latency_ms / 1000).toFixed(1) }}s</span></span>
        </div>
        <p v-if="loading" role="status" class="text-xs text-gray-500">{{ t('common.loading') }}</p>
        <p v-if="error" role="alert" class="text-xs text-red-600">{{ t('channelMonitorV3.pelican.loadFailed') }}</p>
        <div v-if="records.length" class="grid grid-cols-2 gap-2 sm:grid-cols-5" :aria-label="t('channelMonitorV3.pelican.history')">
          <button v-for="item in records.slice(0, 5)" :key="item.id" type="button" class="min-w-0 rounded-xl border px-3 py-2 text-left transition-colors last:odd:col-span-2 sm:last:odd:col-span-1" :class="item.id === selected?.id ? 'border-primary-500 bg-primary-50 text-primary-800 dark:bg-primary-900/30 dark:text-primary-200' : 'border-gray-200 text-gray-700 hover:border-primary-300 dark:border-dark-600 dark:text-gray-300'" :aria-pressed="item.id === selected?.id" @click="selected = item">
            <span class="block text-xs font-semibold tabular-nums">{{ time(item.checked_at) }}</span>
            <span class="mt-1 flex items-center gap-1.5 text-[11px]"><span class="h-1.5 w-1.5 shrink-0 rounded-full" :class="item.status === 'success' ? 'bg-emerald-500' : item.status === 'running' ? 'bg-amber-400' : 'bg-rose-400'" />{{ recordLabel(item) }}</span>
          </button>
        </div>
        <PelicanDetails v-if="canRun && selected?.details" :record="selected" />
        <p v-if="displayArt?.svg && !displayArt.html" class="text-[11px] text-gray-400">{{ t('channelMonitorV3.pelican.legacy') }}</p>
        <p class="text-[11px] leading-relaxed text-gray-500 dark:text-gray-400">{{ t('channelMonitorV3.pelican.notice') }}</p>
      </div>
    </BaseDialog>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useElementSize } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import DOMPurify from 'dompurify'
import { pelicanHTMLDocument, pelicanStaticHTMLDocument } from '@/utils/pelicanArtwork'
import PelicanDetails from './PelicanDetails.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { getPelicanHistory, runPelicanNow, type PelicanRecord, type PelicanSummary } from '@/api/channelMonitorV2'

const props = defineProps<{ summary?: PelicanSummary; summaries?: PelicanSummary[]; groupId?: number; groupName: string; canRun?: boolean; historyLoader?: (id: number, signal?: AbortSignal, model?: string) => Promise<PelicanRecord[]> }>()
const { t } = useI18n()
const opened = ref(false)
const expanded = ref(false)
const stage = ref<HTMLElement>()
const { width, height } = useElementSize(stage)
// Give the isolated document room for its own controls. Scale the whole viewport,
// without changing the artwork or reading its cross-origin document.
// The outer CSS scale may change while the frame stays exactly 809 x 680.
// Make the sandbox receive a real resize after its controls have been laid out.
const frameInset = ref(0)
let layoutFrame = 0
function relayout() {
  if (typeof requestAnimationFrame !== 'function') return
  cancelAnimationFrame(layoutFrame)
  frameInset.value = 0
  if (!opened.value || !displayArt.value?.html) return
  layoutFrame = requestAnimationFrame(() => {
    frameInset.value = 1
    layoutFrame = requestAnimationFrame(() => { frameInset.value = 0 })
  })
}
watch([width, height, expanded, opened], relayout, { flush: 'post' })
const frameStyle = computed(() => {
  const w = width.value || 800
  const h = height.value || 640
  const scale = expanded.value && w < 640 ? 1 : Math.min(1, w / 560, h / 680)
  const frameWidth = Math.min(w / scale, (h / scale) * 1.19)
  return { width: `${frameWidth}px`, height: `${h / scale - frameInset.value}px`, transform: `translate(-50%, -50%) scale(${scale})` }
})
const loading = ref(false)
const error = ref(false)
const records = ref<PelicanRecord[]>([])
const selected = ref<PelicanRecord | null>(null)
let controller: AbortController | null = null
const selectedModel = ref(props.summaries?.[0]?.model || props.summary?.model || '')
const updated = ref<Record<string, PelicanSummary>>(Object.create(null))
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
watch(() => models.value.map(item => item.model), ids => {
  if (ids.includes(selectedModel.value)) return
  controller?.abort()
  selectedModel.value = ids[0] || ''
  if (!ids.length) closeHistory()
  else if (opened.value) void loadHistory()
})
const activeSummary = computed(() => models.value.find(item => item.model === selectedModel.value))
const artwork = computed(() => activeSummary.value?.artwork)
const thumbnailHTML = computed(() => artwork.value?.html)
const staticPreview = computed(() => thumbnailHTML.value ? pelicanStaticHTMLDocument(thumbnailHTML.value) : '')
function hasArtwork(record: PelicanRecord) {
  return record.status === 'success' && !!(record.html || record.svg)
}
const displayArt = computed(() => {
  if (selected.value && hasArtwork(selected.value)) return selected.value
  return records.value.find(hasArtwork) || artwork.value
})
const animatedPreview = computed(() => opened.value && displayArt.value?.html ? pelicanHTMLDocument(displayArt.value.html) : '')
const now = ref(Date.now())
const runningSince = computed(() => {
  const latest = activeSummary.value?.latest
  return latest?.status === 'running' ? latest.checked_at : null
})
watch(runningSince, (since, _, onCleanup) => {
  if (!since) return
  now.value = Date.now()
  const timer = setInterval(() => { now.value = Date.now() }, 1000)
  onCleanup(() => clearInterval(timer))
}, { immediate: true })
const waiting = computed(() => {
  if (!runningSince.value) return ''
  const seconds = Math.max(0, Math.floor((now.value - Date.parse(runningSince.value)) / 1000))
  const pad = (n: number) => String(n).padStart(2, '0')
  return t('channelMonitorV3.pelican.waited', { time: `${pad(Math.floor(seconds / 60))}:${pad(seconds % 60)}` })
})
watch(() => [selectedModel.value, activeSummary.value?.latest?.id, activeSummary.value?.latest?.status] as const, ([model, id, state], [prevModel, prevID, prevState]) => {
  if (opened.value && model === prevModel && runningModel.value !== model && (id !== prevID || state !== prevState)) void loadHistory()
})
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
  runError.value = ''
  selectedModel.value = model
  if (opened.value) await loadHistory()
}
async function loadHistory() {
  controller?.abort()
  loading.value = false
  selected.value = activeSummary.value?.latest || artwork.value || null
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
    selected.value = result.find(item => item.id === selected.value?.id) || result[0] || null
  } catch {
    if (!request.signal.aborted) error.value = true
  } finally { if (controller === request) loading.value = false }
}
function closeHistory() { controller?.abort(); opened.value = false; expanded.value = false; loading.value = false; records.value = []; selected.value = null }
async function testNow() {
  if (!props.canRun || !props.groupId || !activeSummary.value || runDisabled.value) return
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
    const deadline = Date.now() + (run.poll_seconds ?? 26 * 60) * 1000
    while (!request.signal.aborted && Date.now() < deadline) {
      const history = await (props.historyLoader || getPelicanHistory)(groupId, request.signal, model)
      if (request.signal.aborted) return
      const current = history.find(item => item.id === run.round_id)
      if (current) {
        const artwork = history.find(hasArtwork) || previous?.artwork || null
        updated.value[model] = { ...previous, model, interval_seconds: previous?.interval_seconds || 3600, latest: history[0] || current, artwork }
        if (opened.value && selectedModel.value === model) {
          records.value = history
          if (selected.value?.id === run.round_id || !selected.value || selected.value.id === previous?.latest?.id) selected.value = current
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
onBeforeUnmount(() => { if (layoutFrame) cancelAnimationFrame(layoutFrame); controller?.abort(); runController?.abort(); if (runTimer) clearTimeout(runTimer); imageCache.clear() })
</script>

<style scoped>
.pelican-stage { height: clamp(250px, calc(90dvh - 286px), 610px); }
.pelican-stage.is-expanded { height: min(68dvh, 820px); }
@media (max-width: 639px) {
  .pelican-stage { height: min(88vw, 47dvh); }
  .pelican-stage.is-expanded { height: 62dvh; }
}
</style>
