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
  const filter = ref('')
  const hiddenSources = shallowRef<ReadonlySet<string>>(new Set())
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
  const functions = shallowRef<readonly SearchFunction[]>([])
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

  const read = (): Promise<void> => {
    reading?.abort()
    const call = new AbortController()
    reading = call
    return service.getResults({ path }, call.signal).then(
      (answer) => {
        if (!call.signal.aborted) onAnswer(answer)
      },
      (error: unknown) => {
        if (!call.signal.aborted) onFailure(getMessage(error))
      },
    )
  }

  const watch = async (call: AbortController): Promise<void> => {
    try {
      for await (const _change of service.watchResults({ path }, call.signal)) {
        read().catch(() => undefined)
      }
    } catch (error) {
      if (!call.signal.aborted) onFailure(getMessage(error))
    } finally {
      if (watching === call) watching = null
    }
  }

  return {
    read,
    follow: (): void => {
      if (watching || life.signal.aborted) return
      const call = new AbortController()
      watching = call
      watch(call).catch(() => undefined)
    },
    stop: (): void => {
      watching?.abort()
      reading?.abort()
    },
  }
}

/** Tells the person of a run that failed, once for each failure: the first answer only sets what is already known. */
function createFailureTeller(notify: (text: string) => void): (answer: GetResultsResponse) => void {
  let shownFailure: string | null = null
  return (answer) => {
    const key = getFailureKey(answer)
    if (shownFailure !== null && key !== '' && key !== shownFailure) notify(getNotice(answer))
    shownFailure = key
  }
}

/** Opens a result at its range: a whole file at its start. */
function openResultAt(
  openAt: SavedSearchTabDeps['openAt'],
  result: GetResultsResponse['results'][number],
): void {
  const start = result.isWholeFile ? 0 : result.start
  const end = result.isWholeFile ? 0 : result.start + result.length
  openAt(result.path, [{ start, end }])
}

/** The problems the editor underlines: those of the last save, else those of the saved query unless the answer is obsolete. */
function getQueryProblems(
  saved: readonly Problem[],
  isObsolete: boolean,
  response: GetResultsResponse | null,
): readonly Problem[] {
  if (saved.length > 0) return saved
  if (isObsolete) return []
  return (response?.errors ?? []).filter(isInQuery)
}

/** Whether the query is being edited, and the problems of the last save, which end with the editing and with a newer one. */
function createEditing(readCatalog: () => void) {
  const isEditing = ref(false)
  const saveProblems = shallowRef<readonly Problem[]>([])
  let session = 0
  return {
    isEditing,
    saveProblems,
    setEditing: (next: boolean): void => {
      isEditing.value = next
      session++
      if (next) readCatalog()
      else saveProblems.value = []
    },
    /** Starts a save; the problems it ends with are kept only if the editing did not change meanwhile. */
    beginSave: (): ((problems: readonly Problem[]) => void) => {
      const mine = session
      return (problems) => {
        if (mine === session) saveProblems.value = problems
      }
    },
  }
}

/** The tab reads GetResults on each change of the watch, the last change winning, and runs no search. */
export function createSavedSearchTab(notePath: string, deps: SavedSearchTabDeps): SavedSearchTab {
  const { service } = deps
  const path = ref(notePath)
  const response = shallowRef<GetResultsResponse | null>(null)
  const view = shallowRef<ResultsView | null>(null)
  const failure = ref('')
  const isAnswerObsolete = ref(false)
  const life = new AbortController()
  const tellFailure = createFailureTeller(deps.notify)
  const results = createResultsFilter(view)
  const catalog = createFunctionCatalog(service, life, failure)
  const editing = createEditing(catalog.read)
  const { isEditing, saveProblems } = editing

  const queryProblems = computed(() =>
    getQueryProblems(saveProblems.value, isAnswerObsolete.value, response.value),
  )

  const show = (answer: GetResultsResponse): void => {
    tellFailure(answer)
    response.value = answer
    isAnswerObsolete.value = false
    view.value = getResultsView(answer, words, deps.locale)
    failure.value = ''
  }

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
    if (result) openResultAt(deps.openAt, result)
  }

  const saveSearch = async (change: SearchChange): Promise<void> => {
    const keepProblems = editing.beginSave()
    try {
      const answer = await service.updateSearch({ path: path.value, ...change }, life.signal)
      keepProblems(answer.errors)
      if (answer.errors.length === 0) {
        isAnswerObsolete.value = true
        await feed.read()
      }
    } catch (error) {
      if (!life.signal.aborted) failure.value = getMessage(error)
    }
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
        setEditing: editing.setEditing,
        setFilter: results.setFilter,
        setSourceShown: results.setSourceShown,
        showAllSources: results.showAllSources,
      },
    },
    follow: feed.follow,
    dispose,
  }
}
