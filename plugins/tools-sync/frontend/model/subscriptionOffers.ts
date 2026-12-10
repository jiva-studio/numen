import { computed } from 'vue'
import type { SubscriptionAction } from '../api/subscription'
import { getPlanOffer, getSavingText, type PlanOffer } from '../lib/subscriptionView'
import { isSyncChosen, type SubscriptionAccount } from './subscriptionAccount'

/**
 * The plans the person can choose and the actions the account allows: to buy a plan, to change it, to manage it.
 * An active subscription offers every plan to change to, of both periods, its own plan among them as the current
 * one. An ended subscription is renewed with its own plan while the server still sells it. The saving says how much less a year costs paid at once. Before the person chose Numen Sync the plans are not
 * known yet, and choosing a plan is offered to ask for them.
 */
export function useSubscriptionOffers(account: SubscriptionAccount, isPurchaseBlocked = false) {
  const canBuy = computed(
    () => account.status.value === 'ready' && account.phase.value !== 'active',
  )
  const buyOffers = computed<readonly PlanOffer[]>(() =>
    canBuy.value && !isPurchaseBlocked ? account.plans.value.map((plan) => getPlanOffer(plan)) : [],
  )
  const hasAction = (action: SubscriptionAction) =>
    account.status.value === 'ready' && account.billing.value.actions?.includes(action) === true
  const canChange = computed(() => hasAction('changePlan'))
  const canUnlink = computed(() => hasAction('unlink'))
  const changeOffers = computed<readonly PlanOffer[]>(() =>
    canChange.value ? account.plans.value.map((plan) => getPlanOffer(plan)) : [],
  )
  const currentOffer = computed<PlanOffer | undefined>(() =>
    changeOffers.value.find((one) => one.id === account.plan.value),
  )
  const renewOffer = computed<PlanOffer | undefined>(() =>
    buyOffers.value.find((one) => one.id === account.plan.value),
  )
  const saving = computed(() => getSavingText(account.plans.value))
  const canLinkKey = computed(() => canBuy.value && !isPurchaseBlocked)
  const canChoosePlan = computed(
    () => buyOffers.value.length > 0 || (canLinkKey.value && !isSyncChosen(account)),
  )
  const canManage = computed(() => hasAction('openBillingPortal'))

  return {
    canBuy,
    canLinkKey,
    canChoosePlan,
    actions: { canChange, canManage, canUnlink },
    buyOffers,
    changeOffers,
    currentOffer,
    renewOffer,
    saving,
  }
}
