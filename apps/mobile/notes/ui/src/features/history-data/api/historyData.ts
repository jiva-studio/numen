import { asFailure, asValue, type Result } from '@numen/result'
import type { VaultApi } from '@/entities/vault'
import type { SettingsClients } from '@/shared/api/clients'
import { formatCallClause } from '@/shared/api/errors'

/** The id the history is declared under among the data of a vault. */
const HISTORY_DATA_ID = 'history'

interface HistoryDataDeps {
  readonly vaults: Pick<VaultApi, 'getOpenVault'>
  readonly data: SettingsClients['pluginData']
}

export type HistoryDataApi = ReturnType<typeof createHistoryDataApi>

/** Creates the calls of the deletion of the history of a vault. */
export function createHistoryDataApi({ vaults, data }: HistoryDataDeps) {
  async function deleteHistory(vaultId: string): Promise<Result<undefined, string>> {
    try {
      await data.deletePluginData(
        { pluginId: HISTORY_DATA_ID },
        { headers: { 'Numen-Vault': vaultId } },
      )
      return asValue(undefined)
    } catch (error) {
      return asFailure(formatCallClause(error))
    }
  }

  return { getOpenVault: vaults.getOpenVault, deleteHistory }
}
