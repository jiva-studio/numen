import { shallowRef, type ShallowRef } from 'vue'
import { NOT_STARTED, type ApiError } from '@numen/plugin-sdk'
import { win } from '@numen/ui'
import { REQUIREMENT_UNMET } from '../../api/call'
import type { StatusChange, StatusClient } from '../api/vaults'
import { GLOBAL_TIMER, type Timer } from '../../api/polling'

const RETRY_NOT_STARTED_MS = 30_000
const RETRY_SOON_MS = 5000

const NO_IDENTITY: StatusChange = {
  status: {
    hasIdentity: false,
    isSyncChosen: false,
    isReachable: false,
    stopReason: '',
    subscriptionChanges: 0,
    catalogChanges: 0,
  },
  phase: 'none',
  vaults: [],
}

const NOT_CHOSEN: StatusChange = {
  ...NO_IDENTITY,
  status: { ...NO_IDENTITY.status, hasIdentity: true },
}

/** Whether the window is shown, and a listener of its changes that the returned function removes. */
export interface Visibility {
  isVisible(): boolean
  onChange(listener: () => void): () => void
}

const WINDOW_VISIBILITY: Visibility = {
  isVisible: () => win.document.visibilityState !== 'hidden',
  onChange: (listener) => {
    win.document.addEventListener('visibilitychange', listener)
    return () => win.document.removeEventListener('visibilitychange', listener)
  },
}

/**
 * The status of this device and its vaults as the stream last sent it, undefined until the first answer. One store
 * serves every view of the window.
 */
export interface StatusStore {
  readonly change: Readonly<ShallowRef<StatusChange | undefined>>
  /** Listens again at once, as after an action of this window that changed the status. */
  refresh(): void
  start(): void
  stop(): void
}

interface StreamEnd {
  readonly change: StatusChange | undefined
  readonly retryMs: number
}

const NOT_STARTED_END: StreamEnd = { change: NOT_CHOSEN, retryMs: RETRY_NOT_STARTED_MS }
const NO_IDENTITY_END: StreamEnd = { change: NO_IDENTITY, retryMs: RETRY_SOON_MS }
const FAILED_END: StreamEnd = { change: undefined, retryMs: RETRY_SOON_MS }

const getStreamEnd = (failure: ApiError | null): StreamEnd => {
  if (failure?.code === NOT_STARTED) return NOT_STARTED_END
  if (failure?.code === REQUIREMENT_UNMET) return NO_IDENTITY_END
  return FAILED_END
}

/**
 * Follows the status stream of the backend while the window is shown, and closes it while the window is hidden. The
 * stream never starts the backend: one that does not run answers that Numen Sync is not chosen, and the store asks
 * again after 30 s or at the next refresh, or that the device has no identity, and the store asks again after 5 s, for
 * the window tells no plugin when an identity is made. Any other end is asked again after 5 s.
 */
export function createStatusStore(deps: {
  readonly client: StatusClient
  readonly timer?: Timer
  readonly visibility?: Visibility
}): StatusStore {
  const { client, timer = GLOBAL_TIMER, visibility = WINDOW_VISIBILITY } = deps
  const change = shallowRef<StatusChange | undefined>(undefined)
  let listening: AbortController | undefined
  let retry: ReturnType<Timer['set']> | undefined
  let stopVisibility: (() => void) | undefined

  const close = (): void => {
    listening?.abort()
    listening = undefined
    if (retry !== undefined) timer.clear(retry)
    retry = undefined
  }

  const follow = async (signal: AbortSignal): Promise<ApiError | null> => {
    const stream = client.watchStatus(signal)
    for (let next = await stream.next(); !signal.aborted; next = await stream.next()) {
      if (next.done === true) return next.value
      change.value = next.value
    }
    return null
  }

  const listen = (): void => {
    if (listening !== undefined || stopVisibility === undefined || !visibility.isVisible()) return
    const controller = new AbortController()
    listening = controller
    const end = (failure: ApiError | null): void => {
      if (controller.signal.aborted) return
      listening = undefined
      const ended = getStreamEnd(failure)
      if (ended.change !== undefined) change.value = ended.change
      retry = timer.set(listen, ended.retryMs)
    }
    follow(controller.signal).then(end, () => end(null))
  }

  const onVisibility = (): void => {
    if (visibility.isVisible()) listen()
    else close()
  }

  return {
    change,
    refresh: () => {
      close()
      listen()
    },
    start: () => {
      stopVisibility ??= visibility.onChange(onVisibility)
      listen()
    },
    stop: () => {
      stopVisibility?.()
      stopVisibility = undefined
      close()
    },
  }
}
