/**
 * The search settings of the phone: the plugin of semantic search, found by its capability, turned on with its source,
 * the model on the phone or the connection to Numen Compute the core detects, and off again, the recipes the index keeps vectors of, how far the
 * vault is indexed by meaning, and whether its first scan is done.
 */
import {
  WIRE_ERROR_CODE,
  createConnectionCallClient,
  createVectorRecipeClient,
} from '@numen/core-client'
import { llm } from '@numen/plugin-sdk/contracts'
import { asFailure, asValue, type Result } from '@numen/result'
import type { MobileClients, SettingsClients } from '@/shared/api/clients'
import { t } from '@/shared/lib/t'
import type {
  IndexProgress,
  SearchSource,
  SemanticSearch,
  VectorRecipe,
} from '../lib/semanticSearch'

/** The capability of the plugin of semantic search. */
const SEARCH_SOURCE = 'search.source'

/** The rows of the shell answer the operation; the core uses the connections it detected. */
const SHELL = 'app'

type SettingsOwners = Readonly<Record<string, Readonly<Record<string, unknown>> | undefined>>

type WriteSettings = (pluginId: string, values: Readonly<Record<string, unknown>>) => Promise<void>

/** Writes the connection to Numen Compute as the source, beside `values`; the failure is the text the person reads. */
async function writeConnection(
  connectionCalls: ReturnType<typeof createConnectionCallClient>,
  write: WriteSettings,
  pluginId: string,
  values: Readonly<Record<string, unknown>>,
): Promise<Result<undefined, string>> {
  const row = (await connectionCalls.listRows(SHELL, llm.OPERATION_EMBED)).at(0)
  if (row === undefined) return asFailure(t('semanticSearch.notSignedIn'))
  await write(pluginId, {
    ...values,
    source: 'connection',
    connections: [{ connection: row.connectionId }],
  })
  return asValue(undefined)
}

/** The search settings over the settings, connection calls, vector recipes, search and vault state of the core. */
export function createSearchSettingsApi(
  clients: Pick<SettingsClients, 'settings' | 'vectorRecipes'> &
    Pick<MobileClients, 'connectionCalls' | 'search' | 'vault'>,
) {
  const connectionCalls = createConnectionCallClient(clients.connectionCalls)
  const recipes = createVectorRecipeClient(clients.vectorRecipes)
  const write: WriteSettings = async (pluginId, values) => {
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
      const source = owners[plugin.id]?.source
      return {
        pluginId: plugin.id,
        isOn: typeof enabled === 'boolean' ? enabled : !plugin.isOffByDefault,
        source: source === 'local' ? 'local' : 'connection',
      }
    },

    /** Turns semantic search on with `source`; the failure is the text the person reads. */
    turnOn: async (pluginId: string, source: SearchSource): Promise<Result<undefined, string>> => {
      if (source === 'connection')
        return writeConnection(connectionCalls, write, pluginId, { enabled: true })
      await write(pluginId, { enabled: true })
      return asValue(undefined)
    },

    /** Makes `source` the source of semantic search; the failure is the text the person reads. */
    chooseSource: async (
      pluginId: string,
      source: SearchSource,
    ): Promise<Result<undefined, string>> => {
      if (source === 'connection') return writeConnection(connectionCalls, write, pluginId, {})
      await write(pluginId, { source })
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

    /** How far the shown vault is indexed by meaning, and nothing with no search source or no vault shown. */
    readIndexProgress: async (): Promise<IndexProgress | undefined> => {
      const answer = await clients.search.getIndexStats({})
      if (answer.error !== WIRE_ERROR_CODE.UNSPECIFIED) return undefined
      return { vectorCount: Number(answer.vectorCount), chunkCount: Number(answer.chunkCount) }
    },

    /** Whether the first scan of the shown vault still runs; until it is done search finds only the notes it read. */
    isScanning: async (): Promise<boolean> => {
      const { scan } = await clients.vault.getVaultState({})
      return scan !== undefined && !scan.isReady && scan.error === ''
    },

    /** Deletes the vectors of `recipe`; the failure is the text the person reads. */
    deleteRecipe: async (recipe: string): Promise<Result<undefined, string>> => {
      const answer = await recipes.delete(recipe)
      if (answer.ok) return asValue(undefined)
      return asFailure(
        answer.error.error === 'inUse' ? t('semanticSearch.vectorsInUse') : answer.error.message,
      )
    },
  }
}

export type SearchSettingsApi = ReturnType<typeof createSearchSettingsApi>
