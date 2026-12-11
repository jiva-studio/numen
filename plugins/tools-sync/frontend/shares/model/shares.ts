import { getCurrentScope, onScopeDispose, reactive, ref } from 'vue'
import type {
  FolderSharesClient,
  ReceivedShare,
  ReceivedSharesClient,
  ReceivedState,
  SharedFolder,
} from '../api/shares'
import { SHARING_WORDS } from '../lib/sharingWords'
import { WORDS } from '../../words'
import { getShortFingerprint } from '../lib/fingerprint'
import { createPoller, GLOBAL_TIMER, type Timer } from '../../api/polling'
import { getFailureCode } from '../../api/failure'
import { REQUIREMENT_UNMET } from '../../api/call'
import { getErrorMessage, isServerAway } from '../../api/failure'

const REFRESH_MS = 2000
const MAX_RETRY_MS = 60_000

export interface ReceivedRow {
  readonly vaultId: string
  readonly name: string
  readonly ownerShort: string
  readonly stateLabel: string
  readonly tone: 'ok' | 'warning' | 'alarm'
}

export interface DeviceRow {
  readonly fingerprint: string
  readonly name: string
}

export interface GivenRow {
  readonly vaultId: string
  readonly folder: string
  readonly isCreating: boolean
  readonly devices: readonly DeviceRow[]
}

const RECEIVED_LABELS: Record<ReceivedState, 'receiving' | 'receivedReady' | 'receivedEnded'> = {
  receiving: 'receiving',
  ready: 'receivedReady',
  ended: 'receivedEnded',
}

const RECEIVED_TONES: Record<ReceivedState, ReceivedRow['tone']> = {
  receiving: 'warning',
  ready: 'ok',
  ended: 'alarm',
}

const getReceivedRow = (share: ReceivedShare): ReceivedRow => ({
  vaultId: share.vaultId,
  name: share.name,
  ownerShort: getShortFingerprint(share.ownerFingerprint),
  stateLabel: SHARING_WORDS[RECEIVED_LABELS[share.state]],
  tone: RECEIVED_TONES[share.state],
})

const getGivenRow = (share: SharedFolder): GivenRow => ({
  vaultId: share.vaultId,
  folder: share.folder,
  isCreating: share.state === 'creating',
  devices: share.readers
    .filter((one) => one.state === 'active')
    .map((one) => ({
      fingerprint: one.fingerprint,
      name: SHARING_WORDS.deviceLabel(one.label, getShortFingerprint(one.fingerprint)),
    })),
})

export interface LoadFailure {
  readonly kind: 'noIdentity' | 'unreachable' | 'other'
  readonly text: string
}

const getLoadFailure = (failure: unknown): LoadFailure => {
  if (getFailureCode(failure) === REQUIREMENT_UNMET) {
    return { kind: 'noIdentity', text: WORDS.noIdentity }
  }
  if (isServerAway(failure))
    return { kind: 'unreachable', text: SHARING_WORDS.sharedServerUnreachable }
  return { kind: 'other', text: getErrorMessage(failure) }
}

export interface SharesViewOptions {
  readonly given: FolderSharesClient
  readonly received: ReceivedSharesClient
  readonly refreshMs?: number
  readonly timer?: Timer
}

function createRemovalGuard() {
  const running = new Set<string>()
  return async (row: GivenRow, device: DeviceRow, work: () => Promise<void>): Promise<void> => {
    const key = `${row.vaultId}\n${row.folder}\n${device.fingerprint}`
    if (running.has(key)) return
    running.add(key)
    try {
      await work()
    } finally {
      running.delete(key)
    }
  }
}

function createLeave(leave: (row: ReceivedRow) => Promise<void>) {
  const pendingLeave = ref<ReceivedRow | null>(null)
  return {
    pendingLeave,
    askLeave: (row: ReceivedRow): void => {
      pendingLeave.value = row
    },
    cancelLeave: (): void => {
      pendingLeave.value = null
    },
    confirmLeave: (): Promise<void> => {
      const row = pendingLeave.value
      pendingLeave.value = null
      return row === null ? Promise.resolve() : leave(row)
    },
  }
}

/**
 * What the page "Shared folders" holds: the folders this identity shares with their devices, and the folders shared with
 * it. A removal of a device asked while the same removal runs does nothing.
 */
export function createSharesView(options: SharesViewOptions) {
  const { given, received } = options
  const gives = ref<readonly GivenRow[]>([])
  const receives = ref<readonly ReceivedRow[]>([])
  const error = ref('')
  const loadFailure = ref<LoadFailure | null>(null)
  const refreshMs = options.refreshMs ?? REFRESH_MS
  let failedReads = 0
  const runRemoval = createRemovalGuard()
  const poller = createPoller({
    timer: options.timer ?? GLOBAL_TIMER,
    delayMs: () => Math.min(refreshMs * 2 ** failedReads, MAX_RETRY_MS),
    onFail: fail,
  })

  if (getCurrentScope() !== undefined) onScopeDispose(poller.stop)
  let latest = 0

  function fail(failure: unknown): void {
    error.value = isServerAway(failure)
      ? SHARING_WORDS.sharedServerUnreachable
      : getErrorMessage(failure)
  }

  async function load(): Promise<void> {
    const turn = ++latest
    try {
      const [shared, taken] = await Promise.all([given.listShares(), received.listReceived()])
      if (turn !== latest) return
      gives.value = shared.map(getGivenRow)
      receives.value = taken.map(getReceivedRow)
      error.value = ''
      loadFailure.value = null
      failedReads = 0
      const isBusy =
        shared.some((one) => one.state === 'creating') ||
        taken.some((one) => one.state === 'receiving')
      if (isBusy) poller.runAgain(load)
    } catch (failure) {
      if (turn !== latest) return
      loadFailure.value = getLoadFailure(failure)
      failedReads += 1
      poller.runAgain(load)
    }
  }

  async function change(work: () => Promise<void>): Promise<void> {
    try {
      await work()
      await load()
    } catch (failure) {
      fail(failure)
    }
  }

  return reactive({
    gives,
    receives,
    error,
    loadFailure,
    load,
    fail,
    removeAccess: (row: GivenRow, device: DeviceRow): Promise<void> =>
      runRemoval(row, device, () =>
        change(() =>
          given.removeReader({
            vaultId: row.vaultId,
            folder: row.folder,
            fingerprint: device.fingerprint,
          }),
        ),
      ),
    stopSharing: (row: GivenRow): Promise<void> =>
      change(() => given.stopShare({ vaultId: row.vaultId, folder: row.folder })),
    ...createLeave((row) => change(() => received.leaveShare({ vaultId: row.vaultId }))),
    stop: poller.stop,
  })
}

export type SharesView = ReturnType<typeof createSharesView>
