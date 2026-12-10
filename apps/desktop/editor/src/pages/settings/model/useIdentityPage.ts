/**
 * The state of the page of identity and licenses: the licenses, the views plugins registered for the page, and
 * the paid products the page shows, the title of each license and the name of each plugin with a view there.
 * The settings tab loads and watches the licenses; the page only reads them.
 */
import { computed } from 'vue'
import type { InstallationLicenses } from '@/features/license-settings'
import type { InstallationPlugin } from '../types'

export function useIdentityPage(
  getLicenses: () => InstallationLicenses,
  getPlugin: () => Pick<InstallationPlugin, 'getIdentityViews'>,
) {
  const licenses = computed(() => getLicenses().list.value)
  const views = computed(() => getPlugin().getIdentityViews())
  const paidProducts = computed(() => [
    ...new Set([
      ...licenses.value.map((license) => (license.title !== '' ? license.title : license.id)),
      ...views.value.map((view) => view.pluginName),
    ]),
  ])
  return {
    licenses,
    views,
    paidProducts,
    activate: (licenseId: string, key: string) => getLicenses().activate(licenseId, key),
    deactivate: (licenseId: string) => getLicenses().deactivate(licenseId),
  }
}
