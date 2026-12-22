import { describe, expect, it } from 'vitest'
import { asFailure, asValue } from '@numen/result'
import type { SubscriptionApi } from '@/entities/subscription'
import { useSubscription } from './useSubscription'

const ACCOUNT: SubscriptionApi = {
  getSubscription: () =>
    Promise.resolve(
      asValue({
        subscription: { planId: 'plus-year', date: '12 March 2027', storage: '1 GB of 100 GB', state: 'active' },
        choice: { isChosen: true, role: 'owner' },
      }),
    ),
  listPlans: () => Promise.resolve(asFailure('the plans could not be read')),
}

describe('useSubscription', () => {
  it('keeps the failure of the plans when the subscription is read', async () => {
    const sub = useSubscription(ACCOUNT)

    await sub.load()

    expect(sub.state.subscription.value?.planId).toBe('plus-year')
    expect(sub.state.problem.value).toBe('the plans could not be read')
  })
})
