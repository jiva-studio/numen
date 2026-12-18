import { ref, shallowRef } from 'vue'
import { formatError } from '@/shared/api/errors'
import type { SearchSettingsApi } from '../api/searchSettings'
import type { SemanticSearch, VectorRecipe } from '../lib/searchSettings'

/**
 * The search settings screen: the plugin of semantic search and the recipes of the index are read when it opens;
 * the switch turns semantic search on or off, and a recipe is deleted and the list read again. A refusal is kept to
 * show.
 */
export function useSearchSettings(api: SearchSettingsApi) {
  const search = shallowRef<SemanticSearch | undefined>()
  const isSwitching = ref(false)
  const recipes = shallowRef<readonly VectorRecipe[]>([])
  const deleting = ref('')
  const problem = ref('')

  const report = (error: unknown): void => {
    problem.value = formatError(error)
  }

  const loadRecipes = async (): Promise<void> => {
    recipes.value = await api.listRecipes()
  }

  async function open(): Promise<void> {
    search.value = await api.read()
    await loadRecipes()
  }

  async function switchOn(current: SemanticSearch, isOn: boolean): Promise<void> {
    if (!isOn) {
      await api.turnOff(current.pluginId)
      search.value = { ...current, isOn }
      return
    }
    const answer = await api.turnOn(current.pluginId)
    if (answer.ok) search.value = { ...current, isOn }
    else problem.value = answer.error
  }

  async function setOn(isOn: boolean): Promise<void> {
    const current = search.value
    if (current === undefined || isSwitching.value) return
    isSwitching.value = true
    problem.value = ''
    try {
      await switchOn(current, isOn)
    } catch (error) {
      report(error)
    } finally {
      isSwitching.value = false
    }
  }

  async function remove(recipe: string): Promise<void> {
    if (deleting.value !== '') return
    deleting.value = recipe
    problem.value = ''
    try {
      const answer = await api.deleteRecipe(recipe)
      if (!answer.ok) problem.value = answer.error
      await loadRecipes()
    } catch (error) {
      report(error)
    } finally {
      deleting.value = ''
    }
  }

  open().catch(report)

  return { search, isSwitching, recipes, deleting, problem, setOn, remove }
}
