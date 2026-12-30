import { afterEach, describe, expect, it } from 'vitest'
import { setLanguage } from '@numen/ui'
import { formatSubscriptionDate, readChoice, readPlans, readSubscription, type ServedSubscription, type StoreName } from './subscription'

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

afterEach(() => {
  setLanguage('en')
})

describe('the date of a subscription', () => {
  it('is written in the language of the application', () => {
    expect(formatSubscriptionDate('2027-03-12T12:00:00Z')).toBe('12/03/2027')

    setLanguage('ru')

    expect(formatSubscriptionDate('2027-03-12T12:00:00Z')).toBe('12.03.2027')
  })

  it('is left out when it was not read', () => {
    expect(formatSubscriptionDate('')).toBe('')
  })
})

describe('readPlans', () => {
  it('reads the name without Numen in front, the storage, the usage and the period of each plan', () => {
    const plans = readPlans([
      { id: 'plus-month', name: 'Numen Plus', quotaBytes: 100 * GB, priceCents: 500, currency: 'USD', period: 'month', usageMultiple: 5 },
      { id: 'plus-year', name: 'Plus', quotaBytes: 100 * GB, priceCents: 4850, currency: 'CHF', period: 'year' },
    ], 'googlePlay')

    expect(plans.map((one) => [one.name, one.quotaBytes, one.usageMultiple, one.isYearly])).toEqual([
      ['Plus', 100 * GB, 5, false],
      ['Plus', 100 * GB, 0, true],
    ])
  })

  it('reads the product of a plan in the store of the phone, and none for a plan that is not sold there', () => {
    const sold = { name: 'Plus', quotaBytes: 100 * GB, priceCents: 500, currency: 'USD', period: 'month' } as const
    const appStore = { store: 'appStore', productId: 'plus.monthly', basePlanId: '' } as const
    const googlePlay = { store: 'googlePlay', productId: 'plus', basePlanId: 'monthly' } as const

    const served = [
      { ...sold, id: 'both', storeProducts: [appStore, googlePlay] },
      { ...sold, id: 'app-store', storeProducts: [appStore] },
      { ...sold, id: 'website' },
    ]
    const readProducts = (store: StoreName) => readPlans(served, store).map((one) => one.storeProduct)

    expect(readProducts('googlePlay')).toEqual([{ productId: 'plus', basePlanId: 'monthly' }, null, null])
    const inAppStore = { productId: 'plus.monthly', basePlanId: '' }
    expect(readProducts('appStore')).toEqual([inAppStore, inAppStore, null])
  })
})

describe('readSubscription', () => {
  it('reads an active subscription with the date it renews and the space used', () => {
    expect(readSubscription(served({}))).toEqual({
      planId: 'plus-year',
      date: '2027-03-12T00:00:00Z',
      usedBytes: 12.4 * GB,
      quotaBytes: 100 * GB,
      state: 'active',
      isCanceled: false,
      store: '',
    })
  })

  it('reads a cancelled, an unpaid and an expired subscription with the date that matters to each', () => {
    expect(readSubscription(served({ isCanceled: true }))).toMatchObject({
      state: 'cancelled',
      date: '2027-03-12T00:00:00Z',
    })
    expect(readSubscription(served({ phase: 'grace' }))).toMatchObject({ state: 'paymentFailed', date: '2027-01-04T00:00:00Z' })
    expect(readSubscription(served({ phase: 'readOnly' }))).toMatchObject({ state: 'expired', date: '2027-04-12T00:00:00Z' })
  })

  it('reads a failed payment after the grace as on hold, with the date the vaults are deleted', () => {
    expect(readSubscription(served({ phase: 'readOnly', isPaymentFailed: true }))).toMatchObject({
      state: 'onHold',
      date: '2027-04-12T00:00:00Z',
    })
    expect(readSubscription(served({ phase: 'readOnly', isPaymentFailed: false }))).toMatchObject({ state: 'expired' })
    expect(readSubscription(served({ phase: 'grace', isPaymentFailed: true }))).toMatchObject({ state: 'paymentFailed' })
  })

  it.each(['website', 'googlePlay', 'appStore', 'other'] as const)('reads the store %s', (store) => {
    expect(readSubscription(served({ store }))?.store).toBe(store)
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
