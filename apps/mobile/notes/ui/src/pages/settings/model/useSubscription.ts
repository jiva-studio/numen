/**
 * The subscription of the identity in Numen Account, read with the plans, and the period the plans are shown for.
 */
import { computed, ref, shallowRef } from 'vue'
import type { Subscription, SubscriptionApi, SubscriptionPlan } from '@/entities/subscription'
import { getSavingText } from '../lib/saving'

export function useSubscription(api: SubscriptionApi) {
  const subscription = shallowRef<Subscription | null>(null)
  const plans = shallowRef<readonly SubscriptionPlan[]>([])
  const isYearly = ref(false)
  const problem = ref('')

  const plan = computed(() => plans.value.find((one) => one.id === subscription.value?.planId) ?? null)
  const saving = computed(() => getSavingText(plans.value))

  async function load(): Promise<void> {
    const [current, listed] = await Promise.all([api.getSubscription(), api.listPlans()])
    if (listed.ok) plans.value = listed.value
    if (current.ok) subscription.value = current.value
    problem.value = [current, listed].flatMap((one) => (one.ok ? [] : [one.error])).join(' ')
    isYearly.value = plan.value?.isYearly ?? isYearly.value
  }

  return {
    state: { subscription, plans, isYearly, problem },
    plan,
    saving,
    load,
  }
}

export type SubscriptionState = ReturnType<typeof useSubscription>
