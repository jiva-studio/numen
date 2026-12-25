import { createApi } from '@numen/plugin-sdk'
import { chathistory } from '@numen/plugin-sdk/contracts'

export type RetentionClient = ReturnType<typeof chathistory.createRetentionClient>

/** Creates the client of the retention setting, one for all vaults on this device. */
export function createRetentionApi(): RetentionClient {
  const api = createApi('md.numen.agents.chat.history')
  return chathistory.createRetentionClient({ call: (method, request) => api.call(method, request) })
}
