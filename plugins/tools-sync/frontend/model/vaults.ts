import { computed, ref, shallowRef, type Ref } from 'vue'
import type { RemoteVault, Vault, VaultsClient } from '../api/vaults'
import { vaultsClient } from '../api/wire'
import { WORDS as words } from '../words'
import { getErrorMessage, isServerAway } from './serverFailure'
import { createVaultConnection } from './vaultConnection'
import { getCloudRow, getRow } from './vaultRow'
import { createVaultRemoval } from './vaultRemoval'

const REFRESH_MS = 15_000
const MAX_SKELETON_ROWS = 5

interface UseVaultsOptions {
  readonly client?: VaultsClient | undefined
  readonly now: () => Date
  readonly onConnected?: (() => void) | undefined
  readonly knownRowCount?: Ref<number> | undefined
}

type VaultsStatus = 'loading' | 'ready' | 'error'

export function useVaults(options: UseVaultsOptions) {
  const { client = vaultsClient, now, onConnected, knownRowCount = ref(1) } = options
  const vaults = shallowRef<readonly Vault[]>([])
  const remote = shallowRef<readonly RemoteVault[]>([])
  const status = ref<VaultsStatus>('loading')
  const error = ref('')
  const hasIdentity = ref(true)
  const isReachable = ref(true)

  const cloudVaults = computed(() => remote.value.filter((one) => !one.isConnected))
  const rows = computed(() => [
    ...vaults.value
      .filter((vault) => vault.state === 'connected')
      .map((vault) => getRow(vault, now(), isReachable.value, remote.value)),
    ...cloudVaults.value.map(getCloudRow),
  ])
  const freeVaults = computed(() => vaults.value.filter((vault) => vault.state === 'notConnected'))
  const canGetFromCloud = computed(
    () => hasIdentity.value && isReachable.value && cloudVaults.value.length > 0,
  )
  const skeletonRows = computed(() => knownRowCount.value)
  const warning = computed(() => (hasIdentity.value ? '' : words.noIdentity))

  async function readCloud(): Promise<readonly RemoteVault[]> {
    try {
      return (await client.listRemoteVaults()).vaults
    } catch {
      return []
    }
  }

  async function read(): Promise<void> {
    const state = await client.getStatus()
    hasIdentity.value = state.hasIdentity
    isReachable.value = state.isReachable
    vaults.value = state.hasIdentity ? (await client.listVaults()).vaults : []
    remote.value = state.hasIdentity && state.isReachable ? await readCloud() : []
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

  function watch(): () => void {
    const refresh = (): void => {
      load().catch(() => undefined)
    }
    refresh()
    const timer = setInterval(refresh, REFRESH_MS)
    return () => clearInterval(timer)
  }

  const connection = createVaultConnection({ client, error, isReachable, read, onConnected })
  const removal = createVaultRemoval({ client, error, read })

  return {
    state: {
      status,
      error,
      isReachable,
      warning,
      rows,
      skeletonRows,
      freeVaults,
      cloudVaults,
      canGetFromCloud,
      pendingConfirm: connection.pendingConfirm,
      ...removal.state,
    },
    actions: {
      load,
      watch,
      connectExisting: connection.connectExisting,
      confirmConnect: connection.confirmConnect,
      cancelConnect: connection.cancelConnect,
      ...removal.actions,
    },
  }
}
