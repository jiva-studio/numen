import type { StoreName, SubscriptionApi, SubscriptionPlan } from '@/entities/subscription'

/** How a plan differs from the one it replaces; the plans of one tier give the same and differ in the period. */
export interface PlanChange {
  readonly tier: 'higher' | 'same' | 'lower'
  readonly isSamePeriod: boolean
}

/**
 * When a change takes effect: at once, when the running period ends, or at once with the new price charged when the
 * running period ends.
 */
export type PlanStart = 'atOnce' | 'atPeriodEnd' | 'chargedAtPeriodEnd'

/** The App Store ranks a plan by its tier alone: the other period of a plan waits for the renewal as a lower one does. */
const PLAN_STARTS: Readonly<Record<StoreName, Readonly<Record<PlanChange['tier'], PlanStart>>>> = {
  appStore: { higher: 'atOnce', same: 'atPeriodEnd', lower: 'atPeriodEnd' },
  googlePlay: { higher: 'atOnce', same: 'chargedAtPeriodEnd', lower: 'atOnce' },
}

export const getPlanStart = (store: StoreName, { tier }: PlanChange): PlanStart =>
  PLAN_STARTS[store][tier]

/**
 * The plan the person can change in the store: of a subscription they bought there themselves, active or cancelled and
 * still running. Undefined when there is none, or while its product is not known.
 */
export function getRunningPlan(
  known: SubscriptionApi['known']['value'],
  store: StoreName,
): SubscriptionPlan | undefined {
  const subscription = known?.subscription
  if (!known || !subscription || subscription.store !== store) return undefined
  if (known.choice?.role === 'member') return undefined
  if (subscription.state !== 'active' && subscription.state !== 'cancelled') return undefined
  return known.plans.find((one) => one.id === subscription.planId && one.storeProduct !== null)
}

function getTier(current: SubscriptionPlan, next: SubscriptionPlan): PlanChange['tier'] {
  if (next.quotaBytes === current.quotaBytes) return 'same'
  return next.quotaBytes > current.quotaBytes ? 'higher' : 'lower'
}

export const getPlanChange = (current: SubscriptionPlan, next: SubscriptionPlan): PlanChange => ({
  tier: getTier(current, next),
  isSamePeriod: current.isYearly === next.isYearly,
})
