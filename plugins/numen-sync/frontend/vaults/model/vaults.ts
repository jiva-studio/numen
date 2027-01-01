import { computed, ref, shallowRef, watch as follow, type Ref } from 'vue'
import {
  WITHOUT_START,
  type RemoteVault,
  type StatusChange,
  type Vault,
  type VaultsClient,
} from '../api/vaults'
import { vaultsClient } from '../api/wire'
import { t } from '../../lib/t'
import { getErrorMessage, isServerAway } from '../../api/failure'
import { createPoller, GLOBAL_TIMER, type Timer } from '../../api/polling'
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
 * While hasVault is false, as in a window with no vault, the cloud vaults are not listed; they are listed at once when it
 * turns true.
 */
interface UseVaultsOptions {
  readonly client?: VaultsClient | undefined
  readonly now: () => Date
  readonly onConnected?: (() => void) | undefined
  readonly knownRowCount?: Ref<number> | undefined
  readonly timer?: Timer | undefined
  readonly isAskedFor?: boolean | undefined
  readonly store?: Pick<StatusStore, 'change' | 'refresh'> | undefined
  readonly hasVault?: Ref<boolean> | undefined
}

type VaultsStatus = 'loading' | 'ready' | 'error'

interface CloudList {
  readonly vaults: readonly RemoteVault[]
  readonly problem: string
}

const NOT_LISTED: CloudList = { vaults: [], problem: '' }

async function readCloud(client: VaultsClient): Promise<CloudList> {
  try {
    return { vaults: (await client.listRemoteVaults()).vaults, problem: '' }
  } catch (failure) {
    return { vaults: [], problem: getErrorMessage(failure) }
  }
}

const getCloudProblem = (reason: string): string =>
  reason === '' ? '' : t('vaults.cloudNotListed', { reason })

interface VaultsRead {
  readonly hasIdentity: boolean
  readonly isReachable: boolean
  readonly vaults: readonly Vault[]
  readonly canListCloud: boolean
}

async function readVaults(
  client: VaultsClient,
  isAskedFor: boolean,
  hasVault: boolean,
): Promise<VaultsRead> {
  const reading = isAskedFor ? {} : WITHOUT_START
  const state = await client.getStatus(reading)
  const vaults = state.hasIdentity ? (await client.listVaults(reading)).vaults : []
  const canList = hasVault && (state.isReachable || (isAskedFor && !state.isSyncChosen))
  return {
    hasIdentity: state.hasIdentity,
    isReachable: state.isReachable,
    vaults,
    canListCloud: state.hasIdentity && canList,
  }
}

interface VaultsShown {
  readonly hasIdentity: Ref<boolean>
  readonly isReachable: Ref<boolean>
  readonly vaults: Ref<readonly Vault[]>
  readonly remote: Ref<readonly RemoteVault[]>
  readonly cloudFailure: Ref<string>
  readonly status: Ref<VaultsStatus>
  readonly error: Ref<string>
  readonly hasVault: Ref<boolean>
}

function showCloud(shown: VaultsShown, cloud: CloudList): void {
  shown.remote.value = cloud.vaults
  shown.cloudFailure.value = cloud.problem
}

function showVaults(shown: VaultsShown, read: VaultsRead): void {
  shown.hasIdentity.value = read.hasIdentity
  shown.isReachable.value = read.isReachable
  shown.vaults.value = read.vaults
}

function createVaultsReader(client: VaultsClient, isAskedFor: boolean, shown: VaultsShown) {
  let latest = 0
  let listing = 0
  const showListed = (id: number, cloud: CloudList): void => {
    if (id === listing) showCloud(shown, cloud)
  }
  const listCloud = async (): Promise<void> => {
    const id = ++listing
    showListed(id, await readCloud(client))
  }
  follow(shown.hasVault, (has) => {
    if (has && shown.hasIdentity.value && shown.isReachable.value) {
      listCloud().catch(() => undefined)
    }
  })
  return {
    read: async (): Promise<void> => {
      const turn = ++latest
      const id = ++listing
      try {
        const read = await readVaults(client, isAskedFor, shown.hasVault.value)
        if (turn === latest) showVaults(shown, read)
        showListed(id, read.canListCloud ? await readCloud(client) : NOT_LISTED)
      } catch (failure) {
        if (turn === latest) throw failure
      }
    },
    apply: async (change: StatusChange): Promise<void> => {
      latest++
      if (shown.status.value !== 'ready') {
        shown.status.value = 'ready'
        shown.error.value = ''
      }
      const wasReachable = shown.isReachable.value
      shown.hasIdentity.value = change.status.hasIdentity
      shown.isReachable.value = change.status.isReachable
      shown.vaults.value = change.status.hasIdentity ? change.vaults : []
      if (wasReachable || !change.status.hasIdentity || !change.status.isReachable) return
      if (shown.hasVault.value) await listCloud()
    },
    listCloud: async (): Promise<void> => {
      if (shown.hasIdentity.value && shown.isReachable.value && shown.hasVault.value) {
        await listCloud()
      }
    },
  }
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
  load().catch(() => undefined)
  const stopFollowing = follow(store.change, (change) => {
    if (change !== undefined) reader.apply(change).catch(() => undefined)
  })
  const stopListing = repeatLoad(timer, reader.listCloud, false)
  return () => {
    stopFollowing()
    stopListing()
  }
}

function getCloudVaults(vaults: readonly Vault[], remote: readonly RemoteVault[]): RemoteVault[] {
  const connected = new Set(
    vaults.filter((one) => one.state === 'connected').map((one) => one.remoteId),
  )
  return remote.filter((one) => !one.isConnected && !connected.has(one.remoteId))
}

/**
 * The vaults of this device and of the cloud as the views show them. Reads and changes of the store overlap, so only the
 * latest one started is shown: an answer that arrives after a newer read or change began is dropped.
 */
export function useVaults(options: UseVaultsOptions) {
  const {
    client = vaultsClient,
    now,
    onConnected,
    knownRowCount = ref(1),
    timer = GLOBAL_TIMER,
    isAskedFor = false,
    store,
    hasVault = ref(true),
  } = options
  const vaults = shallowRef<readonly Vault[]>([])
  const remote = shallowRef<readonly RemoteVault[]>([])
  const cloudFailure = ref('')
  const status = ref<VaultsStatus>('loading')
  const error = ref('')
  const hasIdentity = ref(true)
  const isReachable = ref(true)

  const cloudVaults = computed(() => getCloudVaults(vaults.value, remote.value))
  const rows = computed(() => [
    ...getVaultRows(vaults.value, now(), remote.value),
    ...cloudVaults.value.map(getCloudRow),
  ])
  const freeVaults = computed(() => vaults.value.filter(isFreeVault))
  const canGetFromCloud = computed(
    () => hasIdentity.value && isReachable.value && cloudVaults.value.length > 0,
  )
  const reader = createVaultsReader(client, isAskedFor, {
    hasIdentity,
    isReachable,
    vaults,
    remote,
    cloudFailure,
    status,
    error,
    hasVault,
  })
  const { read } = reader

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

  /** Loads now, then follows the store, or loads again after each wait without one, until the returned function stops it. */
  const watch = (): (() => void) =>
    store === undefined ? repeatLoad(timer, load) : followStore(store, timer, reader, load)
  const readAfterChange = (): Promise<void> => {
    // A status from before the change can arrive while the local list is in flight.
    store?.refresh()
    return read()
  }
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
      hasVault,
      rows,
      skeletonRows: computed(() => knownRowCount.value),
      freeVaults,
      cloudVaults,
      cloudProblem: computed(() => getCloudProblem(cloudFailure.value)),
      canGetFromCloud,
      pendingConfirm: connection.pendingConfirm,
      ...removal.state,
    },
    actions: { load, watch, ...connection.actions, ...removal.actions },
  }
}
