import { ref, shallowRef } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { SearchSettingsApi, SemanticSearch } from '@/entities/semantic-search'
import { formatError } from '@/shared/api/errors'
import { useRecipeList } from './useRecipeList'

/**
 * The search settings screen: the plugin of semantic search and the recipes of the index are read when it opens;
 * the switch turns semantic search on or off, and a recipe is deleted and the list read again. A refusal is kept to
 * show.
 */
export function useSearchSettings(api: SearchSettingsApi, timer: Timer) {
  const search = shallowRef<SemanticSearch | undefined>()
  const isLoading = ref(true)
  const isSwitching = ref(false)
  const deleting = ref('')
  const problem = ref('')

  const report = (error: unknown): void => {
    problem.value = formatError(error)
  }

  const { recipes, loadRecipes } = useRecipeList({
    list: api.listRecipes,
    timer,
    isSearchOn: () => search.value?.isOn === true,
    report,
  })

  async function open(): Promise<void> {
    search.value = await api.read()
    await loadRecipes()
  }

  async function switchOn(current: SemanticSearch, isOn: boolean): Promise<void> {
    if (!isOn) {
      await api.turnOff(current.pluginId)
      search.value = { ...current, isOn }
      await loadRecipes()
      return
    }
    const answer = await api.turnOn(current.pluginId)
    if (!answer.ok) {
      problem.value = answer.error
      return
    }
    search.value = { ...current, isOn }
    await loadRecipes()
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

  open()
    .catch(report)
    .finally(() => {
      isLoading.value = false
    })

  return { search, isLoading, isSwitching, recipes, deleting, problem, setOn, remove }
}
