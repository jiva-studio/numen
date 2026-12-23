import { describe, expect, it, vi } from 'vitest'
import type { SubscriptionResponse } from '../api/subscription'
import { applyAnswer, createAccount } from './subscriptionAccount'
import { useSubscriptionOffers } from './subscriptionOffers'
import { useSubscriptionRenewal } from './subscriptionRenewal'

const GIB = 2 ** 30
const LIGHT = {
  id: 'light',
  name: 'Light',
  quotaBytes: 100 * GIB,
  priceCents: 1000,
  currency: 'USD',
  period: 'month' as const,
}

const useRenewalOf = (patch: Partial<SubscriptionResponse>) => {
  const account = createAccount()
  account.plans.value = [LIGHT]
  applyAnswer(account, {
    hasIdentity: true,
    isChosen: true,
    phase: 'active',
    periodEndAt: '2026-12-23T12:00:00Z',
    writesEndAt: '',
    deleteAt: '',
    plan: 'light',
    quotaBytes: 100 * GIB,
    usedBytes: 0,
    ...patch,
  })
  const offers = useSubscriptionOffers(account)
  return useSubscriptionRenewal({
    account,
    isPurchaseBlocked: false,
    canBuy: offers.canBuy,
    canResume: offers.actions.canResume,
    resume: vi.fn(() => Promise.resolve()),
    startPurchase: vi.fn(() => Promise.resolve()),
  })
}

describe('useSubscriptionRenewal', () => {
  describe.each(['googlePlay', 'appStore', 'other'] as const)('for the store %s', (store) => {
    it('offers nothing for a canceled subscription that runs', () => {
      const renewal = useRenewalOf({ store, isCanceled: true })

      expect(renewal.offer.value).toBeUndefined()
      expect(renewal.canRenew.value).toBe(false)
    })

    it('offers nothing for a canceled subscription that runs even when the server can resume it', () => {
      const renewal = useRenewalOf({ store, isCanceled: true, actions: ['resume'] })

      expect(renewal.offer.value).toBeUndefined()
      expect(renewal.canRenew.value).toBe(false)
    })

    it('offers the same plan after the subscription ended', () => {
      expect(useRenewalOf({ store, phase: 'readOnly' }).offer.value?.id).toBe('light')
    })
  })

  it.each([undefined, 'website'] as const)(
    'offers the same plan for a canceled subscription of the store %s that the server cannot resume',
    (store) => {
      const renewal = useRenewalOf({ store, isCanceled: true })

      expect(renewal.offer.value?.id).toBe('light')
      expect(renewal.canRenew.value).toBe(true)
    },
  )

  it.each(['grace', 'readOnly'] as const)(
    'offers no plan in the phase %s while a payment of a website subscription failed',
    (phase) => {
      expect(
        useRenewalOf({ store: 'website', phase, isPaymentFailed: true }).offer.value,
      ).toBeUndefined()
    },
  )
})
