import { mount } from '@vue/test-utils'
import { describe, it, expect, vi } from 'vitest'
import PelicanSettings from '../PelicanSettings.vue'
import type { PelicanConfig } from '@/api/channelMonitorV2'

vi.mock('@/api/admin', () => ({ adminAPI: { groups: { getModelAllowlistCandidates: vi.fn(async () => ['mapped/visual']) } } }))
vi.mock('@/composables/useModelWhitelist', () => ({ getModelsByPlatform: () => ['gpt-6.3-astra'] }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('PelicanSettings', () => {
  it('shows defaults without changing existing configuration', () => {
    const w = mount(PelicanSettings, { props: { groups: [{ id: 4, name: 'OpenAI group' }] } })
    expect((w.find('select').element as HTMLSelectElement).value).toBe('60')
    expect(w.emitted('update:modelValue')).toBeUndefined()
    w.unmount()
  })

  it('edits defaults and independent group overrides without mutating props', async () => {
    const initial: PelicanConfig = { enabled: true, interval_minutes: 60, models: ['gpt-6.2-sol', 'gpt-6.2-astra'], groups: [] }
    const w = mount(PelicanSettings, { props: { modelValue: initial, groups: [{id:4,name:'OpenAI group'}] } })
    await w.find('select').setValue('240')
    const defaults = w.emitted('update:modelValue')!.at(-1)![0] as PelicanConfig
    expect(defaults.interval_minutes).toBe(240)
    expect(initial.interval_minutes).toBe(60)
    await w.setProps({modelValue:defaults})
    await w.find('[data-pelican-group="4"] input').setValue(true)
    const custom = w.emitted('update:modelValue')!.at(-1)![0] as PelicanConfig
    expect(custom.groups[0]).toMatchObject({group_id:4,enabled:true,interval_minutes:240})
    await w.setProps({modelValue:custom})
    await w.find('[data-pelican-group="4"] select').setValue('720')
    expect((w.emitted('update:modelValue')!.at(-1)![0] as PelicanConfig).groups[0].interval_minutes).toBe(720)
    expect(custom.groups[0].interval_minutes).toBe(240)
    w.unmount()
  })

  it('can pause all automatic tests', async () => {
    const w=mount(PelicanSettings,{props:{modelValue:{enabled:true,interval_minutes:60,models:['gpt-6.2-sol'],groups:[]},groups:[]}})
    expect(w.find('textarea').exists()).toBe(false)
    await w.find('[role="switch"]').trigger('click')
    expect((w.emitted('update:modelValue')!.at(-1)![0] as PelicanConfig).enabled).toBe(false)
    w.unmount()
  })
  it('adds a custom model and edits or restores the owner prompt without enabling paid tests', async () => {
    const w = mount(PelicanSettings, { props: { groups: [], canEditPrompt: true, defaultPrompt: 'Original' } })
    expect(w.get('textarea').element.value).toBe('Original')
    const field = w.get('input[list]')
    await field.setValue('relay/vision-v3')
    await field.trigger('keydown.enter')
    const result = w.emitted('update:modelValue')!.at(-1)![0] as PelicanConfig
    expect(result).toMatchObject({ models: ['relay/vision-v3'], enabled: false })
    await w.setProps({ modelValue: result })
    await field.setValue('relay/vision-v3')
    await field.trigger('keydown.enter')
    expect(w.emitted('update:modelValue')).toHaveLength(1)
    await w.get('textarea').setValue('New prompt')
    const edited = w.emitted('update:modelValue')!.at(-1)![0] as PelicanConfig
    expect(edited.prompt).toBe('New prompt')
    await w.setProps({ modelValue: edited })
    await w.findAll('button').find(b => b.text().includes('restorePrompt'))!.trigger('click')
    expect(w.emitted('update:modelValue')!.at(-1)![0]).toMatchObject({ prompt: 'Original' })
    w.unmount()
  })
})
