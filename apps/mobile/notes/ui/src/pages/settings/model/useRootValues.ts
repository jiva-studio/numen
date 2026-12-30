import { computed, type ComputedRef } from 'vue'
import { getRootValues, getSyncState } from '../lib/rootValues'
import type { SettingsApis } from './settingsApis'
import { getThemeName, type useThemeChoice } from './themeChoice'
import type { SettingsScreenState } from './useSettingsScreen'

/** The value each row of the first page shows, read from the state of the screen. */
export function useRootValues(
  apis: SettingsApis,
  { sync, subscription, phoneVaults, search }: SettingsScreenState,
  themes: ReturnType<typeof useThemeChoice>,
  getLanguageName: () => string,
): ComputedRef<ReturnType<typeof getRootValues>> {
  return computed(() => {
    const identity = apis.state.identity.current.value
    return getRootValues({
      identity,
      plan: subscription.isBuying.value ? null : (subscription.plan.value ?? undefined),
      vaultCount: phoneVaults.phone.value.length + phoneVaults.cloud.value.length,
      themeName: getThemeName(themes),
      syncLabel: getSyncState(
        identity,
        sync.connection.status.value !== undefined,
        sync.connection.label.value,
      ),
      isSearchOn: search.isOn.value,
      languageName: getLanguageName(),
    })
  })
}
