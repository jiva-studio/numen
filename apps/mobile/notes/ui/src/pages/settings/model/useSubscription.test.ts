import { describe, expect, it } from 'vitest'
import { asFailure, asValue } from '@numen/result'
import type { SubscriptionApi } from '@/entities/subscription'
import { useSubscription } from './useSubscription'

const ACCOUNT: SubscriptionApi = {
  getSubscription: () =>
    Promise.resolve(
      asValue({ planId: 'plus-year', date: '12 March 2027', storage: '1 GB of 100 GB', state: 'active', canResume: false, canChangePlan: true }),
    ),
  listPlans: () => Promise.resolve(asFailure('the plans could not be read')),
  createCheckout: () => Promise.resolve(asFailure('not in the test')),
  changePlan: () => Promise.resolve(asFailure('the account server refused the plan')),
  resume: () => Promise.resolve(asFailure('not in the test')),
  createPortal: () => Promise.resolve(asFailure('not in the test')),
}

describe('useSubscription', () => {
  it('keeps the failure of the plans when the subscription is read', async () => {
    const sub = useSubscription(ACCOUNT, () => undefined)

    await sub.load()

    expect(sub.state.subscription.value?.planId).toBe('plus-year')
    expect(sub.state.problem.value).toBe('the plans could not be read')
  })
})
