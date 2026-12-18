/**
 * The search settings of the phone: the plugin of semantic search, found by its capability, turned on through the
 * connection to Numen Compute the core detects and off again, and the recipes the index keeps vectors of.
 */
import { createConnectionCallClient, createVectorRecipeClient } from '@numen/core-client'
import { llm } from '@numen/plugin-sdk/contracts'
import { asFailure, asValue, type Result } from '@numen/result'
import type { MobileClients, SettingsClients } from '@/shared/api/clients'
import type { SemanticSearch, VectorRecipe } from '../lib/semanticSearch'
import { WORDS } from '../words'

/** The capability of the plugin of semantic search. */
const SEARCH_SOURCE = 'search.source'

/** The rows of the shell answer the operation; the core uses the connections it detected. */
const SHELL = 'app'

type SettingsOwners = Readonly<Record<string, Readonly<Record<string, unknown>> | undefined>>

/** The search settings over the settings, connection calls and vector recipes of the core. */
export function createSearchSettingsApi(
  clients: SettingsClients & Pick<MobileClients, 'connectionCalls'>,
) {
  const connectionCalls = createConnectionCallClient(clients.connectionCalls)
  const recipes = createVectorRecipeClient(clients.vectorRecipes)
  const write = async (pluginId: string, values: Readonly<Record<string, unknown>>) => {
    await clients.settings.writeSettings({
      settings: Object.entries(values).map(([key, value]) => ({
        keyPath: [pluginId, key],
        value: JSON.stringify(value),
      })),
    })
  }

  return {
    /** The plugin of semantic search and whether it is on, and nothing on a phone without one. */
    read: async (): Promise<SemanticSearch | undefined> => {
      const answer = await clients.settings.getSettings({})
      const plugin = answer.plugins.find((one) => one.capabilities.includes(SEARCH_SOURCE))
      if (plugin === undefined) return undefined
      const owners = JSON.parse(answer.settingsJson) as SettingsOwners
      const enabled = owners[plugin.id]?.enabled
      return {
        pluginId: plugin.id,
        isOn: typeof enabled === 'boolean' ? enabled : !plugin.isOffByDefault,
      }
    },

    /** Turns semantic search on through the connection to Numen Compute; the failure is the text the person reads. */
    turnOn: async (pluginId: string): Promise<Result<undefined, string>> => {
      const row = (await connectionCalls.listRows(SHELL, llm.OPERATION_EMBED)).at(0)
      if (row === undefined) return asFailure(WORDS.notSignedIn)
      await write(pluginId, {
        enabled: true,
        source: 'connection',
        connections: [{ connection: row.connectionId }],
      })
      return asValue(undefined)
    },

    /** Turns semantic search off; search finds by the words alone. */
    turnOff: (pluginId: string): Promise<void> => write(pluginId, { enabled: false }),

    /** Every recipe the index keeps vectors of. */
    listRecipes: async (): Promise<readonly VectorRecipe[]> =>
      (await recipes.list()).map((one) => ({
        recipe: one.recipe,
        name: one.name,
        width: one.width,
        size: one.size,
        isCurrent: one.isCurrent,
      })),

    /** Deletes the vectors of `recipe`; the failure is the text the person reads. */
    deleteRecipe: async (recipe: string): Promise<Result<undefined, string>> => {
      const answer = await recipes.delete(recipe)
      if (answer.ok) return asValue(undefined)
      return asFailure(answer.error.error === 'inUse' ? WORDS.inUse : answer.error.message)
    },
  }
}

export type SearchSettingsApi = ReturnType<typeof createSearchSettingsApi>
