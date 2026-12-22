/**
 * The subscription of the identity in Numen Account, read with the plans that name it.
 */
import { computed, ref, shallowRef } from 'vue'
import type { Subscription, SubscriptionApi, SubscriptionPlan } from '@/entities/subscription'

export function useSubscription(api: SubscriptionApi) {
  const subscription = shallowRef<Subscription | null>(null)
  const plans = shallowRef<readonly SubscriptionPlan[]>([])
  const problem = ref('')

  const plan = computed(() => plans.value.find((one) => one.id === subscription.value?.planId) ?? null)

  async function load(): Promise<void> {
    const [current, listed] = await Promise.all([api.getSubscription(), api.listPlans()])
    if (listed.ok) plans.value = listed.value
    if (current.ok) subscription.value = current.value
    problem.value = [current, listed].flatMap((one) => (one.ok ? [] : [one.error])).join(' ')
  }

  return {
    state: { subscription, plans, problem },
    plan,
    load,
  }
}

export type SubscriptionState = ReturnType<typeof useSubscription>
