import { chathistory } from '@numen/plugin-sdk/contracts'
import { asFailure, asValue, type Result } from '@numen/result'
import type { Vault, VaultApi } from '@/entities/vault'
import type { SettingsClients } from '@/shared/api/clients'
import { formatCallClause } from '@/shared/api/errors'
import { getFailureText } from '@/shared/api/getFailureText'
import type { PluginCaller } from '@/shared/api/pluginService'
import { createChatHistoryApi } from './history'

const PAGE_SIZE = 100

interface ChatSettingsDeps {
  readonly plugins: PluginCaller
  readonly service: string
  readonly vaults: Pick<VaultApi, 'getOpenVault'>
  readonly data: SettingsClients['pluginData']
}

/** The open vault and how many chats it has. */
export interface VaultChats {
  readonly vault: Vault
  readonly count: number
}

export type ChatSettingsApi = ReturnType<typeof createChatSettingsApi>

/** Creates the calls of the retention setting of the phone and of the deletion of the chats of a vault. */
export function createChatSettingsApi({ plugins, service, vaults, data }: ChatSettingsDeps) {
  const retention = chathistory.createRetentionClient({
    async call(method, request) {
      const answer = await plugins.call(service, method, request)
      if (answer.ok) return answer
      return asFailure({ code: answer.error.code, message: getFailureText(service, answer.error) })
    },
  })

  async function countVaultChats(): Promise<Result<VaultChats, string>> {
    const open = await vaults.getOpenVault()
    if (!open.ok) return open
    const vault = open.value
    const history = createChatHistoryApi(plugins, service, () => vault.id)
    let cursor = ''
    let count = 0
    do {
      const page = await history.listChats({
        sort: 'lastMessageAt',
        order: 'desc',
        cursor,
        limit: PAGE_SIZE,
      })
      if (!page.ok) return asFailure(page.error.message)
      count += page.value.chats.length
      cursor = page.value.nextCursor
    } while (cursor)
    return asValue({ vault, count })
  }

  async function deleteVaultChats(vaultId: string): Promise<Result<undefined, string>> {
    try {
      await data.deletePluginData({ pluginId: service }, { headers: { 'Numen-Vault': vaultId } })
      return asValue(undefined)
    } catch (error) {
      return asFailure(formatCallClause(error))
    }
  }

  return { retention, countVaultChats, deleteVaultChats }
}
