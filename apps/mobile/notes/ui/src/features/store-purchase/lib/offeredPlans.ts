import type { SubscriptionPlan } from '@/entities/subscription'

/** A base plan Google sells: `price` as Google formatted it, `priceMicros` in millionths of `currency`. */
export interface PlanOffer {
  readonly productId: string
  readonly basePlanId: string
  readonly price: string
  readonly priceMicros: number
  readonly currency: string
}

/** A plan Google sells: `price` as Google formatted it, `priceMicros` in millionths of `currency`. */
export interface OfferedPlan extends SubscriptionPlan {
  readonly price: string
  readonly priceMicros: number
  readonly currency: string
}

/** The plans that have an offer, in the order of `plans`, each with the price of its offer. */
export function getOfferedPlans(
  plans: readonly SubscriptionPlan[],
  offers: readonly PlanOffer[],
): readonly OfferedPlan[] {
  return plans.flatMap((plan) => {
    const offer = offers.find(
      (one) =>
        one.productId === plan.googlePlay?.productId &&
        one.basePlanId === plan.googlePlay.basePlanId,
    )
    if (offer === undefined) return []
    const { price, priceMicros, currency } = offer
    return [{ ...plan, price, priceMicros, currency }]
  })
}
