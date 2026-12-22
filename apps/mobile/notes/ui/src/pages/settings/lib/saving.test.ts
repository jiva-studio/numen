import { describe, expect, it } from 'vitest'
import type { SubscriptionPlan } from '@/entities/subscription'
import { getSavingText } from './saving'

const GB = 2 ** 30

const plan = (quotaBytes: number, isYearly: boolean, priceCents: number): SubscriptionPlan => ({
  id: `${String(quotaBytes)}-${isYearly ? 'year' : 'month'}`,
  name: '',
  size: '',
  quotaBytes,
  isYearly,
  price: '',
  priceCents,
})

describe('getSavingText', () => {
  it('says the saving of a year when every size saves the same share', () => {
    const plans = [plan(10 * GB, false, 500), plan(10 * GB, true, 4800), plan(100 * GB, false, 1000), plan(100 * GB, true, 9600)]

    expect(getSavingText(plans)).toBe('Save 20%')
  })

  it('says up to the largest saving when the sizes save different shares', () => {
    const plans = [plan(10 * GB, false, 200), plan(10 * GB, true, 1900), plan(100 * GB, false, 500), plan(100 * GB, true, 4800)]

    expect(getSavingText(plans)).toBe('Save up to 21%')
  })

  it('says nothing when a size is not sold by the year', () => {
    expect(getSavingText([plan(10 * GB, false, 200)])).toBe('')
  })
})
