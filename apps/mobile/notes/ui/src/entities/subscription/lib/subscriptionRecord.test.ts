/** Which stored values are a record of the subscription, and what a read changes in it. */
import { describe, expect, it } from 'vitest'
import { isSubscriptionRecord, updateRecord, type SubscriptionRecord } from './subscriptionRecord'

const PLAN = {
  id: 'plus-year',
  name: 'Plus',
  quotaBytes: 20 * 2 ** 30,
  usageMultiple: 5,
  isYearly: true,
  storeProduct: { productId: 'plus', basePlanId: 'yearly' },
}
const SUBSCRIPTION = {
  planId: 'plus-year',
  date: '2027-03-12T00:00:00Z',
  usedBytes: 12.4 * 2 ** 30,
  quotaBytes: 20 * 2 ** 30,
  state: 'active',
  isCanceled: false,
  store: 'googlePlay',
} as const
const RECORD: SubscriptionRecord = {
  accountFingerprint: '3F2A 91C0',
  subscription: SUBSCRIPTION,
  choice: { isChosen: true, role: 'owner' },
  plans: [PLAN],
}

const omit = (value: object, field: string): object =>
  Object.fromEntries(Object.entries(value).filter(([name]) => name !== field))

describe('isSubscriptionRecord', () => {
  it.each([
    ['a subscription', RECORD],
    ['no subscription', { ...RECORD, subscription: null }],
    ['a plan that the store of the phone does not sell', { ...RECORD, plans: [{ ...PLAN, storeProduct: null }] }],
    ['neither a subscription nor a choice read', { accountFingerprint: '3F2A 91C0', plans: [] }],
  ])('accepts a record with %s, also after it was stored', (_kind, record) => {
    expect(isSubscriptionRecord(JSON.parse(JSON.stringify(record)))).toBe(true)
  })

  it.each([
    ['no account', omit(RECORD, 'accountFingerprint')],
    ['no plans', omit(RECORD, 'plans')],
    [
      'a subscription without its cancellation',
      { ...RECORD, subscription: omit(SUBSCRIPTION, 'isCanceled') },
    ],
    ['a subscription without a store', { ...RECORD, subscription: omit(SUBSCRIPTION, 'store') }],
    ['a subscription in an unknown state', { ...RECORD, subscription: { ...SUBSCRIPTION, state: 'grace' } }],
    ['a choice without a role', { ...RECORD, choice: { isChosen: true } }],
    ['a plan without its product in the store', { ...RECORD, plans: [omit(PLAN, 'storeProduct')] }],
    [
      'a plan with its product under another name',
      { ...RECORD, plans: [{ ...omit(PLAN, 'storeProduct'), googlePlay: PLAN.storeProduct }] },
    ],
    ['a plan without a usage multiple', { ...RECORD, plans: [omit(PLAN, 'usageMultiple')] }],
  ])('rejects a record with %s', (_kind, record) => {
    expect(isSubscriptionRecord(record)).toBe(false)
  })
})

describe('updateRecord', () => {
  it('keeps the last value of a part that was not read', () => {
    const read = { subscription: null, choice: { isChosen: true, role: '' } } as const

    expect(updateRecord(RECORD.accountFingerprint, RECORD, read, undefined)).toStrictEqual({
      ...RECORD,
      ...read,
    })
    expect(updateRecord(RECORD.accountFingerprint, RECORD, undefined, [])).toStrictEqual({
      ...RECORD,
      plans: [],
    })
  })
})
