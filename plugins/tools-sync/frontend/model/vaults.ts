import { computed, ref, shallowRef, type Ref } from 'vue'
import type { RemoteVault, Vault, VaultsClient } from '../api/vaults'
import { vaultsClient } from '../api/wire'
import { getErrorMessage, isServerAway } from './serverFailure'
import { createPoller, GLOBAL_TIMER, type Timer } from './polling'
import { createVaultConnection } from './vaultConnection'
import { getCloudRow, getRow, getUnreadableRow, isUnreadable } from './vaultRow'
import { createVaultRemoval } from './vaultRemoval'

const REFRESH_MS = 15_000
const MAX_SKELETON_ROWS = 5

/** isAskedFor lists the cloud vaults also before Numen Sync is chosen, and listing them chooses it. */
interface UseVaultsOptions {
  readonly client?: VaultsClient | undefined
  readonly now: () => Date
  readonly onConnected?: (() => void) | undefined
  readonly knownRowCount?: Ref<number> | undefined
  readonly timer?: Timer | undefined
  readonly isAskedFor?: boolean | undefined
}

type VaultsStatus = 'loading' | 'ready' | 'error'

async function readCloud(client: VaultsClient): Promise<readonly RemoteVault[]> {
  try {
    return (await client.listRemoteVaults()).vaults
  } catch {
    return []
  }
}

export function useVaults(options: UseVaultsOptions) {
  const {
    client = vaultsClient,
    now,
    onConnected,
    knownRowCount = ref(1),
    timer = GLOBAL_TIMER,
    isAskedFor = false,
  } = options
  const vaults = shallowRef<readonly Vault[]>([])
  const remote = shallowRef<readonly RemoteVault[]>([])
  const status = ref<VaultsStatus>('loading')
  const error = ref('')
  const hasIdentity = ref(true)
  const isReachable = ref(true)

  const cloudVaults = computed(() => remote.value.filter((one) => !one.isConnected))
  const rows = computed(() => [
    ...vaults.value
      .filter((vault) => vault.state === 'connected' || isUnreadable(vault))
      .map((vault) =>
        isUnreadable(vault)
          ? getUnreadableRow(vault)
          : getRow(vault, now(), isReachable.value, remote.value),
      ),
    ...cloudVaults.value.map(getCloudRow),
  ])
  const freeVaults = computed(() =>
    vaults.value.filter((vault) => vault.state === 'notConnected' && !isUnreadable(vault)),
  )
  const canGetFromCloud = computed(
    () => hasIdentity.value && isReachable.value && cloudVaults.value.length > 0,
  )
  const skeletonRows = computed(() => knownRowCount.value)

  async function read(): Promise<void> {
    const state = await client.getStatus()
    hasIdentity.value = state.hasIdentity
    isReachable.value = state.isReachable
    vaults.value = state.hasIdentity ? (await client.listVaults()).vaults : []
    const canList = state.isReachable || (isAskedFor && !state.isSyncChosen)
    remote.value = state.hasIdentity && canList ? await readCloud(client) : []
  }

  async function load(): Promise<void> {
    try {
      await read()
      knownRowCount.value = Math.min(Math.max(rows.value.length, 1), MAX_SKELETON_ROWS)
      error.value = ''
      status.value = 'ready'
    } catch (failure) {
      status.value = 'error'
      if (isServerAway(failure)) isReachable.value = false
      error.value = getErrorMessage(failure)
    }
  }

  /** Loads now and again after each wait until the returned function stops it. */
  function watch(): () => void {
    const poller = createPoller({ timer, delayMs: REFRESH_MS, onFail: () => undefined })
    const keep = async (): Promise<void> => {
      try {
        await load()
      } finally {
        poller.runAgain(keep)
      }
    }
    poller.start(keep, true)
    return poller.stop
  }

  const connection = createVaultConnection({ client, error, isReachable, read, onConnected })
  const removal = createVaultRemoval({ client, error, read })

  return {
    state: {
      status,
      error,
      isReachable,
      hasIdentity,
      rows,
      skeletonRows,
      freeVaults,
      cloudVaults,
      canGetFromCloud,
      pendingConfirm: connection.pendingConfirm,
      ...removal.state,
    },
    actions: { load, watch, ...connection.actions, ...removal.actions },
  }
}
