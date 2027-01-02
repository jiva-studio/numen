import { describe, expect, it } from 'vitest'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createFeedbackApi } from './feedback'

describe('createFeedbackApi', () => {
  it('sends the item, the platform and the app version to the service', async () => {
    const requests: { readonly url: string; readonly body: unknown }[] = []
    const plugins = createPluginCaller('http://127.0.0.1:41234', 't0ken', async (input, init) => {
      const request = new Request(input, init)
      requests.push({ url: request.url, body: await request.json() })
      return new Response('{}', { headers: { 'content-type': 'application/json' } })
    })
    const api = createFeedbackApi(plugins, 'test.account.service', {
      platform: 'ios',
      appVersion: '1.4.0',
    })
    const item = {
      id: 'item-1',
      topic: 'chat',
      rating: 'down',
      comment: 'Wrong date',
      question: 'When?',
      reply: 'In March.',
      model: 'example/heron',
    } as const

    expect(await api.send(item)).toEqual({ ok: true, value: undefined })
    expect(requests).toEqual([
      {
        url: 'http://127.0.0.1:41234/test.account.service/SendFeedback',
        body: { ...item, platform: 'ios', appVersion: '1.4.0' },
      },
    ])
  })
})
