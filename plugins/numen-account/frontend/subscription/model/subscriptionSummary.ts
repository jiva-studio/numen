import { formatBytes } from '@numen/ui'
import { computed, ref, type Ref } from 'vue'
import {
  getEndedPlanLine,
  getPlanLine,
  getSubscriptionView,
  getUsagePercent,
  getUsageText,
  getValidity,
  type Validity,
} from '../lib/subscriptionView'
import { t } from '../../lib/t'
import {
  isChosen,
  isInGooglePlay,
  isPaymentFailed,
  type SubscriptionAccount,
} from './subscriptionAccount'

/**
 * What the card tells of the identity: the badge of a subscription that does not renew, the text, the plan, the space
 * used and how long it is paid for. The billing line names who pays and where a running subscription of Google Play is
 * managed. failure is the reason of the last read that failed.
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
      isInGooglePlay: isInGooglePlay(account),
      isPaymentFailed: isPaymentFailed(account),
      server: server.value,
      failure: failure.value,
    })
    const isBlocked =
      isPurchaseBlocked &&
      status.value === 'ready' &&
      (phase.value === 'none' || !isChosen(account))
    if (isBlocked) return { ...shown, text: t('subscription.noneHere') }
    const isCanceled =
      status.value === 'ready' &&
      phase.value === 'active' &&
      account.billing.value.isCanceled === true
    return isCanceled
      ? { ...shown, badge: t('renewal.wontRenew'), tone: 'warning' as const }
      : shown
  })
  const planLine = computed(() => {
    if (plan.value === '') return ''
    if (knownPlan.value === undefined) return formatBytes(quotaBytes.value)
    return getPlanLine(
      { ...knownPlan.value, quotaBytes: quotaBytes.value },
      isInGooglePlay(account),
    )
  })
  const planRow = computed(() => {
    const isEnded = phase.value === 'readOnly' || phase.value === 'deleted'
    return isEnded && !isPaymentFailed(account) && planLine.value !== ''
      ? getEndedPlanLine(planLine.value, account.dates.value)
      : planLine.value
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
          isCanceled: account.billing.value.isCanceled,
          isKeyMember: account.billing.value.role === 'member',
        })
      : undefined,
  )

  const billingLine = computed(() => {
    if (status.value !== 'ready') return ''
    if (account.billing.value.role === 'member') return t('billing.keyOwner')
    const isRunning =
      phase.value === 'active' || phase.value === 'grace' || isPaymentFailed(account)
    return isInGooglePlay(account) && isRunning ? t('billing.googlePlay') : ''
  })

  return { view, planLine, planRow, usage, usedPercent, isFull, validity, billingLine }
}
