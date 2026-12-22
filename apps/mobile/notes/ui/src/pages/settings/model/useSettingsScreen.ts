/**
 * The state of the settings screen: the pages open, the identity and the sync of the phone, the Account page, the
 * settings of the plugins, the subscription, read again whenever the phone has another identity, the problems they
 * make, and whether semantic search is on.
 */
import { computed, shallowRef, watch } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { getProblems } from '../lib/problems'
import type { SettingsApis } from './settingsApis'
import { usePluginSettings } from './usePluginSettings'
import { useAccountPage } from './useAccountPage'
import { useProblems } from './useProblems'
import { useSettingsNav } from './useSettingsNav'
import { useSubscription } from './useSubscription'
import { usePhoneVaults } from './usePhoneVaults'
import { useSyncPage } from './useSyncPage'

export function useSettingsScreen(apis: SettingsApis, start: readonly string[]) {
  const nav = useSettingsNav(start)
  const sync = useSyncPage(apis)
  const phoneVaults = usePhoneVaults(apis, sync)
  const settings = usePluginSettings(apis.settings)
  const subscription = useSubscription(apis.subscription)
  const account = useAccountPage(apis, sync, nav, subscription.state.choice)
  const problems = useProblems(
    computed(() =>
      getProblems(
        sync.problem.value || sync.connection.connect.problem.value,
        sync.phoneIdentity.value,
        subscription.state.subscription.value,
      ),
    ),
  )
  const isSearchOn = shallowRef<boolean | undefined>()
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
      if (fingerprint === undefined) {
        subscription.state.subscription.value = null
        subscription.state.choice.value = null
        return
      }
      runInBackground(subscription.load(), reportFailure)
    },
    { immediate: true },
  )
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
        isSearchOn.value = (await apis.search.read())?.isOn
      },
    },
  }
}

export type SettingsScreenState = ReturnType<typeof useSettingsScreen>
