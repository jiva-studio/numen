import { createSearchSettingsApi } from '@/entities/semantic-search'
import { createSettingsState } from '@/features/settings-state'
import { createSettingsClients, type MobileClients } from '@/shared/api/clients'

type StateApis = Omit<Parameters<typeof createSettingsState>[0], 'search'>

/** Creates the calls of semantic search and the state of the settings, which starts to read in the background. */
export function createSettingsServices(
  transport: Parameters<typeof createSettingsClients>[0],
  clients: MobileClients,
  apis: StateApis,
) {
  const searchSettings = createSearchSettingsApi({
    ...createSettingsClients(transport),
    connectionCalls: clients.connectionCalls,
    search: clients.search,
    vault: clients.vault,
  })
  return { searchSettings, settingsState: createSettingsState({ ...apis, search: searchSettings }) }
}
