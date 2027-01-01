/** When the offers of Google Play are loaded. */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { effectScope, shallowRef } from 'vue'
import type { SubscriptionPlan } from '@/entities/subscription'
import { createManualTimer } from '@/shared/testing/manualTimer'
import { returnToApp } from '@/shared/testing/screen'
import { createPurchasePhone } from '@/testing/settings/purchasePhone'
import { useOfferRefresh } from './useOfferRefresh'
import { useStorePurchase } from './useStorePurchase'

let scope = effectScope()

async function startRefresh() {
  const { store, purchases, subscription } = await createPurchasePhone()
  const plans = shallowRef<readonly SubscriptionPlan[]>(subscription.known.value?.plans ?? [])
  scope = effectScope()
  scope.run(() => {
    const purchase = useStorePurchase({
      purchases,
      subscription,
      timer: createManualTimer().timer,
      getAccount: () => 'invented',
      reloadIdentity: async () => undefined,
    })
    useOfferRefresh(purchase, () => plans.value)
  })
  await flushPromises()
  return { plans, countLoads: () => store.countCalls('getOffers') }
}

afterEach(() => scope.stop())

describe('useOfferRefresh', () => {
  it('loads the offers at once and on each return to the app, until its scope stops', async () => {
    const { countLoads } = await startRefresh()
    expect(countLoads()).toBe(1)

    returnToApp()
    await flushPromises()
    expect(countLoads()).toBe(2)

    scope.stop()
    returnToApp()
    await flushPromises()
    expect(countLoads()).toBe(2)
  })

  it('loads the offers again only for plans of other products', async () => {
    const { plans, countLoads } = await startRefresh()

    plans.value = [...plans.value]
    await flushPromises()
    expect(countLoads()).toBe(1)

    plans.value = plans.value.slice(1)
    await flushPromises()
    expect(countLoads()).toBe(2)
  })
})
