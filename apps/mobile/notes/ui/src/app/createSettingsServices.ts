import type { Ref } from 'vue'
import { createHistoryDataApi } from '@/features/history-data'
import { createSearchSettingsApi } from '@/entities/semantic-search'
import { createRenameFollower, type Vault } from '@/entities/vault'
import { createChatSettingsApi } from '@/features/agent-chat'
import { createSettingsState } from '@/features/settings-state'
import { createSettingsClients, type MobileClients, type startCore } from '@/shared/api/clients'

type StateApis = Omit<Parameters<typeof createSettingsState>[0], 'search'>

type SettingsCore = Pick<
  Awaited<ReturnType<typeof startCore>>,
  'transport' | 'plugins' | 'chatHistoryService'
>

/** Creates the calls of semantic search, of the saved chats and of the history, what renames the open vault, and the state of the settings, which starts to read. */
export function createSettingsServices(
  core: SettingsCore,
  clients: MobileClients,
  openVault: Ref<Vault>,
  apis: StateApis,
) {
  const settings = createSettingsClients(core.transport)
  const searchSettings = createSearchSettingsApi({
    ...settings,
    connectionCalls: clients.connectionCalls,
    search: clients.search,
    vault: clients.vault,
  })
  const chatSettings = createChatSettingsApi({
    plugins: core.plugins,
    service: core.chatHistoryService,
    vaults: apis.vaults,
    data: settings.pluginData,
  })
  const historyData = createHistoryDataApi({ vaults: apis.vaults, data: settings.pluginData })
  return {
    historyData,
    onVaultRename: createRenameFollower(openVault),
    searchSettings,
    chatSettings,
    settingsState: createSettingsState({ ...apis, search: searchSettings }),
  }
}
