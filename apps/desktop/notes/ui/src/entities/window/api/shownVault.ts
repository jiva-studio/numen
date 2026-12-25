import type { WindowClients } from '@/shared/api/clients'
import { WINDOW } from './window'

/** Asks the core which vault it opened this window on. */
export const createShownVaultApi = (windowService: WindowClients['windowService']) => {
  let openingVaultId = ''

  return {
    /** The id of the vault this window shows. */
    getShownVault: async (): Promise<string> => {
      const { vaultId } = await windowService.getCurrentVault({ windowId: WINDOW })
      if (!openingVaultId) openingVaultId = vaultId
      return vaultId
    },
    /** Destructive actions stay bound to the first vault shown until the window reloads. */
    getOpeningVaultId: () => openingVaultId,
  }
}
