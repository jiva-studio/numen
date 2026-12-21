import { describe, expect, it } from 'vitest'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createPluginFetch, PluginRefusal } from '@/shared/testing/pluginFetch'
import { createSubscriptionApi } from './subscription'

const SERVICE = 'test.account.service'

function createAccount(failures: number) {
  const ids: string[] = []
  const plugin = createPluginFetch({
    CreateCheckout: (body: unknown) => {
      ids.push((body as { requestId: string }).requestId)
      return ids.length <= failures
        ? new PluginRefusal('unavailable', 'the account server did not answer', 503)
        : { checkoutUrl: 'https://example.com/checkout' }
    },
  })
  let made = 0
  const api = createSubscriptionApi(createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch), SERVICE, () => {
    made += 1
    return `request-${made}`
  })
  return { api, ids }
}

describe('createSubscriptionApi', () => {
  it('sends a failed checkout again with the same request id', async () => {
    const { api, ids } = createAccount(1)

    await api.createCheckout('plus-year')
    const retried = await api.createCheckout('plus-year')

    expect(retried).toEqual({ ok: true, value: 'https://example.com/checkout' })
    expect(ids).toEqual(['request-1', 'request-1'])
  })

  it('gives another action and the next one after a success new request ids', async () => {
    const { api, ids } = createAccount(1)

    await api.createCheckout('plus-year')
    await api.createCheckout('basic-month')
    await api.createCheckout('basic-month')

    expect(ids).toEqual(['request-1', 'request-2', 'request-3'])
  })
})
