import type { SubscriptionPlan } from '@/entities/subscription'
import { WORDS } from '../words'

const MONTHS_IN_YEAR = 12

/**
 * How much a year costs less than twelve months, such as "Save 20%": the smallest saving of a size, in whole percent.
 * Empty unless every size is sold by the month and by the year and every size saves.
 */
export function getSavingText(plans: readonly SubscriptionPlan[]): string {
  const sizes = [...new Set(plans.map((plan) => plan.quotaBytes))]
  const shares = sizes.map((quotaBytes) => {
    const month = plans.find((plan) => plan.quotaBytes === quotaBytes && !plan.isYearly)
    const year = plans.find((plan) => plan.quotaBytes === quotaBytes && plan.isYearly)
    if (month === undefined || year === undefined || month.priceCents === 0) return 0
    return Math.round((1 - year.priceCents / (MONTHS_IN_YEAR * month.priceCents)) * 100)
  })
  const saving = Math.min(...shares)
  return sizes.length > 0 && saving > 0 ? WORDS.saveShare(saving) : ''
}
