/**
 * The state of the settings screen: the pages open, the identity and the sync of the phone, the Account page, the
 * settings of the plugins, the subscription and a purchase of it, the problems they make, and whether semantic search
 * is on, null on a phone without it. Each starts with what the app knows and is read again here, the subscription also
 * whenever the phone has another identity and on each return to the app.
 */
import { computed, watch } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { readSearch } from '@/entities/semantic-search'
import { useStorePurchase } from '@/features/store-purchase'
import type { NavigationStack } from '@/shared/model/navigationStack'
import { getProblems } from '../lib/problems'
import type { SettingsApis } from './settingsApis'
import { useAccountPage } from './useAccountPage'
import { useProblems } from './useProblems'
import { useSettingsNav } from './useSettingsNav'
import { useSubscription } from './useSubscription'
import { useSubscriptionRefresh } from './useSubscriptionRefresh'
import { usePhoneVaults } from './usePhoneVaults'
import { useSyncPage } from './useSyncPage'

export function useSettingsScreen(apis: SettingsApis, stack: NavigationStack<string>) {
  const { state } = apis
  const { settings } = state
  const nav = useSettingsNav(stack)
  const sync = useSyncPage(apis, state)
  const phoneVaults = usePhoneVaults(apis, sync, state.vaults)
  const subscription = useSubscription(
    apis.subscription,
    useStorePurchase({
      purchases: apis.purchases,
      subscription: apis.subscription,
      getAccount: () => sync.phoneIdentity.value?.accountFingerprint,
      hasBackup: () => sync.phoneIdentity.value?.isBackedUp === true,
    }),
  )
  const account = useAccountPage(apis, sync, nav, subscription.state.choice)
  const problems = useProblems(
    computed(() =>
      getProblems(
        sync.problem.value || sync.connection.connect.problem.value,
        sync.phoneIdentity.value,
        subscription.state.subscription.value ?? null,
      ),
    ),
  )
  const isSearchOn = computed(() => {
    const search = state.search.search.current.value
    return search ? search.isOn : search
  })
  settings.problem.value = ''
  runInBackground(settings.load(), reportFailure)
  watch(
    () => sync.stage.value === 'identity',
    (isShown) => {
      if (isShown) runInBackground(phoneVaults.load(), reportFailure)
    },
    { immediate: true },
  )
  watch(
    () => sync.phoneIdentity.value?.accountFingerprint,
    (fingerprint) => {
      if (fingerprint !== undefined) runInBackground(subscription.load(), reportFailure)
    },
    { immediate: true },
  )
  useSubscriptionRefresh(subscription.load, apis.timer)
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
