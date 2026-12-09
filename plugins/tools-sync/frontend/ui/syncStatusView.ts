import { defineComponent, h } from 'vue'
import type { SyncState } from '../model/sync'
import SyncIndicator from './SyncIndicator.vue'

/** The slot view of the title bar; `onSync` syncs the vault the window shows. */
export function createSyncView(state: SyncState, onSync: () => void) {
  return defineComponent({
    name: 'SyncStatusView',
    setup: () => () => h(SyncIndicator, { state, onSync }),
  })
}
