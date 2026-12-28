import { computed, ref } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import { asFailure, asValue, type Result } from '@numen/result'
import {
  createSearchState,
  readSearch,
  type SearchSettingsApi,
  type SearchState,
  type SemanticSearch,
} from '@/entities/semantic-search'
import { formatCallClause, formatError } from '@/shared/api/errors'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { getIndexLines } from '../lib/indexState'
import { useIndexState } from './useIndexState'

function createSearchActions(api: SearchSettingsApi) {
  async function run(
    call: () => Promise<Result<undefined, string>>,
  ): Promise<Result<undefined, string>> {
    try {
      return await call()
    } catch (error) {
      return asFailure(formatCallClause(error))
    }
  }
  return {
    switchSearch: ({ pluginId }: SemanticSearch, isOn: boolean) =>
      run(async () => {
        if (isOn) return api.turnOn(pluginId)
        await api.turnOff(pluginId)
        return asValue(undefined)
      }),
    deleteRecipe: (recipe: string) => run(() => api.deleteRecipe(recipe)),
  }
}

/**
 * The search settings screen: the plugin of semantic search and the state of the index are the last ones known in
 * `state` and are read again when it opens;
 * the switch turns semantic search on or off, and a recipe is deleted and the list read again. Why
 * neither was done is reported to `onFailure`. `problem` is why the state could not be read, and the status lines say what
 * is unavailable and how far indexing is.
 */
export function useSearchSettings(
  api: SearchSettingsApi,
  timer: Timer,
  state: SearchState = createSearchState(),
  onFailure: (failure: ActionFailure) => void = () => undefined,
) {
  const { index } = state
  const search = computed(() => state.search.current.value ?? undefined)
  const isLoading = ref(state.search.current.value === undefined)
  const isSwitching = ref(false)
  const deleting = ref('')
  const problem = ref('')
  const reportFailed = createFailureReporter(onFailure)

  const { switchSearch, deleteRecipe } = createSearchActions(api)

  const report = (error: unknown): void => {
    problem.value = formatError(error)
  }

  const isSearchOn = (): boolean => search.value?.isOn === true
  const { loadIndexState } = useIndexState({ index, api, timer, isSearchOn, report })

  async function open(): Promise<void> {
    await readSearch(state, api)
    await loadIndexState()
  }

  /** Reads the index again after an action; a failure of the read is `problem`, not a failure of the action. */
  const reloadIndexState = (): Promise<void> => {
    problem.value = ''
    return loadIndexState().catch(report)
  }

  async function setOn(isOn: boolean): Promise<void> {
    const current = search.value
    if (current === undefined || isSwitching.value) return
    isSwitching.value = true
    try {
      const switched = await switchSearch(current, isOn)
      if (!switched.ok) {
        reportFailed(isOn ? t('semanticSearch.notTurnedOn') : t('semanticSearch.notTurnedOff'), switched.error)
        return
      }
      state.search.set({ ...current, isOn })
      await reloadIndexState()
    } finally {
      isSwitching.value = false
    }
  }

  async function remove(recipe: string): Promise<void> {
    if (deleting.value !== '') return
    deleting.value = recipe
    try {
      const answer = await deleteRecipe(recipe)
      if (!answer.ok) reportFailed(t('semanticSearch.notDeleted'), answer.error)
      await reloadIndexState()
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
      ...(isUnavailable ? [t('semanticSearch.unavailable')] : []),
      ...getIndexLines(index.value, isSearchOn()),
    ]
  })

  return { search, isBusy, recipes, deleting, problem, statusLines, setOn, remove }
}
