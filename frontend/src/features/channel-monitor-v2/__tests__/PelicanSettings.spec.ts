import { mount } from '@vue/test-utils'
import { describe, it, expect, vi } from 'vitest'
import PelicanSettings from '../PelicanSettings.vue'
import type { PelicanConfig } from '@/api/channelMonitorV2'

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

  it('retains at least one model and can pause all automatic tests', async () => {
    const w=mount(PelicanSettings,{props:{modelValue:{enabled:true,interval_minutes:60,models:['gpt-6.2-sol'],groups:[]},groups:[]}})
    expect(w.find('input[type="checkbox"]').attributes('disabled')).toBeDefined()
    await w.find('[role="switch"]').trigger('click')
    expect((w.emitted('update:modelValue')!.at(-1)![0] as PelicanConfig).enabled).toBe(false)
    w.unmount()
  })
})
