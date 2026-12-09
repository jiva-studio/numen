import { computed, ref, shallowRef, watch as follow, type Ref } from 'vue'
import {
  WITHOUT_START,
  type RemoteVault,
  type StatusChange,
  type Vault,
  type VaultsClient,
} from '../api/vaults'
import { vaultsClient } from '../api/wire'
import { WORDS as words } from '../words'
import { getErrorMessage, isServerAway } from './serverFailure'
import { createPoller, GLOBAL_TIMER, type Timer } from './polling'
import type { StatusStore } from './statusStore'
import { createVaultConnection } from './vaultConnection'
import { getCloudRow, getRow } from './vaultRow'
import { createVaultRemoval } from './vaultRemoval'

const REFRESH_MS = 15_000
const MAX_SKELETON_ROWS = 5

/**
 * isAskedFor lists the cloud vaults also before Numen Sync is chosen, and listing them chooses it; its reads start the
 * backend, so the vaults of this device are listed as well. With store the vaults follow the status store of the window
 * instead of a timer, and a connection or a removal refreshes the store.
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

interface CloudList {
  readonly vaults: readonly RemoteVault[]
  readonly problem: string
  readonly isListed: boolean
}

const NOT_LISTED: CloudList = { vaults: [], problem: '', isListed: false }

async function readCloud(client: VaultsClient): Promise<CloudList> {
  try {
    return { vaults: (await client.listRemoteVaults()).vaults, problem: '', isListed: true }
  } catch (failure) {
    const reason = getErrorMessage(failure)
    return {
      vaults: [],
      problem: reason === '' ? '' : words.cloudNotListed(reason),
      isListed: false,
    }
  }
}

interface VaultsRead {
  readonly hasIdentity: boolean
  readonly isReachable: boolean
  readonly vaults: readonly Vault[]
  readonly cloud: CloudList
}

async function readVaults(client: VaultsClient, isAskedFor: boolean): Promise<VaultsRead> {
  const reading = isAskedFor ? {} : WITHOUT_START
  const state = await client.getStatus(reading)
  const vaults = state.hasIdentity ? (await client.listVaults(reading)).vaults : []
  const canList = state.isReachable || (isAskedFor && !state.isSyncChosen)
  const cloud = state.hasIdentity && canList ? await readCloud(client) : NOT_LISTED
  return { hasIdentity: state.hasIdentity, isReachable: state.isReachable, vaults, cloud }
}

interface VaultsShown {
  readonly hasIdentity: Ref<boolean>
  readonly isReachable: Ref<boolean>
  readonly vaults: Ref<readonly Vault[]>
  readonly remote: Ref<readonly RemoteVault[]>
  readonly cloudProblem: Ref<string>
}

function showCloud(shown: VaultsShown, cloud: CloudList): void {
  shown.remote.value = cloud.vaults
  shown.cloudProblem.value = cloud.problem
}

function showVaults(shown: VaultsShown, read: VaultsRead): void {
  shown.hasIdentity.value = read.hasIdentity
  shown.isReachable.value = read.isReachable
  shown.vaults.value = read.vaults
}

function createVaultsReader(
  client: VaultsClient,
  isAskedFor: boolean,
  shown: VaultsShown,
  now: () => Date,
) {
  let latest = 0
  let listing = 0
  let listedAt = Number.NEGATIVE_INFINITY
  let isListed = false
  const startListing = (turn: number): void => {
    listing = turn
    listedAt = now().getTime()
    isListed = false
  }
  const showListed = (turn: number, cloud: CloudList): void => {
    if (turn !== listing) return
    showCloud(shown, cloud)
    isListed = cloud.isListed
  }
  return {
    read: async (): Promise<void> => {
      const turn = ++latest
      startListing(turn)
      try {
        const read = await readVaults(client, isAskedFor)
        if (turn === latest) showVaults(shown, read)
        showListed(turn, read.cloud)
      } catch (failure) {
        if (turn === latest) throw failure
      }
    },
    apply: async (change: StatusChange): Promise<void> => {
      const turn = ++latest
      const wasReachable = shown.isReachable.value
      shown.hasIdentity.value = change.status.hasIdentity
      shown.isReachable.value = change.status.isReachable
      shown.vaults.value = change.status.hasIdentity ? change.vaults : []
      if (!change.status.hasIdentity || !change.status.isReachable) return
      const isRetryDue = !isListed && now().getTime() - listedAt >= REFRESH_MS
      if (wasReachable && !isRetryDue) return
      startListing(turn)
      showListed(turn, await readCloud(client))
    },
  }
}

function repeatLoad(timer: Timer, load: () => Promise<void>): () => void {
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

function followStore(
  store: Pick<StatusStore, 'change'>,
  load: () => Promise<void>,
  apply: (change: StatusChange) => Promise<void>,
): () => void {
  const loading = load()
  return follow(store.change, (change) => {
    if (change !== undefined) loading.then(() => apply(change)).catch(() => undefined)
  })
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
  } = options
  const vaults = shallowRef<readonly Vault[]>([])
  const remote = shallowRef<readonly RemoteVault[]>([])
  const cloudProblem = ref('')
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
  const { read, apply } = createVaultsReader(
    client,
    isAskedFor,
    {
      hasIdentity,
      isReachable,
      vaults,
      remote,
      cloudProblem,
    },
    now,
  )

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
    store === undefined ? repeatLoad(timer, load) : followStore(store, load, apply)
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
      skeletonRows: computed(() => knownRowCount.value),
      freeVaults,
      cloudVaults,
      cloudProblem,
      canGetFromCloud,
      pendingConfirm: connection.pendingConfirm,
      ...removal.state,
    },
    actions: { load, watch, ...connection.actions, ...removal.actions },
  }
}
