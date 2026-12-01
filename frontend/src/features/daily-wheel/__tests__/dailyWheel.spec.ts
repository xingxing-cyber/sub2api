import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import DailyWheelPanel from '../DailyWheelPanel.vue'
import DailyWheelAdminView from '@/views/admin/DailyWheelAdminView.vue'
import { landingRotation, wheelSectors } from '../wheel'
import { percentToBPS, validateWheelForm } from '../config'

const api = vi.hoisted(() => ({ status: vi.fn(), spin: vi.fn(), history: vi.fn(), admin: vi.fn(), update: vi.fn(), adminHistory: vi.fn(), success: vi.fn(), error: vi.fn(), refresh: vi.fn() }))
vi.mock('@/api/dailyWheel', () => ({ dailyWheelAPI: api }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: api.success, showError: api.error }) }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ refreshUser: api.refresh }) }))
vi.mock('vue-i18n', async () => ({ ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'), useI18n: () => ({ t: (key: string, values?: Record<string, unknown>) => key + (values ? JSON.stringify(values) : ''), locale: ref('en') }) }))
const prizes = [
  { id: 'daily', name: 'Daily', amount_usd: '0.01', probability_bps: 8500 },
  { id: 'double', name: 'Double', amount_usd: '0.02', probability_bps: 1000 },
  { id: 'more', name: 'More', amount_usd: '0.05', probability_bps: 400 },
  { id: 'lucky', name: 'Lucky', amount_usd: '0.10', probability_bps: 100 },
]
const draw = { id: 1, user_id: 7, activity_date: '2026-12-01', config_version: 3, prize_id: 'lucky', prize_name: 'Lucky', amount_usd: '0.10', created_at: '2026-12-01T01:00:00Z' }
function status(extra = {}) { return { enabled: true, available: true, reason: 'available', config_version: 3, activity_date: '2026-12-01', resets_at: '2026-12-01T16:00:00Z', prizes, today: null, ...extra } }
beforeEach(() => {
  vi.clearAllMocks(); vi.useFakeTimers(); vi.setSystemTime(new Date('2026-12-01T01:00:00Z'))
  api.status.mockResolvedValue(status()); api.history.mockResolvedValue({ items: [], total: 0 }); api.refresh.mockResolvedValue({})
  api.admin.mockResolvedValue({ config: { enabled: false, daily_budget_usd: '5.00', version: 3, prizes }, activity_date: '2026-12-01', spent_usd: '0.00', draw_count: 0 })
  api.adminHistory.mockResolvedValue({ items: [], total: 0 })
})
afterEach(() => vi.useRealTimers())

describe('Daily wheel client', () => {
  it('uses the server award and blocks concurrent clicks', async () => {
    let resolve!: (v: unknown) => void
    api.spin.mockImplementation(() => new Promise(r => { resolve = r }))
    const wrapper = mount(DailyWheelPanel); await flushPromises()
    await wrapper.get('.wheel-trigger').trigger('click'); await wrapper.get('.wheel-trigger').trigger('click')
    expect(api.spin).toHaveBeenCalledOnce()
    expect(api.spin).toHaveBeenCalledWith(3, '2026-12-01')
    resolve({ draw, replayed: false }); await flushPromises(); await vi.advanceTimersByTimeAsync(3700); await flushPromises()
    expect(wrapper.get('.wheel-result').text()).toContain('0.10')
    expect(wrapper.get('.wheel-trigger').attributes('disabled')).toBeDefined()
    expect(api.refresh).toHaveBeenCalledOnce(); wrapper.unmount()
  })
  it('recovers a committed award after the POST response is lost', async () => {
    api.status.mockResolvedValueOnce(status()).mockResolvedValueOnce(status({ today: draw, available: false, reason: 'claimed' }))
    api.spin.mockRejectedValue(new Error('connection lost'))
    const wrapper = mount(DailyWheelPanel); await flushPromises(); await wrapper.get('.wheel-trigger').trigger('click'); await flushPromises()
    expect(api.spin).toHaveBeenCalledOnce(); expect(api.status).toHaveBeenCalledTimes(2)
    expect(wrapper.get('.wheel-result').text()).toContain('0.10'); expect(wrapper.get('.wheel-trigger').attributes('disabled')).toBeDefined()
    expect(api.refresh).toHaveBeenCalledOnce(); wrapper.unmount()
  })
  it.each(['disabled', 'budget', 'claimed'])('does not draw when %s', async reason => {
    api.status.mockResolvedValue(status({ reason, available: false, today: reason === 'claimed' ? draw : null }))
    const wrapper = mount(DailyWheelPanel); await flushPromises(); expect(wrapper.get('.wheel-trigger').attributes('disabled')).toBeDefined(); expect(api.spin).not.toHaveBeenCalled(); wrapper.unmount()
  })
  it('refreshes rules after a version conflict without retrying the draw', async () => {
    api.spin.mockRejectedValue({ reason: 'WHEEL_CONFIG_CHANGED' })
    const wrapper = mount(DailyWheelPanel); await flushPromises(); await wrapper.get('.wheel-trigger').trigger('click'); await flushPromises()
    expect(api.error).toHaveBeenCalledWith('dailyWheel.errors.WHEEL_CONFIG_CHANGED'); expect(api.spin).toHaveBeenCalledOnce(); expect(api.status).toHaveBeenCalledTimes(2); wrapper.unmount()
  })
  it('refreshes at Beijing midnight', async () => {
    vi.setSystemTime(new Date('2026-12-01T15:59:59Z'))
    const wrapper = mount(DailyWheelPanel); await flushPromises(); await vi.advanceTimersByTimeAsync(1200); await flushPromises()
    expect(api.status).toHaveBeenCalledTimes(2); wrapper.unmount()
  })
  it('refreshes the next daily chance when a draw animation crosses midnight', async () => {
    vi.setSystemTime(new Date('2026-12-01T15:59:59Z'))
    api.spin.mockResolvedValue({ draw, replayed: false })
    api.status.mockResolvedValueOnce(status()).mockResolvedValueOnce(status({ activity_date: '2026-12-02', resets_at: '2026-12-02T16:00:00Z' }))
    const wrapper = mount(DailyWheelPanel); await flushPromises()
    await wrapper.get('.wheel-trigger').trigger('click'); await flushPromises()
    await vi.advanceTimersByTimeAsync(3700); await flushPromises()
    expect(api.spin).toHaveBeenCalledOnce(); expect(api.status).toHaveBeenCalledTimes(2)
    expect(wrapper.get('.wheel-trigger').attributes('disabled')).toBeUndefined(); wrapper.unmount()
  })
})

describe('Prize configuration and wheel geometry', () => {
  it('converts probabilities without fractional basis points', () => {
    expect(percentToBPS('0.01')).toBe(1); expect(percentToBPS('85')).toBe(8500); expect(percentToBPS('0.001')).toBeNull()
  })
  it('requires exact odds and valid amounts', () => {
    const config = { enabled: true, daily_budget_usd: '5.00' }
    const form = prizes.map(p => ({ ...p, percent: String(p.probability_bps / 100) }))
    expect(validateWheelForm(config, form)).toBeNull()
    expect(validateWheelForm(config, [{ ...form[0], percent: '100', amount_usd: '0.001' }])).toBe('invalidAmount')
    expect(validateWheelForm(config, form.slice(1))).toBe('invalidProbability')
    expect(validateWheelForm({ ...config, daily_budget_usd: '0.01' }, form)).toBe('invalidBudget')
  })
  it('lands the pointer on the awarded sector for any supported prize count', () => {
    for (let count = 1; count <= 12; count++) {
      const sectors = wheelSectors(Array.from({ length: count }, (_, i) => ({ ...prizes[0], id: String(i) })))
      for (let index = 0; index < sectors.length; index++) {
        const rotation = landingRotation(196.8, index, sectors.length)
        expect(rotation).toBeGreaterThan(196.8 + 1440)
        const remainder = (rotation + (index + .5) * 360 / sectors.length) % 360
        expect(Math.min(remainder, 360 - remainder)).toBeCloseTo(0, 5)
      }
    }
  })
  it('lets admins add prizes but disables save until odds sum to 100%', async () => {
    const wrapper = mount(DailyWheelAdminView, { global: { stubs: { AppLayout: { template: '<div><slot /></div>' } } } })
    await flushPromises()
    const add = wrapper.findAll('button').find(b => b.text() === 'dailyWheel.admin.add')!
    await add.trigger('click')
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[role="alert"]').text()).toBe('dailyWheel.admin.invalidProbability')
    expect(wrapper.findAll('input[aria-label="dailyWheel.admin.name"]')).toHaveLength(5)
    wrapper.unmount()
  })
})
