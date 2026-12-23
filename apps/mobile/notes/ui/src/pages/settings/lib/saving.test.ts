import { describe, expect, it } from 'vitest'
import type { OfferedPlan } from '@/features/store-purchase'
import { getSavingText } from './saving'

const GB = 2 ** 30

const plan = (quotaBytes: number, isYearly: boolean, price: number, currency = 'EUR'): OfferedPlan => ({
  id: `${String(quotaBytes)}-${isYearly ? 'year' : 'month'}`,
  name: '',
  size: '',
  quotaBytes,
  usageMultiple: 0,
  isYearly,
  googlePlay: null,
  price: '',
  priceMicros: price * 1_000_000,
  currency,
})

describe('getSavingText', () => {
  it('says the smallest saving of a year among the sizes', () => {
    const plans = [plan(10 * GB, false, 2), plan(10 * GB, true, 19), plan(100 * GB, false, 5), plan(100 * GB, true, 48)]

    expect(getSavingText(plans)).toBe('Save 20%')
  })

  it('says nothing when a size is not sold by the year', () => {
    expect(getSavingText([plan(10 * GB, false, 2)])).toBe('')
  })

  it('says nothing when the prices are in different currencies', () => {
    expect(getSavingText([plan(10 * GB, false, 5, 'EUR'), plan(10 * GB, true, 48, 'CHF')])).toBe('')
  })
})
