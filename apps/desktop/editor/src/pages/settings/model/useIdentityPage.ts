/**
 * The state of the page of identity and licenses: the licenses and the views plugins registered for the page.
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
  return {
    licenses,
    views,
    activate: (licenseId: string, key: string) => getLicenses().activate(licenseId, key),
    deactivate: (licenseId: string) => getLicenses().deactivate(licenseId),
  }
}
