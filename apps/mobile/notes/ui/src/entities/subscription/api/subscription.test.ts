/**
 * The read of the subscription against the plugin Numen Account behind `fetch`: the account server is chosen by the
 * first ListPlans, and until then the plugin answers GetSubscription with nothing and asks no server.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { asFailure, asValue, type Result } from '@numen/result'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { PluginRefusal, createPluginFetch } from '@/shared/testing/pluginFetch'
import { createSubscriptionApi } from './subscription'

const GARDENER = { accountFingerprint: '3F2A 91C0' }
const BAKER = { accountFingerprint: '5B8E 20D4' }
const NOT_CHOSEN = {
  hasIdentity: true,
  isChosen: false,
  phase: '',
  plan: '',
  quotaBytes: 0,
  usedBytes: 0,
}
const ACTIVE = {
  ...NOT_CHOSEN,
  isChosen: true,
  phase: 'active',
  periodEndAt: '2027-03-12T00:00:00Z',
  plan: 'plus-year',
  quotaBytes: 20 * 2 ** 30,
  usedBytes: 2 ** 30,
}
const PLUS = {
  id: 'plus-year',
  name: 'Plus',
  quotaBytes: 20 * 2 ** 30,
  priceCents: 12000,
  currency: 'USD',
  period: 'year',
}
const SERVER_AWAY = new PluginRefusal('unavailable', 'the server is away', 503)

type Identity = Result<typeof GARDENER | undefined, string>

function createPhone(answers: Parameters<typeof createPluginFetch>[0]) {
  const phone: { identity: Identity } = { identity: asValue(GARDENER) }
  const plugin = createPluginFetch(answers)
  const storage = createMemoryStorage()
  const start = () =>
    createSubscriptionApi(
      createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch),
      'test.account.service',
      {
        storage,
        identity: { getIdentity: () => Promise.resolve(phone.identity) },
        storeName: 'googlePlay',
      },
    )
  return Object.assign(phone, { plugin, start })
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-12-23T12:00:00Z') })
})

afterEach(() => {
  vi.useRealTimers()
})

describe('the first read of the subscription', () => {
  it('says once why neither the subscription nor the plans could be read', async () => {
    const phone = createPhone({ GetSubscription: SERVER_AWAY, ListPlans: SERVER_AWAY })

    expect(await phone.start().read()).toBe('the server is away')
  })

  it('reads the subscription again once the plans chose the account server', async () => {
    let isChosen = false
    const phone = createPhone({
      GetSubscription: () => (isChosen ? ACTIVE : NOT_CHOSEN),
      ListPlans: () => {
        isChosen = true
        return { plans: [PLUS] }
      },
    })
    const api = phone.start()

    expect(await api.read()).toBe('')

    expect(api.known.value?.subscription?.planId).toBe('plus-year')
    expect(api.known.value?.choice?.isChosen).toBe(true)
    expect(phone.plugin.getRequests('GetSubscription')).toHaveLength(2)
  })

  it('does not know whether there is a subscription while the account server is not chosen', async () => {
    const phone = createPhone({ GetSubscription: NOT_CHOSEN, ListPlans: SERVER_AWAY })
    const api = phone.start()

    expect(await api.read()).toBe('the server is away')

    expect(api.known.value).toBeUndefined()
  })
})

describe('a read of which one part failed', () => {
  it('keeps the plans when only the subscription could not be read', async () => {
    const answers = { GetSubscription: SERVER_AWAY as object, ListPlans: { plans: [PLUS] } }
    const phone = createPhone({ ...answers, GetSubscription: () => answers.GetSubscription })
    const api = phone.start()

    expect(await api.read()).toBe('the server is away')

    expect(api.known.value?.subscription).toBeUndefined()
    expect(api.known.value?.plans.map((one) => one.id)).toStrictEqual(['plus-year'])
  })

  it('leaves the last subscription when the identity could not be read', async () => {
    const phone = createPhone({ GetSubscription: ACTIVE, ListPlans: { plans: [PLUS] } })
    const api = phone.start()
    await api.read()
    phone.identity = asFailure('the core stopped')

    expect(await api.read()).toBe('the core stopped')

    expect(api.known.value?.subscription?.planId).toBe('plus-year')
  })
})

describe('the kept subscription', () => {
  it('is known after a restart, and not for another identity', async () => {
    const phone = createPhone({ GetSubscription: ACTIVE, ListPlans: { plans: [PLUS] } })
    await phone.start().read()

    const restarted = phone.start()
    await flushPromises()
    expect(restarted.known.value?.subscription?.date).toBe('2027-03-12T00:00:00Z')

    phone.identity = asValue(BAKER)
    restarted.reloadForIdentity()
    expect(restarted.known.value).toBeUndefined()
    await flushPromises()
    expect(restarted.known.value).toBeUndefined()
  })

  it('reads only the public plans on a phone without an identity', async () => {
    const phone = createPhone({ GetSubscription: ACTIVE, ListPlans: { plans: [PLUS] } })
    phone.identity = asValue(undefined)
    const api = phone.start()
    await flushPromises()

    expect(await api.read()).toBe('')

    expect(api.hasNoIdentity.value).toBe(true)
    expect(api.known.value).toBeUndefined()
    expect(api.plans.value.map((one) => one.id)).toStrictEqual(['plus-year'])
    expect(phone.plugin.getRequests('ListPlans')).toHaveLength(1)
    expect(phone.plugin.getRequests('GetSubscription')).toHaveLength(0)
  })

  it('drops a public list that arrives after the phone acquires an identity', async () => {
    const phone = createPhone({
      ListPlans: () => {
        phone.identity = asValue(GARDENER)
        return { plans: [PLUS] }
      },
    })
    phone.identity = asValue(undefined)
    const api = phone.start()
    await api.read()
    expect(api.known.value).toBeUndefined()
    expect(api.plans.value).toEqual([])
    expect(api.hasNoIdentity.value).toBe(false)
  })
})

describe('an answer that arrives after the identity of the phone changed', () => {
  it.each([
    ['another one', asValue(BAKER)],
    ['none', asValue(undefined)],
  ])('is neither shown nor kept when the phone has %s', async (_kind, identity) => {
    const phone = createPhone({
      GetSubscription: () => {
        phone.identity = identity
        return ACTIVE
      },
      ListPlans: { plans: [PLUS] },
    })
    const api = phone.start()

    expect(await api.read()).toBe('')
    expect(api.known.value).toBeUndefined()

    phone.identity = asValue(GARDENER)
    const restarted = phone.start()
    await flushPromises()
    expect(restarted.known.value).toBeUndefined()
  })
})

describe('a read of the subscription alone', () => {
  it('brings the subscription and keeps the plans, which it does not ask for', async () => {
    const phone = createPhone({ GetSubscription: ACTIVE, ListPlans: { plans: [PLUS] } })
    const api = phone.start()
    await api.read()

    expect(await api.refresh()).toBe('')

    expect(api.current.value?.planId).toBe('plus-year')
    expect(api.isConfirmed.value).toBe(true)
    expect(api.known.value?.plans).toHaveLength(1)
    expect(phone.plugin.getRequests('ListPlans')).toHaveLength(1)
  })

  it('leaves the subscription not known while the account server is not chosen', async () => {
    const api = createPhone({ GetSubscription: NOT_CHOSEN }).start()

    await api.refresh()

    expect(api.current.value).toBeUndefined()
  })

  it('asks nothing without an identity', async () => {
    const phone = createPhone({ GetSubscription: ACTIVE })
    phone.identity = asValue(undefined)
    const api = phone.start()

    await api.refresh()

    expect(phone.plugin.getRequests('GetSubscription')).toHaveLength(0)
    expect(api.current.value).toBeNull()
  })

  it('keeps the last subscription without a confirmation when it fails', async () => {
    let answer: unknown = ACTIVE
    const api = createPhone({ GetSubscription: () => answer }).start()
    await api.refresh()
    answer = SERVER_AWAY

    expect(await api.refresh()).toBe('the server is away')

    expect(api.current.value?.state).toBe('active')
    expect(api.isConfirmed.value).toBe(false)
  })
})
