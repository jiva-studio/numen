import type { MobileClients } from '@/shared/api/clients'
import type { VaultApi } from '../lib/vault'

/** The calls of the vault service over `vault`, in the window's own types. */
export function createVaultApi(vault: MobileClients['vault']): VaultApi {
  return {
    async getVaultState() {
      const answer = await vault.getVaultState({})
      return { id: answer.id, name: answer.name, path: answer.path }
    },
  }
}
