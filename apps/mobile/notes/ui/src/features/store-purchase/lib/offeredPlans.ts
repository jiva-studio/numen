import type { SubscriptionPlan } from '@/entities/subscription'
import { getPlanChange, type PlanChange, type PlanStart } from './planChange'

/** An offer of the store: `price` as the store formatted it, `priceMicros` in millionths of `currency`. */
export interface PlanOffer {
  readonly productId: string
  readonly basePlanId: string
  readonly price: string
  readonly priceMicros: number
  readonly currency: string
}

/**
 * A plan the store sells: `price` as the store formatted it, `priceMicros` in millionths of `currency`. For a person
 * who can change their plan: `standing` is that they have it now, or that it follows at the end of the period, and
 * `start` is when a change to it takes effect.
 */
export interface OfferedPlan extends SubscriptionPlan {
  readonly price: string
  readonly priceMicros: number
  readonly currency: string
  readonly standing?: 'current' | 'next'
  readonly start?: PlanStart
}

/** The plans that have an offer, in the order of `plans`, each with the price of its offer. */
export function getOfferedPlans(
  plans: readonly SubscriptionPlan[],
  offers: readonly PlanOffer[],
): readonly OfferedPlan[] {
  return plans.flatMap((plan) => {
    const offer = offers.find(
      (one) =>
        one.productId === plan.storeProduct?.productId &&
        one.basePlanId === plan.storeProduct.basePlanId,
    )
    if (offer === undefined) return []
    const { price, priceMicros, currency } = offer
    return [{ ...plan, price, priceMicros, currency }]
  })
}

/** The running plan, the product that follows it in the store, if another one does, and the rule of the store. */
interface RunningPlan {
  readonly current: SubscriptionPlan
  readonly nextProductId: string | undefined
  readonly getStart: (change: PlanChange) => PlanStart
}

/** The plans as changes of the running one: it and the one that follows it are marked, the others have their start. */
export function markPlanChanges(
  plans: readonly OfferedPlan[],
  { current, nextProductId, getStart }: RunningPlan,
): readonly OfferedPlan[] {
  return plans.map((plan) => {
    if (plan.id === current.id) return { ...plan, standing: 'current' }
    const isNext = nextProductId !== undefined && plan.storeProduct?.productId === nextProductId
    if (isNext) return { ...plan, standing: 'next' }
    return { ...plan, start: getStart(getPlanChange(current, plan)) }
  })
}
