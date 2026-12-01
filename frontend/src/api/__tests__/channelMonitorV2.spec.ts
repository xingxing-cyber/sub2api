import { afterEach, describe, expect, it, vi } from 'vitest'
import { apiClient } from '../client'
import { getMatrix, getPelicanHistory, runPelicanNow, repeatedArrayParamsSerializer } from '../channelMonitorV2'

afterEach(() => vi.restoreAllMocks())

describe('channel monitor V2 query serialization', () => {
  it('starts a test through the admin POST route with the chosen model', async () => {
    const post=vi.spyOn(apiClient,'post').mockResolvedValue({data:{round_id:9,model:'gpt-6.2-astra',started:true}})
    await runPelicanNow(4,'gpt-6.2-astra')
    expect(post).toHaveBeenCalledWith('/admin/channel-monitor-v2/pelican/4/run',{model:'gpt-6.2-astra'},{signal:undefined})
  })
  it('requests only the selected model artwork history', async () => {
    const get = vi.spyOn(apiClient, 'get').mockResolvedValue({ data: [] })
    await getPelicanHistory(4, undefined, 'gpt-6.2-astra')
    expect(get).toHaveBeenCalledWith('/channel-monitor-v2/pelican/4', { signal: undefined, params: { model: 'gpt-6.2-astra' } })
  })
  it('uses repeated keys without bracket suffixes for array filters', () => {
    const query = repeatedArrayParamsSerializer({
      range: '90m',
      platform: ['openai', 'grok'],
      group_id: [1, 2],
      model: undefined,
      group_by: 'platform_group_model',
    })

    expect(query).toBe('range=90m&platform=openai&platform=grok&group_id=1&group_id=2&group_by=platform_group_model')
    expect(query).not.toContain('%5B%5D')
  })

  it('sends the matrix grouping with the shared filters', async () => {
    const get = vi.spyOn(apiClient, 'get').mockResolvedValue({
      data: { coverage: {}, group_by: 'platform_group', items: [] },
    })

    await getMatrix({ range: '24h', platforms: ['openai'], groupIds: [7], models: [] }, 'platform_group', true)

    expect(get).toHaveBeenCalledWith('/admin/channel-monitor-v2/matrix', expect.objectContaining({
      params: {
        range: '24h',
        platform: ['openai'],
        group_id: [7],
        model: undefined,
        group_by: 'platform_group',
      },
    }))
  })
})
