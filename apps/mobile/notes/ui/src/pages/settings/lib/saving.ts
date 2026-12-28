import type { OfferedPlan } from '@/features/store-purchase'
import { t } from '@/shared/lib/t'

const MONTHS_IN_YEAR = 12

/**
 * How much a year costs less than twelve months, such as "Save 20%": the smallest saving of a size, in whole percent.
 * Empty unless every size is sold by the month and by the year, every size saves and all prices are in one currency.
 */
export function getSavingText(plans: readonly OfferedPlan[]): string {
  if (new Set(plans.map((plan) => plan.currency)).size > 1) return ''
  const sizes = [...new Set(plans.map((plan) => plan.quotaBytes))]
  const shares = sizes.map((quotaBytes) => {
    const month = plans.find((plan) => plan.quotaBytes === quotaBytes && !plan.isYearly)
    const year = plans.find((plan) => plan.quotaBytes === quotaBytes && plan.isYearly)
    if (month === undefined || year === undefined || month.priceMicros === 0) return 0
    return Math.round((1 - year.priceMicros / (MONTHS_IN_YEAR * month.priceMicros)) * 100)
  })
  const saving = Math.min(...shares)
  return sizes.length > 0 && saving > 0 ? t('settings.subscription.saveShare', { percent: saving }) : ''
}
