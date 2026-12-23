import { watch } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import {
  createDevicesState,
  createKnownIdentity,
  readIdentity,
  readSeenAt,
  type DevicesState,
  type IdentityApi,
  type KnownIdentity,
} from '@/entities/identity'
import {
  usePluginSettings,
  type PluginSettingsApi,
  type PluginSettingsState,
} from '@/entities/plugin-settings'
import {
  createSearchState,
  readSearch,
  type SearchSettingsApi,
  type SearchState,
} from '@/entities/semantic-search'
import { createKnownSync, type KnownSync } from '@/entities/synced-vault'
import type { Vault, VaultApi } from '@/entities/vault'
import type { DevicePreferences } from '@/shared/api/devicePreferences'
import { createKnownValue, type KnownValue } from '@/shared/model/knownValue'

/**
 * What the settings show, kept for the life of the app so that they open complete; an opening reads it again. The
 * recovery words and the steps that make or restore an identity are not in it.
 */
export interface SettingsState {
  readonly settings: PluginSettingsState
  readonly search: SearchState
  readonly identity: KnownIdentity
  readonly sync: KnownSync
  readonly vaults: KnownValue<readonly Vault[]>
  readonly devices: DevicesState & { readonly storage: DevicePreferences }
  readonly isCloudDataDeleted: KnownValue<boolean>
  /** Forgets what belongs to the open vault: the status of its sync and the state of its index. */
  clearVault(): void
}

interface SettingsStateApis {
  readonly identity: IdentityApi
  readonly vaults: VaultApi
  readonly settings: PluginSettingsApi
  readonly search: SearchSettingsApi
  readonly storage: DevicePreferences
}

/**
 * Creates the state and starts to read, in the background, the part the core answers without a server: the settings of
 * the plugins, semantic search, the identity with its devices, and the vaults of the phone. What belongs to the
 * identity is forgotten once the phone has another one or none.
 */
export function createSettingsState(apis: SettingsStateApis): SettingsState {
  const settings = usePluginSettings(apis.settings)
  const search = createSearchState()
  const identity = createKnownIdentity()
  const sync = createKnownSync()
  const vaults = createKnownValue<readonly Vault[]>([])
  const devices = { ...createDevicesState(), storage: apis.storage }
  const isCloudDataDeleted = createKnownValue(false)

  async function readIdentityDevices(): Promise<void> {
    const found = await readIdentity(identity, apis.identity)
    if (found.ok && found.value) await devices.list.update(() => apis.identity.devices.list())
  }

  watch(
    () => identity.current.value?.accountFingerprint,
    (_fingerprint, last) => {
      if (last === undefined) return
      devices.list.set([])
      sync.status.value = undefined
      sync.remote.set([])
      isCloudDataDeleted.set(false)
    },
    { flush: 'sync' },
  )
  const readings: readonly Promise<unknown>[] = [
    settings.load(),
    readSearch(search, apis.search),
    readIdentityDevices(),
    readSeenAt(devices, apis.storage),
    vaults.update(() => apis.vaults.listVaults()),
  ]
  for (const reading of readings) runInBackground(reading, reportFailure)

  return {
    settings,
    search,
    identity,
    sync,
    vaults,
    devices,
    isCloudDataDeleted,
    clearVault: () => {
      sync.status.value = undefined
      search.index.value = undefined
    },
  }
}
