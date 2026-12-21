/**
 * The subscription of the identity in Numen Account: read with its plans, the period the plans are shown for, a plan
 * asked about before it is bought or switched to, and the renewal of a cancelled subscription. Buying and managing
 * open the pages of the payment provider in the browser.
 */
import { computed, ref, shallowRef } from 'vue'
import type { Result } from '@numen/result'
import type { Subscription, SubscriptionApi, SubscriptionPlan } from '@/entities/subscription'
import { getSavingText } from '../lib/saving'

export function useSubscription(api: SubscriptionApi, openLink: (url: string) => void) {
  const subscription = shallowRef<Subscription | null>(null)
  const plans = shallowRef<readonly SubscriptionPlan[]>([])
  const isYearly = ref(false)
  const asked = shallowRef<SubscriptionPlan | null>(null)
  const problem = ref('')

  const plan = computed(() => plans.value.find((one) => one.id === subscription.value?.planId) ?? null)
  const saving = computed(() => getSavingText(plans.value))

  function take<T>(answer: Result<T, string>, use: (value: T) => void): void {
    if (answer.ok) use(answer.value)
    problem.value = answer.ok ? '' : answer.error
  }

  async function load(): Promise<void> {
    const [current, listed] = await Promise.all([api.getSubscription(), api.listPlans()])
    if (listed.ok) plans.value = listed.value
    if (current.ok) subscription.value = current.value
    problem.value = [current, listed].flatMap((one) => (one.ok ? [] : [one.error])).join(' ')
    isYearly.value = plan.value?.isYearly ?? isYearly.value
  }

  /** Buys the plan asked about, or switches the subscription to it. */
  async function applyAskedPlan(): Promise<void> {
    const one = asked.value
    asked.value = null
    if (!one) return
    if (subscription.value?.state === 'active') take(await api.changePlan(one.id), (value) => (subscription.value = value))
    else take(await api.createCheckout(one.id), openLink)
  }

  return {
    state: { subscription, plans, isYearly, asked, problem },
    plan,
    saving,
    load,
    applyAskedPlan,
    renew: async (): Promise<void> => take(await api.resume(), (value) => (subscription.value = value)),
    manage: async (): Promise<void> => take(await api.createPortal(), openLink),
  }
}

export type SubscriptionState = ReturnType<typeof useSubscription>
