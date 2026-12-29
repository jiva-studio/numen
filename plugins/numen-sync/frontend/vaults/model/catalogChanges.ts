import { computed, watch } from 'vue'
import type { VaultsHost } from '@numen/plugin-sdk'
import { runInBackground } from '@numen/ui'
import type { StatusChange } from '../api/vaults'
import type { StatusStore } from './statusStore'

const getCatalogKey = (change: StatusChange | undefined): string | undefined => {
  if (change === undefined) return undefined
  const synced = change.vaults
    .filter((one) => one.state === 'connected')
    .map((one) => one.remoteId)
    .sort()
  return [change.status.isSyncChosen, change.status.catalogChanges, ...synced].join(' ')
}

/**
 * Refreshes the cloud vaults of the window when Numen Sync is chosen, or the catalog or the synced vaults change, not on
 * the first status.
 */
export function followCatalogChanges(deps: {
  readonly store: Pick<StatusStore, 'change'>
  readonly vaults: Pick<VaultsHost, 'refreshCloud'> | undefined
  readonly onFailure: (failure: unknown) => void
}): () => void {
  return watch(
    computed(() => getCatalogKey(deps.store.change.value)),
    (key, before) => {
      const refresh = deps.vaults?.refreshCloud
      if (key === undefined || before === undefined || refresh === undefined) return
      runInBackground(refresh(), deps.onFailure)
    },
  )
}
