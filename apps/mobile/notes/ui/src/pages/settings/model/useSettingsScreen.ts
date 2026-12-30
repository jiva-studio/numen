/**
 * The state of the settings screen: the pages open, the identity and the sync of the phone, the Account page, the
 * settings of the plugins, the subscription and a purchase of it, the problems they make, and whether semantic search
 * is on, null on a phone without it. Each starts with what the app knows and is read again here, the subscription also
 * whenever the phone has another identity and on each return to the app. A purchase the account server confirmed opens
 * the page `thanks` over the page of the subscription. An action of the person that did not work is reported to
 * `onFailure`.
 */
import { computed, onScopeDispose, watch } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { readSearch } from '@/entities/semantic-search'
import { usePaymentRefresh } from '@/entities/subscription'
import { useProblems } from '@/features/problems'
import { useStorePurchase } from '@/features/store-purchase'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import type { NavigationStack } from '@/shared/model/navigationStack'
import type { SettingsApis } from './settingsApis'
import { createSettingWrites } from './createSettingWrites'
import { useAccountPage } from './useAccountPage'
import { useProblemStack } from './useProblemStack'
import { useSettingsNav } from './useSettingsNav'
import { useSubscription } from './useSubscription'
import { useSubscriptionRefresh } from './useSubscriptionRefresh'
import { usePhoneVaults } from './usePhoneVaults'
import { useSyncPage } from './useSyncPage'

function watchIdentityPage(sync: ReturnType<typeof useSyncPage>, load: () => void): void {
  watch(
    () => sync.stage.value === 'identity',
    (isShown) => {
      if (isShown) load()
    },
    { immediate: true },
  )
}

export function useSettingsScreen(
  apis: SettingsApis,
  stack: NavigationStack<string>,
  onFailure: (failure: ActionFailure) => void,
) {
  const { state } = apis
  const settings = { ...state.settings, writes: createSettingWrites(apis, onFailure) }
  const nav = useSettingsNav(stack)
  const sync = useSyncPage(apis, state, onFailure)
  const phoneVaults = usePhoneVaults(apis, sync, state, onFailure)
  nav.onBack(() => {
    phoneVaults.names.naming.value = null
  })
  const subscription = useSubscription(
    apis.subscription,
    useStorePurchase({
      purchases: apis.purchases,
      subscription: apis.subscription,
      getAccount: () => sync.phoneIdentity.value?.accountFingerprint,
    }),
    apis.purchases.store,
  )
  onScopeDispose(
    apis.purchases.watchConfirmed(() => {
      if (!subscription.plan.value || subscription.isBuying.value || nav.page.value === 'thanks')
        return
      nav.open('subscription')
      nav.open('thanks')
    }),
  )
  const account = useAccountPage(apis, sync, nav, { choice: subscription.state.choice, onFailure })
  const shownByPlugins = useProblems(apis, () => ({
    identity: sync.phoneIdentity.value,
    isVaultSynced: phoneVaults.phone.value.some((one) => one.isSynced === true),
    problem: sync.problem.value || sync.connection.connect.problem.value,
  })).problems
  const listed = useProblemStack(
    computed(() => [...shownByPlugins.value, ...account.devices.joined.value]),
  )
  const problems = {
    ...listed,
    dismiss: (id: string): void => {
      listed.dismiss(id)
      runInBackground(account.devices.dismissJoined(id), reportFailure)
    },
  }
  const isSearchOn = computed(() => {
    const search = state.search.search.current.value
    return search ? search.isOn : search
  })
  settings.problem.value = ''
  runInBackground(settings.load(), reportFailure)
  runInBackground(phoneVaults.load(), reportFailure)
  watchIdentityPage(sync, () => {
    apis.syncedData.load()
  })
  watch(
    () => sync.phoneIdentity.value?.accountFingerprint,
    (fingerprint) => {
      if (fingerprint !== undefined) runInBackground(subscription.load(), reportFailure)
    },
    { immediate: true },
  )
  useSubscriptionRefresh(subscription.load, apis.timer)
  usePaymentRefresh(apis.subscription, () => true, apis.timer)
  return {
    nav,
    sync,
    phoneVaults,
    account,
    settings,
    subscription,
    problems,
    search: {
      isOn: isSearchOn,
      read: async (): Promise<void> => {
        await readSearch(state.search, apis.search)
      },
    },
  }
}

export type SettingsScreenState = ReturnType<typeof useSettingsScreen>
