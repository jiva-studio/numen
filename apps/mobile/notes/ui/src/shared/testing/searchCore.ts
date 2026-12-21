/**
 * The core of the phone for its search settings, in memory, behind the real clients: the settings of the plugin of
 * semantic search, the connection to Numen Compute the core detects once there is an identity, the recipes the
 * index keeps vectors of, of which the current one cannot be deleted, how many chunks of the shown vault carry a
 * vector while semantic search is on, and whether the first scan of the vault is done.
 */
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { createMobileClients, createSettingsClients } from '@/shared/api/clients'

/** The plugin of semantic search built into the phone. */
export const SEARCH_PLUGIN = 'test.search-source'

/** The connection to Numen Compute the core detects. */
export const COMPUTE_CONNECTION = 'test.compute-provider/numen-compute/Numen Compute'

/** The recipe of the vectors search uses now. */
export const CURRENT_RECIPE = 'compute|e5-large|1024'

/** The recipe of vectors an earlier source left. */
export const OLD_RECIPE = 'local|e5-small|384'

/** How many chunks of the shown vault can carry a vector, and how many of them do. */
export interface ChunkCounts {
  readonly vectorCount: number
  readonly chunkCount: number
}

interface SearchCoreOptions {
  readonly hasIdentity?: boolean
  readonly hasRecipes?: boolean
  readonly hasVault?: boolean
  readonly isScanReady?: boolean
  readonly chunks?: ChunkCounts
  readonly settings?: Readonly<Record<string, unknown>>
  /** The name of the recipe not in use; none by default. */
  readonly oldRecipeName?: string
}

/** A core with the plugin of semantic search off by default, and the clients of the phone over it. */
export function createSearchCore(options: SearchCoreOptions = {}) {
  const owners: Record<string, Record<string, unknown>> = {
    [SEARCH_PLUGIN]: { ...options.settings },
  }
  const current = {
    recipe: CURRENT_RECIPE,
    name: 'Numen Compute',
    width: 1024,
    size: 4_200_000n,
    isCurrent: true,
  }
  const old = { recipe: OLD_RECIPE, name: options.oldRecipeName ?? '', width: 384, size: 1_536_000n, isCurrent: false }
  const recipes = options.hasRecipes === false ? [] : [current, old]
  let chunks: ChunkCounts = options.chunks ?? { vectorCount: 12, chunkCount: 12 }
  let isScanReady = options.isScanReady ?? true
  const transport = createCoreTransport({
    settingsService: {
      getSettings: () => ({
        settingsJson: JSON.stringify(owners),
        plugins: [{ id: SEARCH_PLUGIN, capabilities: ['search.source'], isOffByDefault: true }],
      }),
      writeSettings: (request) => {
        for (const { keyPath, value } of request.settings) {
          const [owner = '', key = ''] = keyPath
          owners[owner] = { ...owners[owner], [key]: JSON.parse(value) as unknown }
        }
        return { settingsJson: JSON.stringify(owners) }
      },
    },
    connectionCalls: {
      listRows: (request) => ({
        rows:
          options.hasIdentity === false || request.operation !== 'llm.embed'
            ? []
            : [{ connectionId: COMPUTE_CONNECTION, connectionName: 'Numen Compute' }],
      }),
    },
    search: {
      getIndexStats: () => {
        if (options.hasVault === false) return { error: WIRE_ERROR_CODE.NO_VAULT }
        if (owners[SEARCH_PLUGIN].enabled !== true)
          return { error: WIRE_ERROR_CODE.NO_SEARCH_SOURCE }
        return {
          recipe: CURRENT_RECIPE,
          model: 'e5-large',
          dimensions: 1024n,
          chunkCount: BigInt(chunks.chunkCount),
          vectorCount: BigInt(chunks.vectorCount),
        }
      },
    },
    vault: {
      getVaultState: () => ({
        id: 'garden',
        name: 'Garden',
        path: '/phone/vaults/Garden',
        scan: { isReady: isScanReady },
      }),
    },
    vectorRecipes: {
      listVectorRecipes: () => ({ recipes }),
      deleteVectorRecipe: (request) => {
        const at = recipes.findIndex((one) => one.recipe === request.recipe)
        if (recipes[at]?.isCurrent === true) return { error: WIRE_ERROR_CODE.RECIPE_IN_USE }
        if (at >= 0) recipes.splice(at, 1)
        return {}
      },
    },
  })
  const { settings, vectorRecipes } = createSettingsClients(transport)
  const { connectionCalls, search, vault } = createMobileClients(transport)
  return {
    clients: { settings, vectorRecipes, connectionCalls, search, vault },
    /** The settings of the plugin of semantic search as the core keeps them. */
    getSettings: (): Readonly<Record<string, unknown>> => owners[SEARCH_PLUGIN] ?? {},
    listRecipes: () => recipes.map((one) => one.recipe),
    addCurrentRecipe: () => recipes.push(current),
    /** Embeds more chunks of the vault, as Numen Compute does in the background. */
    setChunks: (counts: ChunkCounts): void => {
      chunks = counts
    },
    /** Ends the first scan of the vault. */
    finishScan: (): void => {
      isScanReady = true
    },
  }
}
