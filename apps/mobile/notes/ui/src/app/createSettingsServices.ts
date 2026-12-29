import { createHistoryDataApi } from '@/features/history-data'
import { createSearchSettingsApi } from '@/entities/semantic-search'
import { createChatSettingsApi } from '@/features/agent-chat'
import { createSettingsState } from '@/features/settings-state'
import { createSettingsClients, type MobileClients, type startCore } from '@/shared/api/clients'

type StateApis = Omit<Parameters<typeof createSettingsState>[0], 'search'>

type SettingsCore = Pick<
  Awaited<ReturnType<typeof startCore>>,
  'transport' | 'plugins' | 'chatHistoryService'
>

/** Creates the calls of semantic search, of the saved chats and of the history, and the state of the settings, which starts to read. */
export function createSettingsServices(
  core: SettingsCore,
  clients: MobileClients,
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
    searchSettings,
    chatSettings,
    settingsState: createSettingsState({ ...apis, search: searchSettings }),
  }
}
