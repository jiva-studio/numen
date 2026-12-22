import { describe, expect, it } from 'vitest'
import { readChoice, readPlans, readSubscription, type ServedSubscription } from './subscription'

const GB = 2 ** 30

const served = (overrides: Partial<ServedSubscription>): ServedSubscription => ({
  hasIdentity: true,
  phase: 'active',
  periodEndAt: '2027-03-12T00:00:00Z',
  writesEndAt: '2027-01-04T00:00:00Z',
  deleteAt: '2027-04-12T00:00:00Z',
  plan: 'plus-year',
  quotaBytes: 100 * GB,
  usedBytes: 12.4 * GB,
  ...overrides,
})

describe('readPlans', () => {
  it('reads the name without Numen in front, the size, the usage and the price for the period of each plan', () => {
    const plans = readPlans([
      { id: 'plus-month', name: 'Numen Plus', quotaBytes: 100 * GB, priceCents: 500, currency: 'USD', period: 'month', usageMultiple: 5 },
      { id: 'plus-year', name: 'Plus', quotaBytes: 100 * GB, priceCents: 4850, currency: 'CHF', period: 'year' },
    ])

    expect(plans.map((one) => [one.name, one.size, one.usageMultiple, one.price, one.isYearly])).toEqual([
      ['Plus', '100 GB', 5, '$5 / month', false],
      ['Plus', '100 GB', 0, '48.50 CHF / year', true],
    ])
  })
})

describe('readSubscription', () => {
  it('reads an active subscription with the date it renews and the space used', () => {
    expect(readSubscription(served({}))).toEqual({
      planId: 'plus-year',
      date: '12 March 2027',
      storage: '12.4 GB of 100 GB',
      state: 'active',
    })
  })

  it('reads a cancelled, an unpaid and an expired subscription with the date that matters to each', () => {
    expect(readSubscription(served({ isCanceled: true }))).toMatchObject({
      state: 'cancelled',
      date: '12 March 2027',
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

describe('readChoice', () => {
  it('reads the choice of the account server and the role of the identity in its subscription', () => {
    expect(readChoice(served({ isChosen: true, role: 'member' }))).toEqual({ isChosen: true, role: 'member' })
    expect(readChoice(served({ isChosen: false }))).toEqual({ isChosen: false, role: '' })
  })

  it('reads no choice without an identity', () => {
    expect(readChoice(served({ hasIdentity: false, isChosen: true }))).toEqual({ isChosen: false, role: '' })
  })
})
