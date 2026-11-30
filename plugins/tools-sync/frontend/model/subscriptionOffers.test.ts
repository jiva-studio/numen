import { describe, expect, it } from 'vitest'
import { createAccount } from './subscriptionAccount'
import { useSubscriptionOffers } from './subscriptionOffers'

const GIB = 2 ** 30
const PLUS = { id: 'plus', name: 'Plus', quotaBytes: 100 * GIB, priceCents: 1000, currency: 'USD' }

describe('useSubscriptionOffers', () => {
  it('offers plan changes only when ready and active', () => {
    const account = createAccount()
    account.plans.value = [PLUS]
    account.phase.value = 'active'
    account.status.value = 'unreachable'
    const offers = useSubscriptionOffers(account)

    expect(offers.changeOffers.value).toStrictEqual([])

    account.status.value = 'ready'
    expect(offers.changeOffers.value).toStrictEqual([
      { id: 'plus', name: 'Plus', size: '100 GB', price: '$10' },
    ])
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
