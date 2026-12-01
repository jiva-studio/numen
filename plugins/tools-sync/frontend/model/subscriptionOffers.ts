import { computed } from 'vue'
import { getPlanOffer, getSavingText, type PlanOffer } from '../lib/subscriptionView'
import type { SubscriptionAccount } from './subscriptionAccount'

/**
 * The plans the person can choose and the actions the account allows: to buy a plan, to change it, to manage it.
 * An active subscription offers every plan to change to, of both periods, its own plan among them as the current
 * one. The saving says how much less a year costs paid at once.
 */
export function useSubscriptionOffers(account: SubscriptionAccount, isPurchaseBlocked = false) {
  const canBuy = computed(
    () => account.status.value === 'ready' && account.phase.value !== 'active',
  )
  const buyOffers = computed<readonly PlanOffer[]>(() =>
    canBuy.value && !isPurchaseBlocked ? account.plans.value.map((plan) => getPlanOffer(plan)) : [],
  )
  const changeOffers = computed<readonly PlanOffer[]>(() => {
    if (account.status.value !== 'ready' || account.phase.value !== 'active') return []
    const current = account.plans.value.find((plan) => plan.id === account.plan.value)
    return account.plans.value.map((plan) => ({
      ...getPlanOffer(plan),
      isChargedNow:
        plan.quotaBytes > account.quotaBytes.value ||
        (current !== undefined && plan.priceCents > current.priceCents),
    }))
  })
  const currentOffer = computed<PlanOffer | undefined>(() =>
    changeOffers.value.find((one) => one.id === account.plan.value),
  )
  const saving = computed(() => getSavingText(account.plans.value))
  const canLinkKey = computed(() => canBuy.value && !isPurchaseBlocked)
  const canManage = computed(
    () =>
      account.status.value === 'ready' &&
      account.phase.value !== 'none' &&
      account.phase.value !== '',
  )

  return { canBuy, canLinkKey, canManage, buyOffers, changeOffers, currentOffer, saving }
}
