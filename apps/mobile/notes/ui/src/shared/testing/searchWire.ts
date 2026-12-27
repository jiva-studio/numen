/**
 * The messages the core answers the search settings of the phone with, and the clients of the screen over the answers a
 * test gives.
 */
import { createCoreTransport, type CoreAnswers } from '@numen/core-client/testing'
import { createMobileClients, createSettingsClients } from '@/shared/api/clients'

type ServiceAnswers<Name extends keyof CoreAnswers> = NonNullable<CoreAnswers[Name]>

/** The calls the search settings make, each answered as the test says. */
export type SearchAnswers = Pick<
  ServiceAnswers<'settingsService'>,
  'getSettings' | 'writeSettings'
> &
  Pick<ServiceAnswers<'connectionCalls'>, 'listRows'> &
  Pick<ServiceAnswers<'search'>, 'getIndexStats'> &
  Pick<ServiceAnswers<'vault'>, 'getVaultState'> &
  Pick<ServiceAnswers<'vectorRecipes'>, 'listVectorRecipes' | 'deleteVectorRecipe'>

/** The answer of one call, for a mock that records what was sent. */
export type SearchAnswer<Name extends keyof SearchAnswers> = NonNullable<SearchAnswers[Name]>

/** The plugin of semantic search built into the phone. */
export const SEARCH_PLUGIN = 'test.search-source'

/** The connection to Numen Compute the core detects. */
export const COMPUTE_CONNECTION = 'test.compute-provider/numen-compute/Numen Compute'

/** The vectors search uses now. */
export const CURRENT_RECIPE = {
  recipe: 'compute|e5-large|1024',
  name: 'Numen Compute',
  width: 1024,
  size: 4_200_000n,
  isCurrent: true,
}

/** The vectors an earlier source left. */
export const OLD_RECIPE = {
  recipe: 'local|e5-small|384',
  name: '',
  width: 384,
  size: 1_536_000n,
  isCurrent: false,
}

/** A vault whose every chunk has a vector. */
export const INDEX_STATS = {
  recipe: CURRENT_RECIPE.recipe,
  model: 'e5-large',
  dimensions: 1024n,
  chunkCount: 12n,
  vectorCount: 12n,
}

/** The settings of the core with these of the plugin of semantic search, which is off by default. */
export const createSettingsAnswer = (settings: Readonly<Record<string, unknown>> = {}) => ({
  settingsJson: JSON.stringify({ [SEARCH_PLUGIN]: settings }),
  plugins: [{ id: SEARCH_PLUGIN, capabilities: ['search.source'], isOffByDefault: true }],
})

/** The state of the shown vault, its first scan done or still running. */
export const createVaultAnswer = (isScanReady = true) => ({
  id: 'garden',
  name: 'Garden',
  path: '/phone/vaults/Garden',
  scan: { isReady: isScanReady },
})

/**
 * The clients of the search settings over `answers`. A call left out is answered for a phone with an identity, semantic
 * search off, the first scan done and the vectors of two sources; a write and a delete left out are unimplemented,
 * which rejects them.
 */
export function createScriptedSearchClients(answers: SearchAnswers = {}) {
  const {
    getSettings = () => createSettingsAnswer(),
    writeSettings,
    listRows = () => ({
      rows: [{ connectionId: COMPUTE_CONNECTION, connectionName: 'Numen Compute' }],
    }),
    getIndexStats = () => INDEX_STATS,
    getVaultState = () => createVaultAnswer(),
    listVectorRecipes = () => ({ recipes: [CURRENT_RECIPE, OLD_RECIPE] }),
    deleteVectorRecipe,
  } = answers
  const transport = createCoreTransport({
    settingsService: { getSettings, ...(writeSettings && { writeSettings }) },
    connectionCalls: { listRows },
    search: { getIndexStats },
    vault: { getVaultState },
    vectorRecipes: { listVectorRecipes, ...(deleteVectorRecipe && { deleteVectorRecipe }) },
  })
  const { settings, vectorRecipes } = createSettingsClients(transport)
  const { connectionCalls, search, vault } = createMobileClients(transport)
  return { settings, vectorRecipes, connectionCalls, search, vault }
}
