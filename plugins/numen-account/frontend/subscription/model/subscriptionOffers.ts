import { computed } from 'vue'
import type { SubscriptionAction } from '../api/subscription'
import { getPlanOffer, getSavingText, type PlanOffer } from '../lib/subscriptionView'
import { isChosen, isInAppStore, isPaymentFailed, type SubscriptionAccount } from './subscriptionAccount'

/**
 * The plans the person can choose and the actions the account allows: to buy a plan, to change it, to manage it.
 * An active subscription offers every plan to change to, of both periods, its own plan among them as the current
 * one. The saving says how much less a year costs paid at once. Before the person chose to use the account server the
 * plans are not known yet, and choosing a plan is offered to ask for them. While a payment failed nothing can be bought,
 * and the payment method can be updated where the server lists the portal.
 */
export function useSubscriptionOffers(account: SubscriptionAccount, isPurchaseBlocked = false) {
  const canBuy = computed(
    () =>
      account.status.value === 'ready' &&
      account.phase.value !== 'active' &&
      !isPaymentFailed(account),
  )
  const buyOffers = computed<readonly PlanOffer[]>(() =>
    canBuy.value && !isPurchaseBlocked ? account.plans.value.map((plan) => getPlanOffer(plan)) : [],
  )
  const hasAction = (action: SubscriptionAction) =>
    account.status.value === 'ready' && account.billing.value.actions?.includes(action) === true
  const canChange = computed(() => hasAction('changePlan') || isInAppStore(account))
  const canUnlink = computed(() => hasAction('unlink'))
  const canResume = computed(() => hasAction('resume'))
  const changeOffers = computed<readonly PlanOffer[]>(() =>
    canChange.value ? account.plans.value.map((plan) => getPlanOffer(plan)) : [],
  )
  const currentOffer = computed<PlanOffer | undefined>(() =>
    changeOffers.value.find((one) => one.id === account.plan.value),
  )
  const saving = computed(() => getSavingText(account.plans.value))
  const canLinkKey = computed(() => canBuy.value && !isPurchaseBlocked)
  const canChoosePlan = computed(
    () => buyOffers.value.length > 0 || (canLinkKey.value && !isChosen(account)),
  )
  const canManage = computed(() => hasAction('openBillingPortal') || isInAppStore(account))
  const canUpdatePayment = computed(
    () =>
      canManage.value &&
      (account.phase.value === 'grace' ||
        (account.phase.value === 'readOnly' && isPaymentFailed(account))),
  )

  return {
    canBuy,
    canLinkKey,
    canChoosePlan,
    actions: { canChange, canManage, canUpdatePayment, canUnlink, canResume },
    buyOffers,
    changeOffers,
    currentOffer,
    saving,
  }
}
