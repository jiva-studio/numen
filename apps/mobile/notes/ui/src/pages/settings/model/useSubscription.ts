/**
 * The last known subscription of the identity in Numen Account with the plans and the choice of the account server,
 * which `load` reads again, also when the person is back from the store, the period the plans are shown for, the purchase
 * of a plan, and the pages of the store of the phone, where the person manages a subscription whose `managedIn` is
 * "phoneStore": one they bought there themselves. `canChangePlan` is whether the store can sell another plan in place of
 * the running one. `subscription` is undefined while it is not known whether there is one,
 * and null when there is none, as on a phone without an identity.
 */
import { computed, ref, watch } from 'vue'
import { isChargedAgain } from '@/entities/subscription'
import { createStoreManagement, getRunningPlan, useStorePurchase } from '@/features/store-purchase'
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
  reloadIdentity: () => Promise<void>,
) {
  const { store } = purchases
  const purchase = useStorePurchase({ purchases, subscription: api, timer, getAccount, reloadIdentity })
  const subscription = api.current
  const choice = computed(() => api.known.value?.choice ?? null)
  const plans = api.plans
  /** Whether the identity has no plan in force: it never had one, or the subscription expired. */
  const isBuying = computed(() => subscription.value === null || subscription.value?.state === 'expired')
  /** Where it is managed: the store of this phone, elsewhere while it is charged again, or nowhere the person can. */
  const managedIn = computed((): 'phoneStore' | 'elsewhere' | 'nowhere' => {
    if (!subscription.value || choice.value?.role === 'member') return 'nowhere'
    if (subscription.value.store === store.name) return 'phoneStore'
    return isChargedAgain(subscription.value) ? 'elsewhere' : 'nowhere'
  })
  const canChangePlan = computed(() => getRunningPlan(api.known.value, store.name) !== undefined)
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
    state: { subscription, choice, plans, isYearly, problem, chosenPlan, canChangePlan },
    hasNoIdentity: api.hasNoIdentity,
    plan,
    isBuying,
    managedIn,
    management,
    purchase,
    load,
  }
}

export type SubscriptionState = ReturnType<typeof useSubscription>
