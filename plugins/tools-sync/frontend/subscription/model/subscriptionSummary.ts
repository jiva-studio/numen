import { computed, ref, type Ref } from 'vue'
import {
  formatSize,
  getPlanLine,
  getSubscriptionView,
  getUsagePercent,
  getUsageText,
  getValidity,
  type Validity,
} from '../lib/subscriptionView'
import { WORDS as words } from '../../words'
import { isSyncChosen, type SubscriptionAccount } from './subscriptionAccount'

/**
 * What the card tells of the identity: the badge and the text, the plan, the space used and how long it is paid for.
 * failure is the reason of the last read that failed.
 */
export function useSubscriptionSummary(
  account: SubscriptionAccount,
  server: Ref<string>,
  isPurchaseBlocked = false,
  failure: Ref<string> = ref(''),
) {
  const { status, phase, plan, quotaBytes, usedBytes } = account
  const knownPlan = computed(() => account.plans.value.find((one) => one.id === plan.value))
  const view = computed(() => {
    const shown = getSubscriptionView({
      status: status.value,
      phase: phase.value,
      dates: account.dates.value,
      server: server.value,
      failure: failure.value,
    })
    const isBlocked =
      isPurchaseBlocked &&
      status.value === 'ready' &&
      (phase.value === 'none' || !isSyncChosen(account))
    if (isBlocked) return { ...shown, text: words.noSubscriptionHereText }
    const isCanceled =
      status.value === 'ready' &&
      phase.value === 'active' &&
      account.billing.value.isCanceled === true
    return isCanceled ? { ...shown, badge: words.wontRenew, tone: 'warning' as const } : shown
  })
  const planLine = computed(() => {
    if (plan.value === '') return ''
    if (knownPlan.value === undefined) return formatSize(quotaBytes.value)
    return getPlanLine({ ...knownPlan.value, quotaBytes: quotaBytes.value })
  })
  const hasUsage = computed(
    () =>
      status.value === 'ready' &&
      quotaBytes.value > 0 &&
      (phase.value === 'active' || phase.value === 'grace'),
  )
  const usage = computed(() =>
    hasUsage.value ? getUsageText(usedBytes.value, quotaBytes.value) : '',
  )
  const usedPercent = computed(() => getUsagePercent(usedBytes.value, quotaBytes.value))
  const isFull = computed(() => hasUsage.value && usedBytes.value >= quotaBytes.value)
  const validity = computed<Validity | undefined>(() =>
    status.value === 'ready' && phase.value === 'active'
      ? getValidity(account.dates.value, {
          isTrial: account.billing.value.isTrial,
          isCanceled: account.billing.value.isCanceled,
          isKeyMember: account.billing.value.role === 'member',
        })
      : undefined,
  )

  return { view, planLine, usage, usedPercent, isFull, validity }
}
