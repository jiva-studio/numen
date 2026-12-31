/** The stand-in for Google Play when the page runs in a desktop browser under `npm run dev`. */
import { describe, expect, it } from 'vitest'
import { createPlayBillingApi } from './playBilling'
import { createDevPlayBilling } from './playBillingDev'

const REQUEST = { productId: 'sync_100gb', basePlanId: 'monthly', purchaserId: 'purchaser-1' }
const PAGES = { subscriptionsUrl: 'https://example.com/subscriptions', openLink: () => undefined }
const REJECTION = { message: 'billingUnavailable', code: 'billingUnavailable' }

describe('createDevPlayBilling', () => {
  it('rejects every call the way the phone does', async () => {
    const plugin = createDevPlayBilling()

    await expect(plugin.getOffers({ productIds: ['sync_100gb'] })).rejects.toMatchObject(REJECTION)
    await expect(plugin.purchase(REQUEST)).rejects.toMatchObject(REJECTION)
    await expect(plugin.getPurchases()).rejects.toMatchObject(REJECTION)
  })

  it('adds and removes a listener', async () => {
    const handle = await createDevPlayBilling().addListener('purchasesChanged', () => undefined)

    await expect(handle.remove()).resolves.toBeUndefined()
  })
})

describe('PlayBilling in a desktop browser', () => {
  it('fails to read the offers', async () => {
    expect(await createPlayBillingApi(PAGES).getOffers(['sync_100gb'])).toStrictEqual({
      ok: false,
      error: { reason: 'billingUnavailable' },
    })
  })
})
