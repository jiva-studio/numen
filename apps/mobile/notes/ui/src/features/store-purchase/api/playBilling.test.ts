/** What the page gets from Google Play: the answers of the native plugin as results, and the watch of its event. */
import { describe, expect, it, vi } from 'vitest'
import type { PlanOffer } from '../lib/offeredPlans'
import { createPlayBillingApi, type PlayBillingPlugin, type StorePurchase } from './playBilling'

const OFFER: PlanOffer = {
  productId: 'sync_100gb',
  basePlanId: 'monthly',
  price: '4,99 €',
  priceMicros: 4_990_000,
  currency: 'EUR',
}
const PURCHASE: StorePurchase = {
  purchaseToken: 'token-1',
  isAcknowledged: false,
  purchasedAt: 1_700_000_000_000,
}
const REQUEST: Parameters<PlayBillingPlugin['purchase']>[0] = {
  productId: 'sync_100gb',
  basePlanId: 'monthly',
  purchaserId: 'purchaser-1',
}
const FAILED = { ok: false, error: 'failed' }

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
  return { plugin, listeners, reportPurchase, api: createPlayBillingApi(plugin) }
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
  it('returns the token of the purchase and gives Google the purchaser', async () => {
    const { api, plugin } = createPlugin()
    plugin.purchase.mockResolvedValue({ result: 'purchased', purchaseToken: 'token-1' })

    expect(await api.purchase(REQUEST)).toStrictEqual({
      ok: true,
      value: { result: 'purchased', purchaseToken: 'token-1' },
    })
    expect(plugin.purchase).toHaveBeenCalledExactlyOnceWith(REQUEST)
  })

  it('returns a cancelled purchase as an answer, not as a failure', async () => {
    const { api } = createPlugin()

    expect(await api.purchase(REQUEST)).toStrictEqual({ ok: true, value: { result: 'cancelled' } })
  })

  it('fails when the phone rejects the call, whatever it says', async () => {
    const { api, plugin } = createPlugin()
    plugin.purchase.mockRejectedValue(new Error('"PlayBilling" plugin is not implemented on ios'))

    expect(await api.purchase(REQUEST)).toStrictEqual(FAILED)
  })
})

describe('createPlayBillingApi getPurchases', () => {
  it('returns the purchases of the Google account', async () => {
    const { api } = createPlugin()

    expect(await api.getPurchases()).toStrictEqual({ ok: true, value: [PURCHASE] })
  })

  it('fails when the phone rejects the call', async () => {
    const { api, plugin } = createPlugin()
    plugin.getPurchases.mockRejectedValue(new Error('failed'))

    expect(await api.getPurchases()).toStrictEqual(FAILED)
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

      const failure = { ok: false, error: code }
      expect(await api.getOffers(['sync_100gb'])).toStrictEqual(failure)
      expect(await api.purchase(REQUEST)).toStrictEqual(failure)
      expect(await api.getPurchases()).toStrictEqual(failure)
    },
  )

  it.each([
    createRejection('UNIMPLEMENTED'),
    createRejection('toString'),
    undefined,
    'noConnection',
  ])('returns no reason it does not know: %s', async (rejection) => {
    const { api, plugin } = createPlugin()
    plugin.getPurchases.mockRejectedValue(rejection)

    expect(await api.getPurchases()).toStrictEqual(FAILED)
  })
})

describe('createPlayBillingApi watchPurchases', () => {
  it('calls the listener on each purchase until the watch stops', async () => {
    const { api, plugin, listeners, reportPurchase } = createPlugin()
    const onChange = vi.fn<() => void>()

    const stop = api.watchPurchases(onChange)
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

    const stop = api.watchPurchases(() => undefined)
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
      const stop = api.watchPurchases(() => undefined)
      stop()
      await new Promise((resolve) => setTimeout(resolve, 0))
    } finally {
      process.off('unhandledRejection', onUnhandled)
    }

    expect(onUnhandled).not.toHaveBeenCalled()
  })
})
