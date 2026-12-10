import { computed, ref, shallowRef, watch as follow, type Ref } from 'vue'
import {
  WITHOUT_START,
  type RemoteVault,
  type StatusChange,
  type Vault,
  type VaultsClient,
} from '../api/vaults'
import { vaultsClient } from '../api/wire'
import { getErrorMessage, isServerAway } from './serverFailure'
import { createPoller, GLOBAL_TIMER, type Timer } from './polling'
import type { StatusStore } from './statusStore'
import { createVaultConnection } from './vaultConnection'
import { getCloudRow, getVaultRows, isFreeVault } from './vaultRow'
import { createVaultRemoval } from './vaultRemoval'

const REFRESH_MS = 15_000
const MAX_SKELETON_ROWS = 5

/**
 * isAskedFor lists the cloud vaults also before Numen Sync is chosen, and listing them chooses it; its reads start the
 * backend, so the vaults of this device are listed as well. With store the vaults follow the status store of the window
 * instead of a timer, the cloud vaults are listed again on a timer, and a connection or a removal refreshes the store.
 */
interface UseVaultsOptions {
  readonly client?: VaultsClient | undefined
  readonly now: () => Date
  readonly onConnected?: (() => void) | undefined
  readonly knownRowCount?: Ref<number> | undefined
  readonly timer?: Timer | undefined
  readonly isAskedFor?: boolean | undefined
  readonly store?: Pick<StatusStore, 'change' | 'refresh'> | undefined
}

type VaultsStatus = 'loading' | 'ready' | 'error'

async function readCloud(client: VaultsClient): Promise<readonly RemoteVault[]> {
  try {
    return (await client.listRemoteVaults()).vaults
  } catch {
    return []
  }
}

interface VaultsShown {
  readonly hasIdentity: Ref<boolean>
  readonly isReachable: Ref<boolean>
  readonly vaults: Ref<readonly Vault[]>
  readonly remote: Ref<readonly RemoteVault[]>
  readonly status: Ref<VaultsStatus>
  readonly error: Ref<string>
}

async function applyChange(
  shown: VaultsShown,
  client: VaultsClient,
  change: StatusChange,
): Promise<void> {
  if (shown.status.value === 'error') {
    shown.status.value = 'ready'
    shown.error.value = ''
  }
  const wasReachable = shown.isReachable.value
  shown.hasIdentity.value = change.status.hasIdentity
  shown.isReachable.value = change.status.isReachable
  shown.vaults.value = change.status.hasIdentity ? change.vaults : []
  if (!wasReachable && change.status.isReachable) shown.remote.value = await readCloud(client)
}

function repeatLoad(timer: Timer, load: () => Promise<void>, isImmediate = true): () => void {
  const poller = createPoller({ timer, delayMs: REFRESH_MS, onFail: () => undefined })
  const keep = async (): Promise<void> => {
    try {
      await load()
    } finally {
      poller.runAgain(keep)
    }
  }
  poller.start(keep, isImmediate)
  return poller.stop
}

function followStore(
  store: Pick<StatusStore, 'change'>,
  timer: Timer,
  reader: {
    readonly apply: (change: StatusChange) => Promise<void>
    readonly listCloud: () => Promise<void>
  },
  load: () => Promise<void>,
): () => void {
  const loading = load()
  const stopFollowing = follow(store.change, (change) => {
    if (change !== undefined) loading.then(() => reader.apply(change)).catch(() => undefined)
  })
  const stopListing = repeatLoad(timer, reader.listCloud, false)
  return () => {
    stopFollowing()
    stopListing()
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
    store,
  } = options
  const vaults = shallowRef<readonly Vault[]>([])
  const remote = shallowRef<readonly RemoteVault[]>([])
  const status = ref<VaultsStatus>('loading')
  const error = ref('')
  const hasIdentity = ref(true)
  const isReachable = ref(true)

  const cloudVaults = computed(() => remote.value.filter((one) => !one.isConnected))
  const rows = computed(() => [
    ...getVaultRows(vaults.value, now(), isReachable.value, remote.value),
    ...cloudVaults.value.map(getCloudRow),
  ])
  const freeVaults = computed(() => vaults.value.filter(isFreeVault))
  const canGetFromCloud = computed(
    () => hasIdentity.value && isReachable.value && cloudVaults.value.length > 0,
  )
  const skeletonRows = computed(() => knownRowCount.value)

  const reading = isAskedFor ? {} : WITHOUT_START

  async function read(): Promise<void> {
    const state = await client.getStatus(reading)
    hasIdentity.value = state.hasIdentity
    isReachable.value = state.isReachable
    vaults.value = state.hasIdentity ? (await client.listVaults(reading)).vaults : []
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

  const apply = (change: StatusChange): Promise<void> =>
    applyChange({ hasIdentity, isReachable, vaults, remote, status, error }, client, change)
  const listCloud = async (): Promise<void> => {
    if (hasIdentity.value && isReachable.value) remote.value = await readCloud(client)
  }

  /** Loads now, then follows the store, or loads again after each wait without one, until the returned function stops it. */
  const watch = (): (() => void) =>
    store === undefined
      ? repeatLoad(timer, load)
      : followStore(store, timer, { apply, listCloud }, load)
  const readAfterChange = (): Promise<void> => read().then(() => store?.refresh())
  const connection = createVaultConnection({
    client,
    error,
    isReachable,
    read: readAfterChange,
    onConnected,
  })
  const removal = createVaultRemoval({ client, error, read: readAfterChange })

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
