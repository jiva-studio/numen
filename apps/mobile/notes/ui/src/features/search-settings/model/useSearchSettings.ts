import { computed, ref } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import {
  createSearchState,
  readSearch,
  type SearchSettingsApi,
  type SearchState,
  type SemanticSearch,
} from '@/entities/semantic-search'
import { formatError } from '@/shared/api/errors'
import { getIndexLines } from '../lib/indexState'
import { WORDS } from '../words'
import { useIndexState } from './useIndexState'

/**
 * The search settings screen: the plugin of semantic search and the state of the index are the last ones known in
 * `state` and are read again when it opens;
 * the switch turns semantic search on or off, and a recipe is deleted and the list read again. A refusal is kept to
 * show, and the status lines say what is unavailable and how far indexing is.
 */
export function useSearchSettings(
  api: SearchSettingsApi,
  timer: Timer,
  state: SearchState = createSearchState(),
) {
  const { index } = state
  const search = computed(() => state.search.current.value ?? undefined)
  const isLoading = ref(state.search.current.value === undefined)
  const isSwitching = ref(false)
  const deleting = ref('')
  const problem = ref('')

  const report = (error: unknown): void => {
    problem.value = formatError(error)
  }

  const isSearchOn = (): boolean => search.value?.isOn === true
  const { loadIndexState } = useIndexState({ index, api, timer, isSearchOn, report })

  async function open(): Promise<void> {
    await readSearch(state, api)
    await loadIndexState()
  }

  async function switchOn(current: SemanticSearch, isOn: boolean): Promise<void> {
    if (!isOn) {
      await api.turnOff(current.pluginId)
      state.search.set({ ...current, isOn })
      await loadIndexState()
      return
    }
    const answer = await api.turnOn(current.pluginId)
    if (!answer.ok) {
      problem.value = answer.error
      return
    }
    state.search.set({ ...current, isOn })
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
  const recipes = computed(() => index.value?.recipes ?? [])
  const statusLines = computed(() => {
    const isUnavailable = !isLoading.value && !search.value && !problem.value
    return [
      ...(isUnavailable ? [WORDS.unavailable] : []),
      ...getIndexLines(index.value, isSearchOn()),
    ]
  })

  return { search, isBusy, recipes, deleting, problem, statusLines, setOn, remove }
}
