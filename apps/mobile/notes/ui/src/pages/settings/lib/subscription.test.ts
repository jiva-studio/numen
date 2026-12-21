import { describe, expect, it } from 'vitest'
import { getSavingText, readPlans, readSubscription, type ServedSubscription } from './subscription'

const GB = 2 ** 30

const served = (overrides: Partial<ServedSubscription>): ServedSubscription => ({
  hasIdentity: true,
  phase: 'active',
  actions: ['changePlan'],
  periodEndAt: '2027-03-12T00:00:00Z',
  writesEndAt: '2027-01-04T00:00:00Z',
  deleteAt: '2027-04-12T00:00:00Z',
  plan: 'plus-year',
  quotaBytes: 100 * GB,
  usedBytes: 12.4 * GB,
  ...overrides,
})

describe('readPlans', () => {
  it('names each plan by its size and its price for its period', () => {
    const plans = readPlans([
      { id: 'plus-month', quotaBytes: 100 * GB, priceCents: 500, currency: 'USD', period: 'month' },
      { id: 'plus-year', quotaBytes: 100 * GB, priceCents: 4850, currency: 'CHF', period: 'year' },
    ])

    expect(plans.map((one) => [one.size, one.price, one.isYearly])).toEqual([
      ['100 GB', '$5 / month', false],
      ['100 GB', '48.50 CHF / year', true],
    ])
  })
})

describe('getSavingText', () => {
  it('says the smallest saving of a year among the sizes', () => {
    const plans = readPlans([
      { id: 'a-month', quotaBytes: 10 * GB, priceCents: 200, currency: 'USD', period: 'month' },
      { id: 'a-year', quotaBytes: 10 * GB, priceCents: 1900, currency: 'USD', period: 'year' },
      { id: 'b-month', quotaBytes: 100 * GB, priceCents: 500, currency: 'USD', period: 'month' },
      { id: 'b-year', quotaBytes: 100 * GB, priceCents: 4800, currency: 'USD', period: 'year' },
    ])

    expect(getSavingText(plans)).toBe('Save 20%')
  })

  it('says nothing when a size is not sold by the year', () => {
    const plans = readPlans([
      { id: 'a-month', quotaBytes: 10 * GB, priceCents: 200, currency: 'USD', period: 'month' },
    ])

    expect(getSavingText(plans)).toBe('')
  })
})

describe('readSubscription', () => {
  it('reads an active subscription with the date it renews and the space used', () => {
    expect(readSubscription(served({}))).toEqual({
      planId: 'plus-year',
      date: '12 March 2027',
      storage: '12.4 GB of 100 GB',
      state: 'active',
      canResume: false,
      canChangePlan: true,
    })
  })

  it('reads a cancelled, an unpaid and an expired subscription with the date that matters to each', () => {
    expect(readSubscription(served({ isCanceled: true, actions: ['resume'] }))).toMatchObject({
      state: 'cancelled',
      date: '12 March 2027',
      canResume: true,
    })
    expect(readSubscription(served({ phase: 'grace' }))).toMatchObject({ state: 'paymentFailed', date: '4 January 2027' })
    expect(readSubscription(served({ phase: 'readOnly' }))).toMatchObject({ state: 'expired', date: '12 April 2027' })
  })

  it('reads no subscription without an identity, without a plan, or once it is deleted', () => {
    expect(readSubscription(served({ hasIdentity: false }))).toBeNull()
    expect(readSubscription(served({ phase: 'none' }))).toBeNull()
    expect(readSubscription(served({ phase: '' }))).toBeNull()
    expect(readSubscription(served({ phase: 'deleted' }))).toBeNull()
  })
})
