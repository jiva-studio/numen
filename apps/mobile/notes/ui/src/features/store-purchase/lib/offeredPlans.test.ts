import { describe, expect, it } from 'vitest'
import type { SubscriptionPlan } from '@/entities/subscription'
import type { PlanOffer } from '@/shared/api/playBilling'
import { getOfferedPlans } from './offeredPlans'

const plan = (id: string, googlePlay: SubscriptionPlan['googlePlay']): SubscriptionPlan => ({
  id,
  name: id,
  size: '20 GB',
  quotaBytes: 20 * 2 ** 30,
  usageMultiple: 5,
  isYearly: false,
  googlePlay,
})

const offer = (productId: string, basePlanId: string, units: number): PlanOffer => ({
  productId,
  basePlanId,
  price: `${String(units)} CHF`,
  priceMicros: units * 1_000_000,
  currency: 'CHF',
})

describe('getOfferedPlans', () => {
  it('gives each plan the price of its own base plan, in the order of the plans', () => {
    const month = plan('plus-month', { productId: 'plus', basePlanId: 'monthly' })
    const year = plan('plus-year', { productId: 'plus', basePlanId: 'yearly' })

    expect(getOfferedPlans([month, year], [offer('plus', 'yearly', 120), offer('plus', 'monthly', 14)])).toEqual([
      { ...month, price: '14 CHF', priceMicros: 14_000_000, currency: 'CHF' },
      { ...year, price: '120 CHF', priceMicros: 120_000_000, currency: 'CHF' },
    ])
  })

  it('leaves out a plan that Google does not sell or returned no offer for', () => {
    const sold = plan('plus', { productId: 'plus', basePlanId: 'monthly' })
    const plans = [plan('website', null), plan('light', { productId: 'light', basePlanId: 'monthly' }), sold]

    expect(getOfferedPlans(plans, [offer('plus', 'monthly', 14)]).map((one) => one.id)).toEqual(['plus'])
  })
})
