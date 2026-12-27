import { describe, expect, it } from 'vitest'
import type { SubscriptionResponse } from '../api/subscription'
import { applyAnswer, createAccount } from './subscriptionAccount'
import { useSubscriptionOffers } from './subscriptionOffers'

const GIB = 2 ** 30
const LIGHT = {
  id: 'light',
  name: 'Light',
  quotaBytes: 100 * GIB,
  priceCents: 1000,
  currency: 'USD',
  period: 'month' as const,
}
const LIGHT_YEARLY = { ...LIGHT, id: 'light-yearly', priceCents: 9600, period: 'year' as const }

const STORES = [undefined, 'website', 'googlePlay', 'appStore', 'other'] as const

const useOffersOf = (patch: Partial<SubscriptionResponse>) => {
  const account = createAccount()
  account.plans.value = [LIGHT, LIGHT_YEARLY]
  applyAnswer(account, {
    hasIdentity: true,
    isChosen: true,
    phase: 'readOnly',
    periodEndAt: '2026-11-13T12:00:00Z',
    writesEndAt: '2026-11-13T12:00:00Z',
    deleteAt: '2027-01-12T12:00:00Z',
    plan: 'light',
    quotaBytes: 100 * GIB,
    usedBytes: 0,
    ...patch,
  })
  return useSubscriptionOffers(account)
}

describe('useSubscriptionOffers', () => {
  it('offers plan changes when ready with the server action', () => {
    const account = createAccount()
    account.billing.value = { actions: ['changePlan'] }
    account.plans.value = [LIGHT, LIGHT_YEARLY]
    account.phase.value = 'active'
    account.status.value = 'unreachable'
    const offers = useSubscriptionOffers(account)

    expect(offers.changeOffers.value).toStrictEqual([])

    account.status.value = 'ready'
    expect(offers.buyOffers.value).toStrictEqual([])
    expect(offers.changeOffers.value).toStrictEqual([
      {
        id: 'light',
        period: 'month',
        name: 'Light',
        size: '100 GB',
        price: '$10',
        periodPrice: '$10',
      },
      {
        id: 'light-yearly',
        period: 'year',
        name: 'Light',
        size: '100 GB',
        price: '$8',
        periodPrice: '$96',
      },
    ])
  })

  it('finds the current plan by its id among the plans of both periods', () => {
    const account = createAccount()
    account.billing.value = { actions: ['changePlan'] }
    account.plans.value = [LIGHT, LIGHT_YEARLY]
    account.phase.value = 'active'
    account.status.value = 'ready'
    account.plan.value = 'light-yearly'
    const offers = useSubscriptionOffers(account)

    expect(offers.currentOffer.value?.id).toBe('light-yearly')
    expect(offers.saving.value).toBe('Save 20%')
  })

  it('knows no current plan when the server does not list the plan of the account', () => {
    const offers = useOffersOf({ phase: 'active', actions: ['changePlan'], plan: 'gold' })

    expect(offers.changeOffers.value).toHaveLength(2)
    expect(offers.currentOffer.value).toBeUndefined()
  })

  it.each(['none', 'grace', 'readOnly', 'deleted'] as const)(
    'offers to buy every plan and to change to none in the phase %s',
    (phase) => {
      const offers = useOffersOf({ phase })

      expect(offers.buyOffers.value.map((offer) => offer.id)).toStrictEqual([
        'light',
        'light-yearly',
      ])
      expect(offers.changeOffers.value).toStrictEqual([])
    },
  )

  it('offers nothing without an identity', () => {
    const offers = useOffersOf({ hasIdentity: false, phase: '', actions: ['changePlan'] })

    expect(offers.buyOffers.value).toStrictEqual([])
    expect(offers.changeOffers.value).toStrictEqual([])
  })

  it('offers the portal only when ready with the server action', () => {
    const account = createAccount()
    const offers = useSubscriptionOffers(account)

    account.status.value = 'unreachable'
    account.phase.value = 'active'
    expect(offers.actions.canManage.value).toBe(false)

    account.status.value = 'ready'
    account.phase.value = ''
    expect(offers.actions.canManage.value).toBe(false)

    account.phase.value = 'none'
    expect(offers.actions.canManage.value).toBe(false)

    account.billing.value = { actions: ['openBillingPortal'] }
    expect(offers.actions.canManage.value).toBe(true)
    account.status.value = 'unreachable'
    expect(offers.actions.canManage.value).toBe(false)
  })

  describe.each(STORES)('for the store %s', (store) => {
    it.each(['grace', 'readOnly'] as const)(
      'offers no plan and no key in the phase %s while a payment failed',
      (phase) => {
        const offers = useOffersOf({ phase, store, isPaymentFailed: true })

        expect(offers.canBuy.value).toBe(false)
        expect(offers.buyOffers.value).toStrictEqual([])
        expect(offers.canLinkKey.value).toBe(false)
        expect(offers.canChoosePlan.value).toBe(false)
      },
    )

    it('offers the plans and a key after the subscription ended', () => {
      const offers = useOffersOf({ phase: 'readOnly', store })

      expect(offers.buyOffers.value.map((offer) => offer.id)).toStrictEqual([
        'light',
        'light-yearly',
      ])
      expect(offers.canLinkKey.value).toBe(true)
    })
  })
})
