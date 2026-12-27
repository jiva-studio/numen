/**
 * The search settings of the phone of the stories, behind the real clients: semantic search on through Numen Compute,
 * every chunk of the vault with a vector, and the vectors of an earlier source, which a story deletes.
 */
import { WIRE_ERROR_CODE } from '@numen/core-client'
import {
  CURRENT_RECIPE,
  INDEX_STATS,
  OLD_RECIPE,
  createScriptedSearchClients,
  createSettingsAnswer,
} from '@/shared/testing/searchWire'

export function createStorySearch() {
  let isOn = true
  let recipes = [CURRENT_RECIPE, { ...OLD_RECIPE, name: 'E5 small' }]
  return createScriptedSearchClients({
    getSettings: () => createSettingsAnswer({ enabled: isOn }),
    writeSettings: ({ settings }) => {
      isOn = settings.some(({ keyPath, value }) => keyPath[1] === 'enabled' && value === 'true')
      return {}
    },
    getIndexStats: () => (isOn ? INDEX_STATS : { error: WIRE_ERROR_CODE.NO_SEARCH_SOURCE }),
    listVectorRecipes: () => ({ recipes }),
    deleteVectorRecipe: ({ recipe }) => {
      recipes = recipes.filter((one) => one.recipe !== recipe)
      return {}
    },
  })
}
