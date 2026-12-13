export type { VaultsClient } from './api/vaults'
export { statusClient, vaultsClient } from './api/wire'
export { createStatusStore, type StatusStore } from './model/statusStore'
export { createSyncState } from './model/sync'
export { createSyncedFlags } from './model/syncedFlags'
export { followCatalogChanges } from './model/catalogChanges'
export {
  finishSync,
  getSyncChoice,
  SEND_AS_NEW,
  startSync,
  USE_CLOUD_COPY,
} from './model/syncVault'
export { default as EndSyncDialog } from './ui/EndSyncDialog.vue'
export { default as GetVaultDialog } from './ui/GetVaultDialog.vue'
export { default as VaultsView } from './ui/VaultsView.vue'
export { createSyncView } from './ui/syncStatusView'
