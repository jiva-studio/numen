/**
 * The last known subscription of the identity in Numen Account with the plans and the choice of the account server,
 * which `load` reads again, also when the person is back from the store, the period the plans are shown for, the purchase
 * of a plan, and the pages of the store of the phone, where the person manages a subscription that has `isManagedHere`: one
 * they bought there themselves. `subscription` is undefined while it is not known whether there is one, and null when there
 * is none, as on a phone without an identity.
 */
import { computed, ref, watch } from 'vue'
import { isChargedAgain } from '@/entities/subscription'
import { createStoreManagement, useStorePurchase } from '@/features/store-purchase'
import type { SettingsApis } from './settingsApis'
import { useSubscriptionRefresh } from './useSubscriptionRefresh'

/** `getAccount` returns the fingerprint of the identity of the phone now, undefined without one. */
export function useSubscription(
  {
    subscription: api,
    purchases,
    chosenPlan,
    timer,
  }: Pick<SettingsApis, 'subscription' | 'purchases' | 'chosenPlan' | 'timer'>,
  getAccount: () => string | undefined,
) {
  const { store } = purchases
  const purchase = useStorePurchase({ purchases, subscription: api, timer, getAccount })
  const subscription = api.current
  const choice = computed(() => api.known.value?.choice ?? null)
  const plans = computed(() => api.known.value?.plans ?? [])
  /** Whether the identity has no plan in force: it never had one, or the subscription expired. */
  const isBuying = computed(() => subscription.value === null || subscription.value?.state === 'expired')
  const isManagedHere = computed(
    () => subscription.value?.store === store.name && choice.value?.role !== 'member',
  )
  /** Whether it is charged again and can be cancelled only where it was bought, which is not the store of this phone. */
  const isCancelledElsewhere = computed(
    () =>
      subscription.value !== null &&
      subscription.value !== undefined &&
      isChargedAgain(subscription.value) &&
      subscription.value.store !== store.name &&
      choice.value?.role !== 'member',
  )
  const isYearly = ref(false)
  const problem = ref('')

  const plan = computed(() => plans.value.find((one) => one.id === subscription.value?.planId) ?? null)

  const management = createStoreManagement(
    store,
    () => plan.value?.storeProduct?.productId ?? '',
    useSubscriptionRefresh(load, timer),
  )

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
    state: { subscription, choice, plans, isYearly, problem, chosenPlan },
    hasNoIdentity: api.hasNoIdentity,
    plan,
    isBuying,
    isManagedHere,
    management: { ...management, isCancelledElsewhere },
    purchase,
    load,
  }
}

export type SubscriptionState = ReturnType<typeof useSubscription>
