/**
 * The state of the Account page: the link of a device, the devices of the identity and its cloud data, the last two
 * shown as last known and read again when the settings open and whenever the phone has another identity.
 */
import { watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { AccountChoice } from '@/entities/subscription'
import type { ActionFailure } from '@/shared/lib/actionFailure'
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
  {
    choice,
    onFailure,
  }: {
    readonly choice: Readonly<Ref<AccountChoice | null>>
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
  const cloudData = useCloudData(apis.cloudData, choice, state.isCloudDataDeleted, onFailure)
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
