import { computed, watch } from 'vue'
import type { VaultsHost } from '@numen/plugin-sdk'
import { runInBackground } from '@numen/ui'
import type { StatusStore } from './statusStore'

/**
 * Asks the window to read its cloud vaults again each time the status tells that the catalog of the synced vaults
 * changed: a vault was added to or removed from the cloud, here or on another device. The first status the store gets
 * asks nothing, for the window reads its cloud vaults when it opens. Returns the stop of the following.
 */
export function followCatalogChanges(deps: {
  readonly store: Pick<StatusStore, 'change'>
  readonly vaults: Pick<VaultsHost, 'refreshCloud'> | undefined
  readonly onFailure: (failure: unknown) => void
}): () => void {
  return watch(
    computed(() => deps.store.change.value?.status.catalogChanges),
    (changes, before) => {
      const refresh = deps.vaults?.refreshCloud
      if (changes === undefined || before === undefined || refresh === undefined) return
      runInBackground(refresh(), deps.onFailure)
    },
  )
}
