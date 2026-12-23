/**
 * The state of the Account page: the link of a device, the devices of the identity and its cloud data, the last two
 * shown as last known and read again when the settings open and whenever the phone has another identity.
 */
import { watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { AccountChoice } from '@/entities/subscription'
import type { SettingsApis } from './settingsApis'
import { useAccountLink } from './useAccountLink'
import { useCloudData } from './useCloudData'
import { useDevices } from './useDevices'
import type { SettingsNav } from './useSettingsNav'
import type { SyncState } from './useSyncPage'

export function useAccountPage(
  apis: SettingsApis,
  sync: SyncState,
  nav: SettingsNav,
  choice: Readonly<Ref<AccountChoice | null>>,
) {
  const { state } = apis
  const devices = useDevices(apis.identity, sync.steps.reload, state.devices.storage, state.devices)
  const link = useAccountLink(apis.identity.link, nav, { identity: sync.steps.reload, devices: devices.load })
  const cloudData = useCloudData(apis.cloudData, choice, state.isCloudDataDeleted)
  watch(
    () => sync.phoneIdentity.value?.accountFingerprint,
    (fingerprint) => {
      if (fingerprint === undefined) {
        cloudData.clear()
        return
      }
      runInBackground(devices.load(), reportFailure)
      runInBackground(cloudData.load(), reportFailure)
    },
    { immediate: true },
  )
  return { link, devices, cloudData }
}
