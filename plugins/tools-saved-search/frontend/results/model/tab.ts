/**
 * One saved search tab: it follows the watch of the note, reads the cached results on each change of
 * it, filters them by a text and by their sources, opens a result at its range, tells of a failed run
 * in a notice and saves the query of the note. It never asks for a run.
 */
import { computed, readonly, ref, shallowRef, type Ref } from 'vue'
import type { TextRange } from '@numen/plugin-sdk'
import { WORDS as words } from '../../words'
import type { SavedSearchService } from '../api/service'
import type { GetResultsResponse, Problem, SearchFunction } from '../api/types'
import {
  filterItems,
  isInQuery,
  getResultsView,
  type ResultItemView,
  type ResultsView,
} from '../lib/view'

/** What the window gives the saved search tabs. */
export interface SavedSearchTabDeps {
  readonly service: SavedSearchService
  readonly openAt: (path: string, ranges: readonly TextRange[]) => void
  readonly notify: (text: string) => void
  readonly locale: string
  readonly getNow: () => number
}

/** The query the person saves. */
export interface SearchChange {
  readonly query: string
}

/**
 * What SavedSearchTab draws and the actions it calls. view is null until the first GetResults answers;
 * items are the results the filter and the hidden sources leave; failure is '' when nothing failed;
 * queryProblems are those the editor underlines, at their line and column in the query: those of the
 * last save when it had any, else those of the saved query that have a place in it; functions is the
 * catalog of the search language, read when the editor first opens; getNow gives the time of the
 * wall clock in milliseconds, which the times of the run are written from.
 */
export interface SavedSearchTabState {
  readonly path: Readonly<Ref<string>>
  readonly view: Readonly<Ref<ResultsView | null>>
  readonly items: Readonly<Ref<readonly ResultItemView[]>>
  readonly filter: Readonly<Ref<string>>
  readonly hiddenSources: Readonly<Ref<ReadonlySet<string>>>
  readonly failure: Readonly<Ref<string>>
  readonly isEditing: Readonly<Ref<boolean>>
  readonly queryProblems: Readonly<Ref<readonly Problem[]>>
  readonly functions: Readonly<Ref<readonly SearchFunction[]>>
  readonly getNow: () => number
  readonly actions: {
    openResult(index: number): void
    saveSearch(change: SearchChange): Promise<void>
    setEditing(isEditing: boolean): void
    setFilter(filter: string): void
    setSourceShown(path: string, isShown: boolean): void
    showAllSources(): void
  }
}

/** One tab and what starts and ends its following. */
export interface SavedSearchTab {
  readonly state: SavedSearchTabState
  /** Starts following the note, unless a watch of it runs. */
  follow(): void
  /** Ends the watch and every call, for good. */
  dispose(): void
}

const getMessage = (error: unknown): string =>
  error instanceof Error ? error.message : String(error)

const getFailureKey = (answer: GetResultsResponse): string =>
  answer.failedAt === '' ? '' : `${answer.failedAt}\n${answer.failure}`

const getNotice = (answer: GetResultsResponse): string => `${answer.title}: ${answer.failure}`

/** The text that narrows the results and the sources the person hid. */
function createResultsFilter(view: Readonly<Ref<ResultsView | null>>) {
  const items = computed(() =>
    filterItems(view.value?.items ?? [], filter.value, hiddenSources.value),
  )

  return {
    filter,
    hiddenSources,
    items,
    setFilter: (next: string): void => {
      filter.value = next
    },
    setSourceShown: (source: string, isShown: boolean): void => {
      const next = new Set(hiddenSources.value)
      if (isShown) next.delete(source)
      else next.add(source)
      hiddenSources.value = next
    },
    showAllSources: (): void => {
      hiddenSources.value = new Set()
    },
  }
}

/** The catalog of the search language, read once when the editor first opens, and again after a read that failed. */
function createFunctionCatalog(
  service: SavedSearchService,
  life: AbortController,
  failure: Ref<string>,
) {
  let functionsRead: Promise<void> | null = null
  let catalogFailure: string | null = null

  const read = (): void => {
    functionsRead ??= service.listSearchFunctions({}, life.signal).then(
      (answer) => {
        functions.value = answer.functions
        if (catalogFailure !== null && failure.value === catalogFailure) failure.value = ''
        catalogFailure = null
      },
      (error: unknown) => {
        functionsRead = null
        if (life.signal.aborted) return
        catalogFailure = getMessage(error)
        failure.value = catalogFailure
      },
    )
  }

  return { functions, read }
}

interface ResultsFeedOptions {
  readonly service: SavedSearchService
  readonly path: string
  readonly life: AbortController
  readonly onAnswer: (answer: GetResultsResponse) => void
  readonly onFailure: (message: string) => void
}

/** The results of the note, read on each change of its watch: the last read wins, and a read of an older change is dropped. */
function createResultsFeed(options: ResultsFeedOptions) {
  const { service, path, life, onAnswer, onFailure } = options
  let watching: AbortController | null = null
  let reading: AbortController | null = null

  const feed = createResultsFeed({
    service,
    path: notePath,
    life,
    onAnswer: show,
    onFailure: (message) => {
      failure.value = message
    },
  })

  const openResult = (index: number): void => {
    const result = response.value?.results[index]
    if (!result) return
    const start = result.isWholeFile ? 0 : result.start
    const end = result.isWholeFile ? 0 : result.start + result.length
    deps.openAt(result.path, [{ start, end }])
  }

  const saveSearch = async (change: SearchChange): Promise<void> => {
    const session = editorSession
    try {
      const answer = await service.updateSearch({ path: path.value, ...change }, life.signal)
      if (session === editorSession) saveProblems.value = answer.errors
      if (answer.errors.length === 0) {
        isAnswerObsolete.value = true
        await feed.read()
      }
    } catch (error) {
      if (!life.signal.aborted) failure.value = getMessage(error)
    }
  }

  const setEditing = (next: boolean): void => {
    isEditing.value = next
    editorSession++
    if (next) catalog.read()
    else saveProblems.value = []
  }

  const dispose = (): void => {
    life.abort()
    feed.stop()
  }

  return {
    state: {
      path: readonly(path),
      view: readonly(view),
      items: results.items,
      filter: readonly(results.filter),
      hiddenSources: readonly(results.hiddenSources),
      failure: readonly(failure),
      isEditing: readonly(isEditing),
      queryProblems,
      functions: readonly(catalog.functions),
      getNow: deps.getNow,
      actions: {
        openResult,
        saveSearch,
        setEditing,
        setFilter: results.setFilter,
        setSourceShown: results.setSourceShown,
        showAllSources: results.showAllSources,
      },
    },
    follow: feed.follow,
    dispose,
  }
}
