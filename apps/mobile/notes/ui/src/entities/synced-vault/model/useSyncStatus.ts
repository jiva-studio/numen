import { onScopeDispose, shallowRef, watch, type Ref, type ShallowRef } from 'vue'
import type { SyncApi } from '../api/syncService'
import type { SyncStatus } from '../lib/syncedVault'

/** How long the phone waits before it follows the status again after the stream ended. */
const RETRY_MS = 1000

/**
 * Follows the status of Numen Sync while `isActive` is true, and again a second after the stream ended. Stops when
 * `isActive` turns false and when the scope that called it ends. `status` is the last status, undefined before the
 * first; a caller that keeps the last status passes the ref that holds it.
 */
export function useSyncStatus(
  api: SyncApi,
  isActive: () => boolean,
  status: ShallowRef<SyncStatus | undefined> = shallowRef(),
): { status: Readonly<Ref<SyncStatus | undefined>> } {
  let following: AbortController | undefined
  let retry: ReturnType<typeof setTimeout> | undefined

  function stop(): void {
    following?.abort()
    following = undefined
    clearTimeout(retry)
    retry = undefined
  }

  async function follow(signal: AbortSignal): Promise<void> {
    const stream = api.watchStatus(signal)
    for (let next = await stream.next(); next.done !== true; next = await stream.next()) {
      status.value = next.value
    }
  }

  function start(): void {
    stop()
    if (!isActive()) return
    const controller = new AbortController()
    following = controller
    const scheduleRetry = (): void => {
      if (!controller.signal.aborted) retry = setTimeout(start, RETRY_MS)
    }
    follow(controller.signal).then(scheduleRetry, scheduleRetry)
  }

  watch(isActive, start, { immediate: true })
  onScopeDispose(stop)
  return { status }
}
