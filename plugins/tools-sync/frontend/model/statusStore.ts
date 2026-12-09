import { shallowRef, type ShallowRef } from 'vue'
import { NOT_STARTED, type ApiError } from '@numen/plugin-sdk'
import { win } from '@numen/ui'
import { REQUIREMENT_UNMET } from '../api/call'
import type { StatusChange, VaultsClient } from '../api/vaults'
import { GLOBAL_TIMER, type Timer } from './polling'

const RETRY_IDLE_MS = 30_000
const RETRY_FAILED_MS = 5000

const NO_IDENTITY: StatusChange = {
  status: { hasIdentity: false, isSyncChosen: false, isReachable: false, items: [] },
  vaults: [],
}

const NOT_CHOSEN: StatusChange = { ...NO_IDENTITY, status: { ...NO_IDENTITY.status, hasIdentity: true } }

/** Whether the window is shown, and a listener of its changes that the returned function removes. */
export interface Visibility {
  isVisible(): boolean
  onChange(listener: () => void): () => void
}

const WINDOW_VISIBILITY: Visibility = {
  isVisible: () => win.document.visibilityState === 'visible',
  onChange: (listener) => {
    win.document.addEventListener('visibilitychange', listener)
    return () => win.document.removeEventListener('visibilitychange', listener)
  },
}

/**
 * The status of this device and its vaults as the window last heard it, undefined until the first answer. One store
 * serves every view of the window.
 */
export interface StatusStore {
  readonly change: Readonly<ShallowRef<StatusChange | undefined>>
  /** Listens again at once, as after an action of this window that changed the status. */
  refresh(): void
  start(): void
  stop(): void
}

/** The change a stream that ended with the failure stands for, or undefined to keep the last one. */
const getEndedChange = (failure: ApiError | null): StatusChange | undefined => {
  if (failure?.code === NOT_STARTED) return NOT_CHOSEN
  if (failure?.code === REQUIREMENT_UNMET) return NO_IDENTITY
  return undefined
}

/**
 * Follows the status stream of the backend while the window is shown, and closes it while the window is hidden. The
 * stream never starts the backend: one that does not run answers that Numen Sync is not chosen, or that the device has
 * no identity, and the store asks again after 30 s or at the next refresh; any other end is asked again after 5 s.
 */
export function createStatusStore(deps: {
  readonly client: Pick<VaultsClient, 'watchStatus'>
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
      const ended = getEndedChange(failure)
      if (ended !== undefined) change.value = ended
      retry = timer.set(listen, ended === undefined ? RETRY_FAILED_MS : RETRY_IDLE_MS)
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
