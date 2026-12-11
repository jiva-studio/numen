/** The settings tab: everything in numen.json a user can change. */
import {
  createSettingsPage as createSettingsPageModel,
  type SettingsPageDeps,
} from './model/createSettingsPage'
import SettingsTab from './ui/SettingsTab.vue'

export function createSettingsPage(deps: SettingsPageDeps) {
  return createSettingsPageModel(deps, SettingsTab)
}
