export { watchVaultChanges } from './api/changes'
export { createVaultApi } from './api/vaults'
export {
  getVaultAvatar,
  getVaultTitle,
  type SyncedVault,
  type SyncedVaults,
  type Vault,
  type VaultApi,
} from './lib/vault'
export { createRenameFollower } from './model/createRenameFollower'
export { followRenames } from './model/followRenames'
export { readOpenVault } from './model/readOpenVault'
export { useVaultChanges, type WatchVaultChanges } from './model/useVaultChanges'
