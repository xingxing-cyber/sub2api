<template>
  <div class="daily-wheel">
    <header class="wheel-heading">
      <div><div class="wheel-eyebrow">A LITTLE LUCK, EVERY DAY</div><h2>{{ t('dailyWheel.heading') }}</h2><p>{{ t('dailyWheel.subtitle') }}</p></div>
      <div class="wheel-chance"><Icon name="clock" size="md" /><div>{{ t('dailyWheel.remaining') }}<strong>{{ status?.available ? 1 : 0 }} <small>{{ t('dailyWheel.times') }}</small></strong></div></div>
    </header>
    <div v-if="loading && !status" class="card p-8 text-center" role="status">{{ t('common.loading') }}</div>
    <div v-else-if="!status" class="card p-8 text-center"><p>{{ t('dailyWheel.loadFailed') }}</p><button class="btn btn-secondary mt-4" @click="refresh">{{ t('dailyWheel.retry') }}</button></div>
    <section v-else class="wheel-card">
      <div class="wheel-stage">
        <div class="wheel-status"><span />{{ statusText }}</div>
        <div class="wheel-shell">
          <div class="wheel-orbit" /><div class="wheel-pointer" aria-hidden="true" />
          <div class="wheel-rim"><div class="wheel-disc" :style="{ background: wheelGradient(sectors.length), transform: `rotate(${rotation}deg)`, transitionDuration: `${animationDuration}ms` }" aria-hidden="true">
            <div v-for="(prize, index) in sectors" :key="`${prize.id}-${index}`" class="wheel-label" :class="{ 'wheel-label-many': sectors.length > 8 }" :style="labelPosition(index)"><b>${{ prize.amount_usd }}</b><small v-if="sectors.length <= 8">{{ t('dailyWheel.credit') }}</small></div>
          </div></div>
          <button class="wheel-trigger" :disabled="busy || !status.available || expired || loading" @click="spin"><Icon name="gift" size="md" /><b>{{ busy ? t('dailyWheel.spinning') : status.today ? t('dailyWheel.claimed') : t('dailyWheel.spin') }}</b><small>{{ t('dailyWheel.onceDaily') }}</small></button>
        </div>
        <div class="wheel-result" role="status" aria-live="polite">{{ result ? t('dailyWheel.won', { amount: result.amount_usd }) : t('dailyWheel.everySpin') }}</div>
        <p class="wheel-fine">{{ t('dailyWheel.sectorNotice') }}</p>
      </div>
      <div class="wheel-info"><div class="wheel-info-heading"><h3>{{ t('dailyWheel.prizes') }}</h3><span>{{ t('dailyWheel.probabilities') }}</span></div>
        <div v-for="(prize, index) in status.prizes" :key="prize.id" class="wheel-prize" :class="{ 'wheel-prize-won': result?.prize_id === prize.id }"><span class="wheel-number">{{ String(index + 1).padStart(2, '0') }}</span><div><strong>{{ prize.name }}</strong><small>{{ t('dailyWheel.probability', { value: prize.probability_bps / 100 }) }}</small></div><b>${{ prize.amount_usd }}</b></div>
        <div class="wheel-rules"><p><Icon name="clock" size="sm" />{{ t('dailyWheel.resetRule') }}</p><p><Icon name="dollar" size="sm" />{{ t('dailyWheel.creditRule') }}</p></div>
        <button v-if="expired || (!status.available && !status.today)" class="btn btn-secondary mt-4" :disabled="busy || loading" @click="refresh">{{ t('dailyWheel.refresh') }}</button>
      </div>
    </section>
    <section class="wheel-history"><div class="wheel-history-heading"><h3>{{ t('dailyWheel.history') }}</h3><span>{{ t('dailyWheel.historyTotal', { count: total }) }}</span></div>
      <div v-if="!history.length" class="wheel-empty"><Icon name="gift" size="lg" />{{ t('dailyWheel.empty') }}</div>
      <div v-else class="wheel-records"><div v-for="draw in history" :key="draw.id" class="wheel-record"><div><strong>{{ draw.prize_name }}</strong><small>{{ formatDate(draw.created_at) }} · {{ t('dailyWheel.beijing') }}</small></div><div><b>+ ${{ draw.amount_usd }}</b><small>{{ t('dailyWheel.credited') }}</small></div></div></div>
      <div v-if="total > 10" class="wheel-pagination"><button class="btn btn-secondary" :disabled="page === 1 || busy || loading" @click="loadHistory(page - 1)">{{ t('dailyWheel.previous') }}</button><span>{{ page }}</span><button class="btn btn-secondary" :disabled="page * 10 >= total || busy || loading" @click="loadHistory(page + 1)">{{ t('dailyWheel.next') }}</button></div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { dailyWheelAPI, type WheelDraw, type WheelStatus } from '@/api/dailyWheel'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { landingRotation, wheelGradient, wheelSectors } from './wheel'

const { t, locale } = useI18n()
const app = useAppStore(), auth = useAuthStore()
const status = ref<WheelStatus | null>(null), history = ref<WheelDraw[]>([]), result = ref<WheelDraw | null>(null)
const loading = ref(false), busy = ref(false), rotation = ref(0), total = ref(0), page = ref(1), expired = ref(false)
const animationDuration = ref(3600)
const sectors = computed(() => wheelSectors(status.value?.prizes ?? []))
let alive = true, midnightTimer: ReturnType<typeof setTimeout> | undefined, animationTimer: ReturnType<typeof setTimeout> | undefined
let finishAnimation: (() => void) | undefined
const statusText = computed(() => expired.value ? t('dailyWheel.newDay') : t(`dailyWheel.status.${status.value?.reason || 'disabled'}`))
const formatDate = (date: string) => new Intl.DateTimeFormat(locale.value, { timeZone: 'Asia/Shanghai', dateStyle: 'short', timeStyle: 'short' }).format(new Date(date))
function labelPosition(index: number) { const angle = (index + .5) * 2 * Math.PI / sectors.value.length; return { left: `${50 + Math.sin(angle) * 35}%`, top: `${50 - Math.cos(angle) * 35}%` } }
function errorMessage(error: unknown) { const reason = (error as { reason?: string }).reason; return reason && ['WHEEL_CONFIG_CHANGED', 'WHEEL_DISABLED', 'WHEEL_BUDGET_EXHAUSTED', 'WHEEL_USER_INACTIVE'].includes(reason) ? t(`dailyWheel.errors.${reason}`) : t('dailyWheel.operationFailed') }
async function loadHistory(nextPage = 1) {
  try { const data = await dailyWheelAPI.history(nextPage); if (!alive) return; history.value = data.items; total.value = data.total; page.value = nextPage }
  catch { if (alive) app.showError(t('dailyWheel.historyFailed')) }
}
async function refresh() {
  if (loading.value || busy.value) return
  loading.value = true
  try {
    const data = await dailyWheelAPI.status(); if (!alive) return
    status.value = data; result.value = data.today; expired.value = false
    if (midnightTimer) clearTimeout(midnightTimer)
    const delay = Date.parse(data.resets_at) - Date.now()
    midnightTimer = setTimeout(() => { expired.value = true; if (!busy.value) void refresh() }, Math.max(1000, Math.min(delay + 200, 86401000)))
    await loadHistory(1)
  } catch (error) { if (alive) app.showError(errorMessage(error)) }
  finally { if (alive) loading.value = false }
}
async function spin() {
  if (busy.value || loading.value || !status.value?.available || expired.value) return
  busy.value = true
  try {
    // Financial outcome is returned by the server before the animation starts.
    const response = await dailyWheelAPI.spin(status.value.config_version, status.value.activity_date); if (!alive) return
    const index = sectors.value.findIndex(prize => prize.id === response.draw.prize_id)
    if (index >= 0 && !response.replayed) {
      animationDuration.value = window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 3600
      rotation.value = landingRotation(rotation.value, index, sectors.value.length)
      if (animationDuration.value) await new Promise<void>(resolve => { finishAnimation = resolve; animationTimer = setTimeout(resolve, animationDuration.value + 30) })
    }
    if (!alive) return
    result.value = response.draw; status.value = { ...status.value, available: false, reason: 'claimed', today: response.draw }
    app.showSuccess(t('dailyWheel.won', { amount: response.draw.amount_usd }))
    await Promise.allSettled([loadHistory(1), auth.refreshUser()])
  } catch (error) {
    if (alive) app.showError(errorMessage(error))
    // A response can be lost after commit. Query the authoritative daily record;
    // never invent a losing result or automatically submit another draw.
    busy.value = false
    if (alive) {
      await refresh()
      if (status.value?.today) await Promise.allSettled([auth.refreshUser()])
    }
  } finally {
    if (alive) {
      busy.value = false
      // A draw can cross midnight while its animation is running.
      if (expired.value) await refresh()
    }
  }
}
function visible() { if (!document.hidden && !busy.value) void refresh() }
onMounted(() => { void refresh(); document.addEventListener('visibilitychange', visible) })
onBeforeUnmount(() => { alive = false; if (midnightTimer) clearTimeout(midnightTimer); if (animationTimer) clearTimeout(animationTimer); finishAnimation?.(); document.removeEventListener('visibilitychange', visible) })
</script>

<style scoped>
.daily-wheel{--wheel-accent:#7965cf;--wheel-soft:#f0edfc;--wheel-panel:#fff;--wheel-text:#252738;--wheel-muted:#7a8194;--wheel-border:#e9ecf5;max-width:1060px;margin:0 auto;color:var(--wheel-text)}
:global(.dark) .daily-wheel{--wheel-accent:#b4a5fa;--wheel-soft:#302a46;--wheel-panel:#192130;--wheel-text:#f1f2fa;--wheel-muted:#a2afc2;--wheel-border:#30394d}
.wheel-heading{display:flex;justify-content:space-between;align-items:center;gap:16px;margin-bottom:18px}.wheel-eyebrow{font-size:10px;letter-spacing:.13em;color:var(--wheel-accent);margin-bottom:5px}.wheel-heading h2{font-size:25px;font-weight:650;letter-spacing:-.04em}.wheel-heading p{font-size:12px;color:var(--wheel-muted);margin-top:5px}.wheel-chance{display:flex;align-items:center;gap:10px;color:var(--wheel-muted);font-size:11px}.wheel-chance strong{display:block;color:var(--wheel-text);font-size:23px;font-weight:600}.wheel-chance small{font-size:12px;font-weight:400}.wheel-card{display:grid;grid-template-columns:minmax(0,1.3fr) minmax(235px,1fr);border:1px solid var(--wheel-border);border-radius:20px;background:var(--wheel-panel);overflow:hidden}.wheel-stage{display:flex;align-items:center;flex-direction:column;min-width:0;padding:18px 14px;background:radial-gradient(ellipse at center,var(--wheel-soft),transparent 70%)}.wheel-status{display:flex;gap:7px;align-items:center;color:var(--wheel-muted);font-size:11px}.wheel-status>span{width:5px;height:5px;border-radius:50%;background:var(--wheel-accent)}.wheel-shell{position:relative;width:min(100%,292px);aspect-ratio:1;display:grid;place-items:center;margin:15px 0}.wheel-orbit{position:absolute;inset:0;border:1px solid var(--wheel-border);border-radius:50%}.wheel-rim{width:91%;height:91%;padding:7px;background:var(--wheel-panel);border-radius:50%;box-shadow:0 10px 25px #7965cf20}.wheel-disc{width:100%;height:100%;border-radius:50%;position:relative;transition-property:transform;transition-timing-function:cubic-bezier(.14,.65,.1,1)}.wheel-pointer{position:absolute;left:calc(50% - 9px);top:5px;width:18px;height:25px;clip-path:polygon(10% 0,90% 0,100% 25%,50% 100%,0 25%);background:var(--wheel-accent);z-index:2}.wheel-label{position:absolute;transform:translate(-50%,-50%);text-align:center;white-space:nowrap;color:#51466f}.wheel-label b{font-size:15px;font-weight:600;font-variant-numeric:tabular-nums}.wheel-label small{display:block;font-size:9px;opacity:.7;margin-top:3px}.wheel-label-many b{font-size:12px}.wheel-trigger{position:absolute;left:50%;top:50%;transform:translate(-50%,-50%);height:87px;width:87px;border:5px solid var(--wheel-soft);border-radius:50%;background:var(--wheel-panel);display:flex;flex-direction:column;align-items:center;justify-content:center;gap:3px;box-shadow:0 3px 12px #7965cf25;color:var(--wheel-accent)}.wheel-trigger b{font-size:12px;font-weight:600}.wheel-trigger small{font-size:9px;color:var(--wheel-muted)}.wheel-trigger:disabled{cursor:default;opacity:.75}.wheel-trigger:focus-visible{outline:3px solid var(--wheel-accent);outline-offset:4px}.wheel-result{font-size:12px;color:var(--wheel-accent);text-align:center;min-height:20px}.wheel-fine{font-size:10px;color:var(--wheel-muted);text-align:center;margin-top:4px}.wheel-info{padding:21px;border-left:1px solid var(--wheel-border);min-width:0}.wheel-info-heading,.wheel-history-heading{display:flex;align-items:center;justify-content:space-between;gap:8px}.wheel-info-heading h3,.wheel-history h3{font-size:14px;font-weight:600}.wheel-info-heading>span,.wheel-history-heading>span{font-size:11px;color:var(--wheel-muted)}.wheel-prize{display:flex;align-items:center;gap:9px;padding:12px 0;border-bottom:1px solid var(--wheel-border)}.wheel-number{height:27px;width:27px;flex-shrink:0;display:grid;place-items:center;background:var(--wheel-soft);border-radius:8px;font-size:10px;color:var(--wheel-accent)}.wheel-prize strong{font-size:12px;font-weight:500;overflow-wrap:anywhere}.wheel-prize small{display:block;color:var(--wheel-muted);font-size:10px;margin-top:3px}.wheel-prize>b{font-size:17px;font-weight:600;margin-left:auto;white-space:nowrap;font-variant-numeric:tabular-nums}.wheel-prize-won>b{color:var(--wheel-accent)}.wheel-rules{display:flex;flex-direction:column;gap:12px;margin-top:18px}.wheel-rules p{display:flex;gap:8px;color:var(--wheel-muted);font-size:11px;align-items:start}.wheel-rules svg{flex-shrink:0}.wheel-history{margin-top:18px}.wheel-history-heading{margin-bottom:9px}.wheel-empty,.wheel-records{border:1px solid var(--wheel-border);background:var(--wheel-panel);border-radius:14px}.wheel-empty{padding:18px;display:flex;align-items:center;justify-content:center;gap:12px;font-size:12px;color:var(--wheel-muted)}.wheel-record{display:flex;justify-content:space-between;align-items:center;gap:12px;padding:12px 18px;border-bottom:1px solid var(--wheel-border)}.wheel-record:last-child{border:0}.wheel-record strong{font-size:12px;font-weight:500}.wheel-record small{display:block;color:var(--wheel-muted);font-size:10px;margin-top:3px}.wheel-record>div:last-child{text-align:right}.wheel-record b{color:var(--wheel-accent);font-size:15px;font-weight:600}.wheel-pagination{display:flex;justify-content:flex-end;align-items:center;gap:12px;margin-top:12px}
@media(max-width:700px){.wheel-card{grid-template-columns:1fr}.wheel-info{border-left:0;border-top:1px solid var(--wheel-border);padding:18px}.wheel-heading h2{font-size:22px}.wheel-chance{display:none}.wheel-shell{width:min(100%,280px)}.wheel-prize>b{font-size:16px}}
</style>
