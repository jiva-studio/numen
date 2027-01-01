/**
 * The state of the Account page: the link of a device, the devices of the identity and its cloud data, the last two
 * shown as last known and read again when the settings open and whenever the phone has another identity.
 */
import { computed, watch } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { useCloudData } from '@/features/cloud-data-deletion'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import type { SettingsApis } from './settingsApis'
import { useAccountLink } from './useAccountLink'
import { useDevices } from './useDevices'
import type { SubscriptionState } from './useSubscription'
import type { SettingsNav } from './useSettingsNav'
import type { SyncState } from './useSyncPage'

export function useAccountPage(
  apis: SettingsApis,
  sync: SyncState,
  nav: SettingsNav,
  {
    subscription,
    onFailure,
  }: {
    readonly subscription: SubscriptionState
    readonly onFailure: (failure: ActionFailure) => void
  },
) {
  const { state } = apis
  const devices = useDevices(
    apis.identity,
    { reloadIdentity: sync.steps.reload, onFailure, timer: apis.timer },
    state.devices.storage,
    state.devices,
  )
  const link = useAccountLink(apis.identity.link, nav, { identity: sync.steps.reload, devices: devices.load })
  const cloudData = useCloudData(
    apis.cloudData,
    {
      ...subscription.state,
      isManagedHere: computed(() => subscription.managedIn.value === 'phoneStore'),
      openManagement: subscription.management.openManagement,
    },
    state.isCloudDataDeleted,
    onFailure,
  )
  watch(
    () => sync.phoneIdentity.value?.accountFingerprint,
    (fingerprint) => {
      if (fingerprint === undefined) return
      runInBackground(devices.load(), reportFailure)
      runInBackground(cloudData.load(), reportFailure)
    },
    { immediate: true },
  )
  return { link, devices, cloudData }
}
