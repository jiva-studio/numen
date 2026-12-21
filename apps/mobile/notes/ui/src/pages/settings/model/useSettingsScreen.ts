/**
 * The state of the settings screen: the pages open, the identity and the sync of the phone, the settings of the
 * plugins, the subscription, and the problems they make.
 */
import { computed } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { getProblems } from '../lib/problems'
import type { SettingsApis } from './settingsApis'
import { usePluginSettings } from './usePluginSettings'
import { useProblems } from './useProblems'
import { useSettingsNav } from './useSettingsNav'
import { useSubscription } from './useSubscription'
import { useSyncPage } from './useSyncPage'

export function useSettingsScreen(apis: SettingsApis, start: readonly string[]) {
  const nav = useSettingsNav(start)
  const sync = useSyncPage(apis)
  const settings = usePluginSettings(apis.settings)
  const subscription = useSubscription(apis.subscription, apis.openLink)
  const problems = useProblems(
    computed(() =>
      getProblems(
        sync.problem.value || sync.connection.connect.problem.value,
        sync.phoneIdentity.value,
        subscription.state.subscription.value,
      ),
    ),
  )
  runInBackground(settings.load(), reportFailure)
  runInBackground(subscription.load(), reportFailure)
  return { nav, sync, settings, subscription, problems }
}

export type SettingsScreenState = ReturnType<typeof useSettingsScreen>
