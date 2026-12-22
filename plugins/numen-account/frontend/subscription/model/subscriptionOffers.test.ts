import { describe, expect, it } from 'vitest'
import { createAccount } from './subscriptionAccount'
import { useSubscriptionOffers } from './subscriptionOffers'

const GIB = 2 ** 30
const PLUS = {
  id: 'plus',
  name: 'Plus',
  quotaBytes: 100 * GIB,
  priceCents: 1000,
  currency: 'USD',
  period: 'month' as const,
}
const PLUS_YEARLY = { ...PLUS, id: 'plus-yearly', priceCents: 9600, period: 'year' as const }

describe('useSubscriptionOffers', () => {
  it('offers plan changes when ready with the server action', () => {
    const account = createAccount()
    account.billing.value = { actions: ['changePlan'] }
    account.plans.value = [PLUS, PLUS_YEARLY]
    account.phase.value = 'active'
    account.status.value = 'unreachable'
    const offers = useSubscriptionOffers(account)

    expect(offers.changeOffers.value).toStrictEqual([])

    account.status.value = 'ready'
    expect(offers.changeOffers.value).toStrictEqual([
      {
        id: 'plus',
        period: 'month',
        name: 'Plus',
        size: '100 GB',
        price: '$10',
        periodPrice: '$10',
      },
      {
        id: 'plus-yearly',
        period: 'year',
        name: 'Plus',
        size: '100 GB',
        price: '$8',
        periodPrice: '$96',
      },
    ])
  })

  it('finds the current plan by its id among the plans of both periods', () => {
    const account = createAccount()
    account.billing.value = { actions: ['changePlan'] }
    account.plans.value = [PLUS, PLUS_YEARLY]
    account.phase.value = 'active'
    account.status.value = 'ready'
    account.plan.value = 'plus-yearly'
    const offers = useSubscriptionOffers(account)

    expect(offers.currentOffer.value?.id).toBe('plus-yearly')
    expect(offers.saving.value).toBe('Save 20%')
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
})
