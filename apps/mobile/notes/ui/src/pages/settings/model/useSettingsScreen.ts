/**
 * The state of the settings screen: the pages open, the identity and the sync of the phone, the link of a device and
 * the devices of the identity, the settings of the plugins, the subscription, read again whenever the phone has another
 * identity, the problems they make, and whether semantic search is on.
 */
import { computed, shallowRef, watch } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { getProblems } from '../lib/problems'
import type { SettingsApis } from './settingsApis'
import { usePluginSettings } from './usePluginSettings'
import { useAccountLink } from './useAccountLink'
import { useDevices } from './useDevices'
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
  const devices = useDevices(apis.identity, sync.steps.reload)
  const link = useAccountLink(apis.identity.link, nav, { identity: sync.steps.reload, devices: devices.load })
  const subscription = useSubscription(apis.subscription)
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
        return
      }
      runInBackground(subscription.load(), reportFailure)
      runInBackground(devices.load(), reportFailure)
    },
    { immediate: true },
  )
  return {
    nav,
    sync,
    phoneVaults,
    account: { link, devices },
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
