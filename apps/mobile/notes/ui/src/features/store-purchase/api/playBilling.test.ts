/** What the page gets from Google Play: the answers of the native plugin as results, and the watch of its event. */
import { describe, expect, it, vi } from 'vitest'
import type { PlanOffer } from '../lib/offeredPlans'
import { createPlayBillingApi, type PlayBillingPlugin } from './playBilling'

const OFFER: PlanOffer = {
  productId: 'sync_100gb',
  basePlanId: 'monthly',
  price: '4,99 €',
  priceMicros: 4_990_000,
  currency: 'EUR',
}
const PURCHASE = {
  productId: 'sync_100gb',
  purchaseToken: 'token-1',
  isAcknowledged: false,
  purchasedAt: 1_700_000_000_000,
}
const REQUEST: Parameters<PlayBillingPlugin['purchase']>[0] = {
  productId: 'sync_100gb',
  basePlanId: 'monthly',
  purchaserId: 'purchaser-1',
}
const SUBSCRIPTIONS = 'https://play.google.com/store/account/subscriptions'
const FAILED = { ok: false, error: { reason: 'failed' } }

const createRejection = (code: string): Error => Object.assign(new Error(code), { code })

function createPlugin() {
  const listeners = new Set<() => void>()
  const remove = vi.fn<() => Promise<void>>()
  const plugin = {
    getOffers: vi.fn<PlayBillingPlugin['getOffers']>(async () => ({ offers: [OFFER] })),
    purchase: vi.fn<PlayBillingPlugin['purchase']>(async () => ({ result: 'cancelled' })),
    getPurchases: vi.fn<PlayBillingPlugin['getPurchases']>(async () => ({ purchases: [PURCHASE] })),
    addListener: vi.fn<PlayBillingPlugin['addListener']>(async (_event, listener) => {
      listeners.add(listener)
      remove.mockImplementation(async () => {
        listeners.delete(listener)
      })
      return { remove }
    }),
  }
  const reportPurchase = (): void => listeners.forEach((listener) => listener())
  const openLink = vi.fn<(url: string) => void>()
  const api = createPlayBillingApi({ subscriptionsUrl: SUBSCRIPTIONS, openLink }, plugin)
  return { plugin, listeners, reportPurchase, openLink, api }
}

describe('createPlayBillingApi getOffers', () => {
  it('returns the offers of Google for the products', async () => {
    const { api, plugin } = createPlugin()

    expect(await api.getOffers(['sync_100gb', 'sync_1tb'])).toStrictEqual({
      ok: true,
      value: [OFFER],
    })
    expect(plugin.getOffers).toHaveBeenCalledExactlyOnceWith({
      productIds: ['sync_100gb', 'sync_1tb'],
    })
  })

  it('fails when the phone rejects the call', async () => {
    const { api, plugin } = createPlugin()
    plugin.getOffers.mockRejectedValue(new Error('failed'))

    expect(await api.getOffers(['sync_100gb'])).toStrictEqual(FAILED)
  })
})

describe('createPlayBillingApi purchase', () => {
  it('returns the token of the purchase, also as its id, and gives Google the purchaser', async () => {
    const { api, plugin } = createPlugin()
    plugin.purchase.mockResolvedValue({ result: 'purchased', purchaseToken: 'token-1' })

    expect(await api.purchase(REQUEST)).toStrictEqual({
      ok: true,
      value: {
        result: 'purchased',
        purchase: { purchaseId: 'token-1', purchaseToken: 'token-1' },
      },
    })
    expect(plugin.purchase).toHaveBeenCalledExactlyOnceWith(REQUEST)
  })

  it.each([
    ['a higher plan of the same period', 'sync_1tb', 'higher', true, 'chargeProratedPrice'],
    ['a higher plan of the other period', 'sync_1tb', 'higher', false, 'withTimeProration'],
    ['a lower plan', 'sync_10gb', 'lower', true, 'withTimeProration'],
    ['the other period of the same plan', 'sync_100gb', 'same', false, 'withoutProration'],
  ] as const)(
    'names the purchase Google replaces and how for %s',
    async (_plan, productId, tier, isSamePeriod, replacementMode) => {
      const { api, plugin } = createPlugin()
      const offer = { productId, basePlanId: 'yearly', purchaserId: 'purchaser-1' }
      const change = { tier, isSamePeriod }

      await api.purchase({
        ...offer,
        replaced: { productId: 'sync_100gb', purchaseToken: 'token-1', change },
      })

      expect(plugin.purchase).toHaveBeenCalledExactlyOnceWith({
        ...offer,
        oldPurchaseToken: 'token-1',
        oldProductId: 'sync_100gb',
        replacementMode,
      })
    },
  )

  it('returns a cancelled purchase as an answer, not as a failure', async () => {
    const { api } = createPlugin()

    expect(await api.purchase(REQUEST)).toStrictEqual({ ok: true, value: { result: 'cancelled' } })
  })

  it('fails with what the phone says when it rejects the call', async () => {
    const { api, plugin } = createPlugin()
    const message = '"PlayBilling" plugin is not implemented on ios'
    plugin.purchase.mockRejectedValue(new Error(message))

    expect(await api.purchase(REQUEST)).toStrictEqual({
      ok: false,
      error: { reason: 'failed', message },
    })
  })
})

describe('createPlayBillingApi getPlanStart', () => {
  it.each([
    ['higher', 'atOnce'],
    ['lower', 'atOnce'],
    ['same', 'chargedAtPeriodEnd'],
  ] as const)('starts a plan of a %s tier %s', (tier, start) => {
    const { api } = createPlugin()

    expect(api.getPlanStart({ tier, isSamePeriod: false })).toBe(start)
  })
})

describe('createPlayBillingApi getPurchases', () => {
  it('returns the purchases of the Google account with their tokens as ids', async () => {
    const { api } = createPlugin()

    expect(await api.getPurchases()).toStrictEqual({
      ok: true,
      value: [{ ...PURCHASE, purchaseId: 'token-1' }],
    })
  })

  it('fails when the phone rejects the call', async () => {
    const { api, plugin } = createPlugin()
    plugin.getPurchases.mockRejectedValue(new Error('failed'))

    expect(await api.getPurchases()).toStrictEqual(FAILED)
  })
})

describe.each(['openManagement', 'openPaymentMethod'] as const)(
  'createPlayBillingApi %s',
  (open) => {
    it('opens the page of the product and the app', async () => {
      const { api, openLink } = createPlugin()

      expect(await api[open]('plus')).toStrictEqual({ ok: true, value: undefined })

      expect(openLink).toHaveBeenCalledExactlyOnceWith(
        'https://play.google.com/store/account/subscriptions?sku=plus&package=md.numen.notes',
      )
    })

    it('encodes the product', async () => {
      const { api, openLink } = createPlugin()

      await api[open]('plus&package=a b')

      const { searchParams } = new URL(openLink.mock.calls[0]?.[0] ?? '')
      expect([...searchParams]).toEqual([
        ['sku', 'plus&package=a b'],
        ['package', 'md.numen.notes'],
      ])
    })

    it('opens the page of all subscriptions when the product is not known', async () => {
      const { api, openLink } = createPlugin()

      await api[open]('')

      expect(openLink).toHaveBeenCalledExactlyOnceWith(SUBSCRIPTIONS)
    })
  },
)

describe('createPlayBillingApi with nothing to do in Google Play', () => {
  it('asks the phone nothing to sync the purchases or to finish one', async () => {
    const { api, plugin } = createPlugin()

    expect(await api.syncPurchases()).toStrictEqual({ ok: true, value: undefined })
    await api.finishPurchase('token-1')

    for (const call of Object.values(plugin)) expect(call).not.toHaveBeenCalled()
  })
})

describe('createPlayBillingApi failures', () => {
  it.each(['noConnection', 'billingUnavailable', 'notOffered', 'failed'])(
    'returns the reason %s of the phone from every call',
    async (code) => {
      const { api, plugin } = createPlugin()
      plugin.getOffers.mockRejectedValue(createRejection(code))
      plugin.purchase.mockRejectedValue(createRejection(code))
      plugin.getPurchases.mockRejectedValue(createRejection(code))

      const failure = { ok: false, error: { reason: code } }
      expect(await api.getOffers(['sync_100gb'])).toStrictEqual(failure)
      expect(await api.purchase(REQUEST)).toStrictEqual(failure)
      expect(await api.getPurchases()).toStrictEqual(failure)
    },
  )

  it.each([
    [createRejection('UNIMPLEMENTED'), { reason: 'failed', message: 'UNIMPLEMENTED' }],
    [createRejection('toString'), { reason: 'failed', message: 'toString' }],
    [new Error(''), { reason: 'failed' }],
    [undefined, { reason: 'failed' }],
    ['noConnection', { reason: 'failed' }],
  ])('returns no reason it does not know: %s', async (rejection, error) => {
    const { api, plugin } = createPlugin()
    plugin.getPurchases.mockRejectedValue(rejection)

    expect(await api.getPurchases()).toStrictEqual({ ok: false, error })
  })
})

describe('createPlayBillingApi watchPurchases', () => {
  it('calls the listener on each purchase until the watch stops', async () => {
    const { api, plugin, listeners, reportPurchase } = createPlugin()
    const onChange = vi.fn<() => void>()

    const stop = api.events.watchPurchases(onChange)
    await vi.waitFor(() => expect(listeners.size).toBe(1))
    reportPurchase()
    reportPurchase()

    expect(plugin.addListener).toHaveBeenCalledExactlyOnceWith(
      'purchasesChanged',
      expect.any(Function),
    )
    expect(onChange).toHaveBeenCalledTimes(2)

    stop()
    await vi.waitFor(() => expect(listeners.size).toBe(0))
  })

  it('leaves no listener when the watch stops before the phone has added it', async () => {
    const { api, plugin, listeners } = createPlugin()
    const remove = vi.fn<() => Promise<void>>(async () => listeners.clear())
    let finishAdding = (): void => undefined
    plugin.addListener.mockImplementation(
      (_event, listener) =>
        new Promise((resolve) => {
          finishAdding = () => {
            listeners.add(listener)
            resolve({ remove })
          }
        }),
    )

    const stop = api.events.watchPurchases(() => undefined)
    stop()
    finishAdding()

    await vi.waitFor(() => expect(remove).toHaveBeenCalledTimes(1))
    expect(listeners.size).toBe(0)
  })

  it('goes on without the event when the phone does not add the listener', async () => {
    const { api, plugin } = createPlugin()
    const onUnhandled = vi.fn<(reason: unknown) => void>()
    process.on('unhandledRejection', onUnhandled)
    plugin.addListener.mockRejectedValue(new Error('not implemented'))

    try {
      const stop = api.events.watchPurchases(() => undefined)
      stop()
      await new Promise((resolve) => setTimeout(resolve, 0))
    } finally {
      process.off('unhandledRejection', onUnhandled)
    }

    expect(onUnhandled).not.toHaveBeenCalled()
  })
})
