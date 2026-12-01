import { describe, it, expect, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import PelicanTest from '../PelicanTest.vue'
import zh from '@/i18n/locales/zh/channelMonitorV3'
import type { PelicanRecord } from '@/api/channelMonitorV2'

const art: PelicanRecord = { id: 1, checked_at: new Date().toISOString(), status: 'success', latency_ms: 8500, svg: '<svg xmlns="http://www.w3.org/2000/svg"><circle r="10"/></svg>' }
const mountTest = (props = {}) => mount(PelicanTest, { props: { groupId: 1, groupName: '测试渠道', summary: { model: 'gpt-6.2-sol', interval_seconds: 3600, latest: art, artwork: art }, historyLoader: vi.fn(async () => [art]), ...props }, global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...zh, common: { loading: '加载中' } } } })], stubs: { BaseDialog: { props: ['show'], template: '<div v-if="show" role="dialog"><slot /></div>' } } } })

describe('PelicanTest', () => {
  it('previews complete HTML in an isolated script-enabled iframe', async () => {
    const htmlArt = { ...art, svg: undefined, html: '<html><head><style>@keyframes spin{to{transform:rotate(360deg)}}</style></head><body><svg><circle r="2"/></svg><script>window.animation=1</script></body></html>' }
    const w = mountTest({ summary: { model: 'gpt-6.2-sol', interval_seconds: 3600, latest: htmlArt, artwork: htmlArt }, historyLoader: vi.fn(async () => [htmlArt]) })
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
  it('keeps declarative SVG animation in the isolated image', () => {
    const animated = { ...art, svg: '<svg xmlns="http://www.w3.org/2000/svg"><circle r="10"><animateTransform attributeName="transform" type="rotate" from="0" to="360" dur="2s" repeatCount="indefinite" /></circle></svg>' }
    const w = mountTest({ summary: { model: 'gpt-6.2-sol', interval_seconds: 3600, latest: animated, artwork: animated } })
    const source = decodeURIComponent(w.find('img').attributes('src'))
    expect(source).toContain('animateTransform')
    expect(source).toContain('attributeName="transform"')
    w.unmount()
  })
})
