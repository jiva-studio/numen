import { computed, type ComputedRef } from 'vue'
import type { SyncApi } from '../api/syncService'
import {
  ENDED_DOWNLOAD,
  UNKNOWN_DOWNLOAD,
  getFirstDownload,
  type FirstDownload,
} from '../lib/firstDownload'
import { useSyncStatus } from './useSyncStatus'

/**
 * Follows the first download of the vault the phone shows while `isActive` is true. A phone whose Numen Sync gives no
 * status downloads nothing, so the download counts as ended.
 */
export function useFirstDownload(
  api: Pick<SyncApi, 'watchStatus'>,
  isActive: () => boolean,
): ComputedRef<FirstDownload> {
  const { status, isUnavailable } = useSyncStatus(api, isActive)
  return computed(() => {
    if (status.value) return getFirstDownload(status.value)
    return isUnavailable.value ? ENDED_DOWNLOAD : UNKNOWN_DOWNLOAD
  })
}
