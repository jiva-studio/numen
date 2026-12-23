/**
 * The last known subscription of the identity in Numen Account with the plans and the choice of the account server,
 * which `load` reads again, the period the plans are shown for, and the purchase of a plan. `subscription` is undefined while it is not known
 * whether there is one, and null when there is none, as on a phone without an identity.
 */
import { computed, ref, watch } from 'vue'
import type { SubscriptionApi } from '@/entities/subscription'
import type { StorePurchaseState } from '@/features/store-purchase'

export function useSubscription(api: SubscriptionApi, purchase: StorePurchaseState) {
  const subscription = computed(() => (api.hasNoIdentity.value ? null : api.known.value?.subscription))
  const choice = computed(() => api.known.value?.choice ?? null)
  const plans = computed(() => api.known.value?.plans ?? [])
  const isYearly = ref(false)
  const problem = ref('')

  const plan = computed(() => plans.value.find((one) => one.id === subscription.value?.planId) ?? null)

  watch(
    plan,
    (known) => {
      if (known) isYearly.value = known.isYearly
    },
    { immediate: true },
  )

  async function load(): Promise<void> {
    problem.value = await api.read()
  }

  return {
    state: { subscription, choice, plans, isYearly, problem },
    hasNoIdentity: api.hasNoIdentity,
    plan,
    purchase,
    load,
  }
}

export type SubscriptionState = ReturnType<typeof useSubscription>
