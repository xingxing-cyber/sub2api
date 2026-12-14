import { describe, it, expect, vi, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import PelicanTest from '../PelicanTest.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import zh from '@/i18n/locales/zh/channelMonitorV3'
import type { PelicanRecord } from '@/api/channelMonitorV2'
import * as monitorAPI from '@/api/channelMonitorV2'

afterEach(() => { vi.restoreAllMocks(); vi.useRealTimers() })

const art: PelicanRecord = { id: 1, checked_at: new Date().toISOString(), status: 'success', latency_ms: 8500, svg: '<svg xmlns="http://www.w3.org/2000/svg"><circle r="10"/></svg>' }
const mountTest = (props = {}) => mount(PelicanTest, { props: { groupId: 1, groupName: '测试渠道', summary: { model: 'gpt-6.2-sol', interval_seconds: 3600, latest: art, artwork: art }, historyLoader: vi.fn(async () => [art]), ...props }, global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...zh, common: { loading: '加载中' } } } })], stubs: { BaseDialog: { props: ['show'], template: '<div v-if="show" role="dialog"><slot /></div>' } } } })

describe('PelicanTest', () => {
  it('keeps the existing work visible even when the latest summary has no payload and history fails', async () => {
    const w = mountTest({ summary: { model: 'relay', interval_seconds: 3600, latest: { ...art, svg: undefined }, artwork: art }, historyLoader: vi.fn().mockRejectedValue(new Error()) })
    await w.get('button').trigger('click')
    await flushPromises()
    expect(w.find('[role=dialog] img').exists()).toBe(true)
    expect(w.text()).toContain('历史记录加载失败')
    w.unmount()
  })

  it('shows elapsed time while running, stops the clock on failure, and reserves diagnostics for admins', async () => {
    vi.useFakeTimers()
    const start = new Date(Date.now() - 74000).toISOString()
    const pending = { id: 2, status: 'running', checked_at: start, latency_ms: 0 }
    const failed = { ...pending, status: 'incomplete' as const, checked_at: new Date().toISOString(), details: { started_at: start, attempts: [{ account_id: 876, duration_ms: 74000, error: 'request_timeout' }] } }
    const summary = { model: 'relay', interval_seconds: 3600, latest: pending, artwork: art }
    const w = mountTest({ summary, historyLoader: vi.fn(async () => [failed]) })
    await vi.advanceTimersByTimeAsync(3000)
    expect(w.text()).toContain('已等待 01:17')
    await w.setProps({ summary: { ...summary, latest: failed } })
    await w.get('button').trigger('click')
    await flushPromises()
    expect(w.text()).not.toContain('已等待')
    expect(w.get('[role=dialog]').text()).toContain('当前展示上一次成功作品')
    expect(w.find('[role=dialog] img').exists()).toBe(true)
    expect(w.text()).not.toContain('#876')
    expect(w.text()).not.toContain('上游请求超时')
    await w.setProps({ canRun: true })
    expect(w.get('details').text()).toContain('#876')
    expect(w.get('details').text()).toContain('上游请求超时')
    expect(w.get('details').text()).toContain('1m 14.0s')
    w.unmount()
  })

  it('uses configured intervals and does not call paused historical results stale', () => {
    const old = { ...art, checked_at: new Date(Date.now() - 3 * 3600_000).toISOString() }
    const w = mountTest({ summary: {model:'gpt-6.2-sol',interval_seconds:4*3600,auto_enabled:true,latest:old,artwork:old} })
    expect(w.text()).toContain('每 4 小时一次')
    expect(w.text()).not.toContain('检测已过期')
    w.unmount()
    const paused = mountTest({summary:{model:'gpt-6.2-sol',interval_seconds:3600,auto_enabled:false,latest:old,artwork:old}})
    expect(paused.text()).toContain('自动检测已暂停')
    expect(paused.text()).not.toContain('检测已过期')
    paused.unmount()
  })
  it('switches custom models and drops a deselected model while history is open', async () => {
    const summary = (model: string) => ({ model, interval_seconds: 3600, latest: art, artwork: art })
    const loader = vi.fn(async () => [art])
    const w = mountTest({ summaries: ['relay/first', 'custom:second', 'gpt-6.3-astra'].map(summary), historyLoader: loader })
    await w.get('select').setValue('custom:second')
    await w.get('button').trigger('click')
    await flushPromises()
    expect(loader).toHaveBeenLastCalledWith(1, expect.any(AbortSignal), 'custom:second')
    await w.setProps({ summaries: [summary('relay/first')] })
    await flushPromises()
    expect(loader).toHaveBeenLastCalledWith(1, expect.any(AbortSignal), 'relay/first')
    expect(w.text()).not.toContain('custom:second')
    await w.setProps({ summaries: [], summary: undefined })
    expect(w.find('[role="dialog"]').exists()).toBe(false)
    w.unmount()
  })

  it('does not expose paid manual tests to ordinary viewers', () => {
    const w = mountTest()
    expect(w.text()).not.toContain('立即测试')
    w.unmount()
  })

  it('starts the selected model once and refreshes its artwork after completion', async () => {
    vi.useFakeTimers()
    const run = vi.spyOn(monitorAPI, 'runPelicanNow').mockResolvedValue({round_id: 9, model: 'gpt-6.2-sol', started: true})
    const pending = { ...art, id: 9, status: 'running' as const, svg: undefined }
    const result = { ...art, id: 9, svg: undefined, html: '<html><body><svg><circle r="3"/></svg></body></html>' }
    const loader = vi.fn().mockResolvedValueOnce([pending, art]).mockResolvedValue([result, art])
    const w = mountTest({canRun: true, historyLoader: loader})
    const button = w.findAll('button').find(b=>b.text()==='立即测试')!
    await button.trigger('click')
    await button.trigger('click')
    await flushPromises()
    expect(run).toHaveBeenCalledTimes(1)
    expect(run).toHaveBeenCalledWith(1, 'gpt-6.2-sol', expect.any(AbortSignal))
    expect(button.attributes('disabled')).toBeDefined()
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()
    expect(w.find('iframe').exists()).toBe(true)
    expect(button.attributes('disabled')).toBeUndefined()
    expect(w.text()).toContain('生成成功')
    w.unmount()
  })

  it('shows a cooldown error without starting result polling', async () => {
    vi.spyOn(monitorAPI, 'runPelicanNow').mockRejectedValue({ response: {status:429} })
    const loader=vi.fn()
    const w=mountTest({canRun:true,historyLoader:loader})
    await w.findAll('button').find(b=>b.text()==='立即测试')!.trigger('click')
    await flushPromises()
    expect(w.text()).toContain('操作太快')
    expect(loader).not.toHaveBeenCalled()
    w.unmount()
  })
  it('previews complete HTML in an isolated script-enabled iframe', async () => {
    const htmlArt = { ...art, svg: undefined, html: '<html><head><style>@keyframes spin{to{transform:rotate(360deg)}}</style></head><body><svg><circle r="2"/></svg><script>window.animation=1</script></body></html>' }
    const w = mountTest({ summary: { model: 'gpt-6.2-sol', interval_seconds: 3600, latest: htmlArt, artwork: htmlArt }, historyLoader: vi.fn(async () => [htmlArt]) })
    const thumbnail = w.find('iframe')
    expect(thumbnail.attributes('sandbox')).toBe('')
    expect(thumbnail.attributes('srcdoc')).not.toContain('<script>')
    expect(thumbnail.attributes('srcdoc')).toContain("script-src 'none'")
    await w.find('button').trigger('click')
    await flushPromises()
    const frame = w.find('[role="dialog"] iframe')
    expect(frame.attributes('sandbox')).toBe('allow-scripts')
    expect(frame.attributes('referrerpolicy')).toBe('no-referrer')
    expect(frame.attributes('srcdoc')).toContain('Content-Security-Policy')
    expect(frame.attributes('srcdoc')).toContain('@keyframes')
    expect(frame.attributes('srcdoc')).toContain('<script>window.animation=1</script>')
    expect(w.find('script').exists()).toBe(false)
    expect(w.find('svg').exists()).toBe(false)
    w.getComponent(BaseDialog).vm.$emit('close')
    await flushPromises()
    expect(w.findAll('iframe')).toHaveLength(1)
    expect(w.find('iframe').attributes('sandbox')).toBe('')
    w.unmount()
  })
  it('freezes legacy SVG thumbnails while preserving animation in the dialog', async () => {
    const legacy = { ...art, svg: '<svg xmlns="http://www.w3.org/2000/svg"><circle r="10"><animate attributeName="r" from="10" to="20" dur="1s" repeatCount="indefinite"/></circle></svg>' }
    const w = mountTest({ summary: { model: 'gpt-6.2-sol', interval_seconds: 3600, latest: legacy, artwork: legacy }, historyLoader: vi.fn(async () => [legacy]) })
    expect(decodeURIComponent(w.find('img').attributes('src'))).not.toContain('<animate')
    await w.find('button').trigger('click')
    await flushPromises()
    expect(decodeURIComponent(w.find('[role="dialog"] img').attributes('src'))).toContain('<animate')
    w.unmount()
  })
  it('keeps model status and history separate when switching an open dialog', async () => {
    const astraArt = { ...art, id: 3, model: 'gpt-6.2-astra', svg: '<svg><circle r="20"/></svg>' }
    const loader = vi.fn(async (_id: number, _signal?: AbortSignal, model?: string) => model === 'gpt-6.2-astra' ? [astraArt] : [art])
    const w = mountTest({ summaries: [
      { model: 'gpt-6.2-sol', interval_seconds: 3600, latest: { ...art, id: 2, status: 'failed' }, artwork: art },
      { model: 'gpt-6.2-astra', interval_seconds: 3600, latest: astraArt, artwork: astraArt }
    ], historyLoader: loader })
    expect(w.text()).toContain('本轮测试失败')
    expect(w.text()).toContain('生成成功')
    await w.find('button[aria-label="查看作品与历史"]').trigger('click')
    await flushPromises()
    expect(loader.mock.calls[0]?.[2]).toBe('gpt-6.2-sol')
    const astraButton = w.findAll('[role="dialog"] button').find(b => b.text() === 'gpt-6.2-astra')!
    await astraButton.trigger('click')
    await flushPromises()
    expect(loader.mock.calls[1]?.[2]).toBe('gpt-6.2-astra')
    expect(decodeURIComponent(w.find('[role="dialog"] img').attributes('src'))).toContain('r="20"')
    expect(w.find('[role="dialog"]').text()).not.toContain('本轮测试失败')
    w.unmount()
  })

  it('ignores a previous model response arriving after switching', async () => {
    let resolveSol!: (records: PelicanRecord[]) => void
    const loader = vi.fn((_id: number, _signal?: AbortSignal, model?: string) => model === 'gpt-6.2-sol' ? new Promise<PelicanRecord[]>(resolve => { resolveSol = resolve }) : Promise.resolve([]))
    const w = mountTest({ summaries: [
      { model: 'gpt-6.2-sol', interval_seconds: 3600, latest: art, artwork: art },
      { model: 'gpt-6.2-astra', interval_seconds: 3600, latest: null, artwork: null }
    ], historyLoader: loader })
    await w.find('button[aria-label="查看作品与历史"]').trigger('click')
    await w.findAll('[role="dialog"] button').find(b => b.text() === 'gpt-6.2-astra')!.trigger('click')
    await flushPromises()
    resolveSol([art])
    await flushPromises()
    expect(w.find('[role="dialog"] img').exists()).toBe(false)
    expect(w.find('[role="dialog"]').text()).toContain('暂无作品')
    w.unmount()
  })
  it('opens history in a dialog and isolates artwork in img', async () => {
    const loader = vi.fn(async () => [art])
    const w = mountTest({ historyLoader: loader })
    expect(w.text()).toContain('生成成功')
    expect(w.find('[role="dialog"]').exists()).toBe(false)
    await w.find('button').trigger('click')
    await flushPromises()
    expect(loader).toHaveBeenCalledOnce()
    expect(w.find('[role="dialog"]').exists()).toBe(true)
    expect(w.find('svg').exists()).toBe(false)
    expect(w.find('img').attributes('src')).toMatch(/^data:image\/svg\+xml/)
    expect(w.text()).not.toContain('尝试 1 次')
    w.unmount()
  })
  it('shows failed round separately from retained artwork', () => {
    const failed = { ...art, id: 2, status: 'failed', svg: undefined }
    const w = mountTest({ summary: { model: 'gpt-6.2-sol', interval_seconds: 3600, latest: failed, artwork: art } })
    expect(w.text()).toContain('本轮测试失败')
    expect(w.text()).toContain('展示上一次成功作品')
    expect(w.find('img').exists()).toBe(true)
    w.unmount()
  })
  it('removes executable SVG content', () => {
    const unsafe = { ...art, svg: '<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><script>alert(2)</script><circle r="10"/></svg>' }
    const w = mountTest({ summary: { model: 'gpt-6.2-sol', interval_seconds: 3600, latest: unsafe, artwork: unsafe } })
    const source = decodeURIComponent(w.find('img').attributes('src'))
    expect(source).not.toContain('<script')
    expect(source).not.toContain('onload')
    w.unmount()
  })
  it('keeps declarative SVG animation in the isolated dialog image', async () => {
    const animated = { ...art, svg: '<svg xmlns="http://www.w3.org/2000/svg"><circle r="10"><animateTransform attributeName="transform" type="rotate" from="0" to="360" dur="2s" repeatCount="indefinite" /></circle></svg>' }
    const w = mountTest({ summary: { model: 'gpt-6.2-sol', interval_seconds: 3600, latest: animated, artwork: animated }, historyLoader: vi.fn(async () => [animated]) })
    await w.find('button').trigger('click')
    await flushPromises()
    const source = decodeURIComponent(w.find('[role="dialog"] img').attributes('src'))
    expect(source).toContain('animateTransform')
    expect(source).toContain('attributeName="transform"')
    w.unmount()
  })
})
