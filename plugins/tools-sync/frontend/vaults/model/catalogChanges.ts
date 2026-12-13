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
  return [change.status.catalogChanges, ...synced].join(' ')
}

/**
 * Asks the window to read its cloud vaults again each time the status counts another change of the catalog of the
 * synced vaults, which the server hints for the writes of other devices, or the vaults this device syncs change, which
 * covers the writes of this device. The first status the store gets asks nothing, for the window reads its cloud vaults
 * when it opens. Returns the stop of the following.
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
