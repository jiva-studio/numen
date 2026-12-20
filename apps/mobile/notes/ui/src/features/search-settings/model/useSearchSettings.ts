import { computed, ref, shallowRef } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { SearchSettingsApi, SemanticSearch } from '@/entities/semantic-search'
import { formatError } from '@/shared/api/errors'
import { getIndexLines, type IndexState } from '../lib/indexState'
import { WORDS } from '../words'
import { useIndexState } from './useIndexState'

/**
 * The search settings screen: the plugin of semantic search and the state of the index are read when it opens;
 * the switch turns semantic search on or off, and a recipe is deleted and the list read again. A refusal is kept to
 * show, and the status lines say what is unavailable and how far indexing is.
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

  const isSearchOn = (): boolean => search.value?.isOn === true
  const readIndexState = async (): Promise<IndexState> => {
    const [recipes, progress, isScanning] = await Promise.all([
      api.listRecipes(),
      isSearchOn() ? api.readIndexProgress() : undefined,
      api.isScanning(),
    ])
    return { recipes, progress, isScanning }
  }
  const { index, loadIndexState } = useIndexState({
    read: readIndexState,
    timer,
    isSearchOn,
    report,
  })

  async function open(): Promise<void> {
    search.value = await api.read()
    await loadIndexState()
  }

  async function switchOn(current: SemanticSearch, isOn: boolean): Promise<void> {
    if (!isOn) {
      await api.turnOff(current.pluginId)
      search.value = { ...current, isOn }
      await loadIndexState()
      return
    }
    const answer = await api.turnOn(current.pluginId)
    if (!answer.ok) {
      problem.value = answer.error
      return
    }
    search.value = { ...current, isOn }
    await loadIndexState()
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
      await loadIndexState()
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

  const isBusy = computed(() => isLoading.value || isSwitching.value)
  const recipes = computed(() => index.value.recipes)
  const statusLines = computed(() => {
    const isUnavailable = !isLoading.value && !search.value && !problem.value
    return [
      ...(isUnavailable ? [WORDS.unavailable] : []),
      ...getIndexLines(index.value, isSearchOn()),
    ]
  })

  return { search, isBusy, recipes, deleting, problem, statusLines, setOn, remove }
}
