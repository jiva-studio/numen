import { defineComponent, h } from 'vue'
import type { DeletionsChoice } from '../api/vaults'
import type { SyncState } from '../model/sync'
import SyncIndicator from './SyncIndicator.vue'

export function createSyncView(
  state: SyncState,
  resolve: (vaultId: string, pauseId: string, choice: DeletionsChoice) => void,
) {
  return defineComponent({
    name: 'SyncStatusView',
    setup: () => () =>
      h(SyncIndicator, { state, onSync: () => state.currentVault.sync(), onResolve: resolve }),
  })
}
