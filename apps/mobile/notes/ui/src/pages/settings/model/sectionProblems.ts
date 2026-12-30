import type { SettingsApis } from './settingsApis'
import type { SettingsScreenState } from './useSettingsScreen'
import type { Section } from '../lib/settings'

/** Why what the page of the section shows could not be read or written, an empty text for each that could. */
export function getSectionProblems(
  { blocks = [], groups }: Section,
  screen: SettingsScreenState,
  apis: SettingsApis,
): readonly string[] {
  const { devices } = screen.account
  return [
    ...(groups ? [screen.settings.problem.value] : []),
    ...(blocks.includes('account') ? [devices.problem.value] : []),
    ...(blocks.includes('subscription') ? [screen.subscription.state.problem.value] : []),
    ...(blocks.includes('language') ? [apis.appLanguage.error.value] : []),
    ...(blocks.includes('tabTransition') ? [apis.tabTransition.error.value] : []),
    ...(blocks.includes('vaults') ? [screen.phoneVaults.problem.value] : []),
    ...(blocks.includes('sync') ? [apis.syncedData.problem.value] : []),
  ]
}
