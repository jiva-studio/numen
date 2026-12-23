import { computed, type Ref } from 'vue'
import { getPlanOffer, type PlanOffer } from '../lib/subscriptionView'
import { isInAppStore, type SubscriptionAccount } from './subscriptionAccount'

export interface SubscriptionRenewalOptions {
  readonly account: SubscriptionAccount
  readonly isPurchaseBlocked: boolean
  readonly canBuy: Readonly<Ref<boolean>>
  readonly canResume: Readonly<Ref<boolean>>
  readonly resume: () => Promise<void>
  readonly startPurchase: (offer: string) => Promise<void>
}

/**
 * The renewal of the plan of the account: its offer is the plan sold again after the subscription ended or while a
 * canceled one still runs, except one bought in an app store. subscribeAgain takes the cancellation back when the
 * server lists RESUME, and else buys the same plan.
 */
export function useSubscriptionRenewal(options: SubscriptionRenewalOptions) {
  const { account, isPurchaseBlocked, canBuy, canResume } = options
  const isRenewable = computed(
    () =>
      account.status.value === 'ready' &&
      account.phase.value === 'active' &&
      account.billing.value.isCanceled === true &&
      !isInAppStore(account),
  )
  const offer = computed<PlanOffer | undefined>(() => {
    if (isPurchaseBlocked || !(canBuy.value || isRenewable.value)) return undefined
    const plan = account.plans.value.find((one) => one.id === account.plan.value)
    return plan === undefined ? undefined : getPlanOffer(plan)
  })
  const canRenew = computed(
    () => isRenewable.value && (canResume.value || offer.value !== undefined),
  )

  async function subscribeAgain(): Promise<void> {
    if (canResume.value) await options.resume()
    else if (offer.value !== undefined) await options.startPurchase(offer.value.id)
  }

  return { offer, canRenew, subscribeAgain }
}
