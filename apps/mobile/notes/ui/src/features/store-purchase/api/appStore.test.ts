/** What the page asks of the AppStore plugin, and what it makes of the answers. */
import { describe, expect, it, vi } from 'vitest'
import { createAppStoreApi } from './appStore'

type AppStorePlugin = NonNullable<Parameters<typeof createAppStoreApi>[1]>

const SUBSCRIPTIONS = 'https://apps.apple.com/account/subscriptions'
const REFERENCE = { purchaseId: '1000', purchaseToken: 'signed-1', purchaserId: 'purchaser-1' }
const PURCHASE = { ...REFERENCE, productId: 'numen_plus_monthly', isAcknowledged: false, purchasedAt: 1_000 }

function createPlugin() {
  const remove = vi.fn(() => Promise.resolve())
  const plugin = {
    getOffers: vi.fn<AppStorePlugin['getOffers']>(() => Promise.resolve({ offers: [] })),
    purchase: vi.fn<AppStorePlugin['purchase']>(() => Promise.resolve({ result: 'cancelled' })),
    getPurchases: vi.fn<AppStorePlugin['getPurchases']>(() =>
      Promise.resolve({ purchases: [PURCHASE] }),
    ),
    syncPurchases: vi.fn(() => Promise.resolve({})),
    finishPurchase: vi.fn(() => Promise.resolve({})),
    openManagement: vi.fn(() => Promise.resolve({})),
    openPaymentMethod: vi.fn(() => Promise.resolve({})),
    addListener: vi.fn((_event: string, _listener: (event: { productId: string }) => void) =>
      Promise.resolve({ remove }),
    ),
  }
  return { plugin, remove, api: createAppStoreApi(SUBSCRIPTIONS, plugin) }
}

const rejectWith =
  (code: string, message = 'StoreKitError.invented') =>
  () =>
    Promise.reject(Object.assign(new Error(message), { code }))

describe('createAppStoreApi', () => {
  it('gives the App Store the product and the purchaser alone', async () => {
    const { api, plugin } = createPlugin()
    plugin.purchase.mockResolvedValue({ result: 'purchased', purchase: REFERENCE })

    const bought = await api.purchase({
      productId: 'numen_plus_monthly',
      basePlanId: '',
      purchaserId: 'purchaser-1',
      replaced: {
        productId: 'numen_light_monthly',
        purchaseToken: 'signed-0',
        change: { tier: 'higher', isSamePeriod: true },
      },
    })

    expect(bought).toStrictEqual({
      ok: true,
      value: { result: 'purchased', purchase: REFERENCE },
    })
    expect(plugin.purchase).toHaveBeenCalledExactlyOnceWith({
      productId: 'numen_plus_monthly',
      purchaserId: 'purchaser-1',
    })
  })

  it.each([
    ['higher', 'atOnce'],
    ['same', 'atPeriodEnd'],
    ['lower', 'atPeriodEnd'],
  ] as const)('starts a plan of a %s tier %s', (tier, start) => {
    const { api } = createPlugin()

    expect(api.getPlanStart({ tier, isSamePeriod: false })).toBe(start)
  })

  it('returns the purchases of the Apple Account', async () => {
    const { api } = createPlugin()

    expect(await api.getPurchases()).toStrictEqual({ ok: true, value: [PURCHASE] })
  })

  it('returns the error of StoreKit with a failure that has no reason of its own', async () => {
    const { api, plugin } = createPlugin()
    plugin.getOffers.mockImplementation(rejectWith('failed', 'StoreKitError.unknown'))

    expect(await api.getOffers(['numen_plus_monthly'])).toStrictEqual({
      ok: false,
      error: { reason: 'failed', message: 'StoreKitError.unknown' },
    })
  })

  it('returns "returned" when the sheet of the subscriptions closes', async () => {
    const { api, plugin } = createPlugin()

    expect(await api.openManagement('numen_plus_monthly')).toStrictEqual({
      ok: true,
      value: 'returned',
    })
    expect(plugin.openManagement).toHaveBeenCalledExactlyOnceWith({
      subscriptionsUrl: SUBSCRIPTIONS,
    })
  })

  it.each([
    ['noConnection', { reason: 'noConnection' }],
    ['billingUnavailable', { reason: 'billingUnavailable' }],
    ['notOffered', { reason: 'notOffered' }],
    ['UNIMPLEMENTED', { reason: 'failed', message: 'StoreKitError.invented' }],
  ])('answers a rejection with %s by %o', async (code, error) => {
    const { api, plugin } = createPlugin()
    plugin.syncPurchases.mockImplementation(rejectWith(code))

    expect(await api.syncPurchases()).toStrictEqual({ ok: false, error })
  })

  it('does not fail when the App Store finishes no purchase', async () => {
    const { api, plugin } = createPlugin()
    plugin.finishPurchase.mockImplementation(rejectWith('failed'))

    await expect(api.finishPurchase('1000')).resolves.toBeUndefined()
    expect(plugin.finishPurchase).toHaveBeenCalledExactlyOnceWith({ purchaseId: '1000' })
  })

  it('calls the listener with each plan chosen in the App Store until the watch stops', async () => {
    const { api, plugin, remove } = createPlugin()
    const listener = vi.fn()

    const stop = api.events.watchPlanChoices(listener)
    const [event, tell] = plugin.addListener.mock.calls[0] ?? []
    tell?.({ productId: 'numen_max_yearly' })
    stop()

    expect(event).toBe('purchaseIntent')
    expect(listener).toHaveBeenCalledExactlyOnceWith('numen_max_yearly')
    await vi.waitFor(() => expect(remove).toHaveBeenCalledOnce())
  })
})
