import { describe, expect, it } from 'vitest'
import type { Subscription, SubscriptionPlan } from '@/entities/subscription'
import { getPlanChange, getPlanStart, getRunningPlan } from './planChange'

const GB = 2 ** 30

const createPlan = (id: string, quotaBytes: number, isYearly: boolean): SubscriptionPlan => ({
  id,
  name: id,
  quotaBytes,
  usageMultiple: 1,
  isYearly,
  storeProduct: { productId: id, basePlanId: '' },
})

const PLUS = createPlan('plus-month', 20 * GB, false)

function createRecord(
  subscription: Partial<Subscription> = {},
  role: 'owner' | 'member' | '' = 'owner',
): Parameters<typeof getRunningPlan>[0] {
  return {
    accountFingerprint: '3F2A 91C0',
    subscription: {
      planId: 'plus-month',
      date: '',
      usedBytes: 0,
      quotaBytes: 20 * GB,
      state: 'active',
      isCanceled: false,
      store: 'googlePlay',
      ...subscription,
    },
    choice: { isChosen: true, role },
    plans: [PLUS, { ...createPlan('website', 5 * GB, false), storeProduct: null }],
  }
}

describe('getRunningPlan', () => {
  it.each(['active', 'cancelled'] as const)('gives the plan of a subscription that is %s', (state) => {
    expect(getRunningPlan(createRecord({ state }), 'googlePlay')).toBe(PLUS)
  })

  it.each([
    ['whose payment failed', createRecord({ state: 'paymentFailed' })],
    ['on hold', createRecord({ state: 'onHold' })],
    ['that expired', createRecord({ state: 'expired' })],
    ['of another store', createRecord({ store: 'appStore' })],
    ['that another person pays', createRecord({}, 'member')],
    ['of a plan the store does not sell', createRecord({ planId: 'website' })],
    ['of a plan that is not known', createRecord({ planId: 'other' })],
    ['that was never read', undefined],
  ])('gives none for a subscription %s', (_kind, record) => {
    expect(getRunningPlan(record, 'googlePlay')).toBeUndefined()
  })
})

describe('getPlanChange', () => {
  it.each([
    ['higher', 100 * GB, false, true],
    ['higher', 100 * GB, true, false],
    ['same', 20 * GB, true, false],
    ['lower', 2 * GB, false, true],
  ] as const)('is to a %s tier for a plan of %i bytes', (tier, quotaBytes, isYearly, isSamePeriod) => {
    expect(getPlanChange(PLUS, createPlan('other', quotaBytes, isYearly))).toEqual({ tier, isSamePeriod })
  })
})

describe('getPlanStart', () => {
  it.each([
    ['appStore', 'higher', 'atOnce'],
    ['appStore', 'same', 'atPeriodEnd'],
    ['appStore', 'lower', 'atPeriodEnd'],
    ['googlePlay', 'higher', 'atOnce'],
    ['googlePlay', 'same', 'chargedAtPeriodEnd'],
    ['googlePlay', 'lower', 'atOnce'],
  ] as const)('in the store %s is for a %s tier %s', (store, tier, start) => {
    expect(getPlanStart(store, { tier, isSamePeriod: false })).toBe(start)
  })
})
