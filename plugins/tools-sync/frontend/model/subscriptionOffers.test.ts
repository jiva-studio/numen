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
  it('offers plan changes only when ready and active', () => {
    const account = createAccount()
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
        size: '100 GB',
        price: '$10',
        periodPrice: '$10',
        isChargedNow: true,
      },
      {
        id: 'plus-yearly',
        period: 'year',
        size: '100 GB',
        price: '$8',
        periodPrice: '$96',
        isChargedNow: true,
      },
    ])
  })

  it('uses the full period price for a change at the same quota', () => {
    const account = createAccount()
    account.plans.value = [PLUS, PLUS_YEARLY]
    account.quotaBytes.value = PLUS.quotaBytes
    account.phase.value = 'active'
    account.status.value = 'ready'
    account.plan.value = PLUS.id
    const offers = useSubscriptionOffers(account)

    expect(offers.changeOffers.value.map((offer) => offer.isChargedNow)).toEqual([false, true])
    account.plan.value = 'retired'
    expect(offers.changeOffers.value.map((offer) => offer.isChargedNow)).toEqual([false, false])
  })

  it('finds the current plan by its id among the plans of both periods', () => {
    const account = createAccount()
    account.plans.value = [PLUS, PLUS_YEARLY]
    account.phase.value = 'active'
    account.status.value = 'ready'
    account.plan.value = 'plus-yearly'
    const offers = useSubscriptionOffers(account)

    expect(offers.currentOffer.value?.id).toBe('plus-yearly')
    expect(offers.saving.value).toBe('Save 20%')
  })

  it('allows managing only when ready with a known non-empty, non-none phase', () => {
    const account = createAccount()
    const offers = useSubscriptionOffers(account)

    account.status.value = 'unreachable'
    account.phase.value = 'active'
    expect(offers.canManage.value).toBe(false)

    account.status.value = 'ready'
    account.phase.value = ''
    expect(offers.canManage.value).toBe(false)

    account.phase.value = 'none'
    expect(offers.canManage.value).toBe(false)

    account.phase.value = 'active'
    expect(offers.canManage.value).toBe(true)
  })
})
