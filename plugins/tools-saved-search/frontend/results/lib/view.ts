/**
 * What the tab draws for an answer of the service: the state of the run with its details and the
 * warnings of the run, the results with their places, the sources the results come from,
 * the words for no result; and the results a filter text and the hidden sources leave, and why none is
 * left.
 */
import { getErrorText, getProblemText, t, type ProblemText } from '../../lib/t'
import { formatPlace, type PlaceFields } from './place'
import { formatTime } from './time'

/** The fields of a result that the tab draws. */
interface ResultFields {
  readonly path: string
  readonly title: string
  readonly kind: string
  readonly place?: PlaceFields
  readonly text?: string
  readonly isWholeFile?: boolean
}

/** The fields of an answer of GetResults that the tab draws. */
export interface ResultsFields {
  readonly title: string
  readonly query: string
  readonly computedAt: string
  readonly failedAt: string
  readonly failure: string
  readonly isStale: boolean
  readonly isRunning: boolean
  readonly results: readonly ResultFields[]
  readonly warnings: readonly ProblemText[]
  readonly errors: readonly (ProblemText & {
    readonly line: number
    readonly column: number
    readonly endLine?: number
    readonly endColumn?: number
  })[]
}

/**
 * One result as the tab draws it: index is its place in the answer, source the path of its file, path
 * '' when the title is the file name. A whole file has no place and no text and shows its kind.
 */
export interface ResultItemView {
  readonly index: number
  readonly source: string
  readonly title: string
  readonly path: string
  readonly place: string
  readonly text: string
  readonly kind: string
  readonly isWholeFile: boolean
}

/** A file the results come from, with the title of its first result. */
export interface SourceView {
  readonly path: string
  readonly title: string
}

/** The state of the run: fresh results, a run in progress, results that will update, a failed last run. */
type RunState = 'fresh' | 'running' | 'stale' | 'warned' | 'failed'

/**
 * A fact of the run in the tooltip of the dot: its label and its value; at is the time the value
 * gives, '' for a value that is not a time.
 */
export interface StatusFact {
  readonly label: string
  readonly value: string
  readonly at: string
}

/**
 * The state of the run and its name, the facts of the run, the error of the last run and the warnings,
 * and the locale the times are written in.
 */
export interface StatusView {
  readonly state: RunState
  readonly label: string
  readonly facts: readonly StatusFact[]
  readonly errors: readonly string[]
  readonly warnings: readonly string[]
  readonly locale: string
}

/** The tab of a saved search as it is drawn. */
export interface ResultsView {
  readonly title: string
  readonly query: string
  readonly status: StatusView
  readonly items: readonly ResultItemView[]
  readonly sources: readonly SourceView[]
  readonly emptyText: string
}

type Problem = ResultsFields['errors'][number]

/**
 * Whether the problem has a place in the query; a run error, such as a service that did not answer,
 * has none.
 */
export function isInQuery(problem: Problem): boolean {
  return problem.line > 0
}

/** Why the last run failed: its errors with no place in the query, else the failure the service names. */
export function getFailureText(response: Pick<ResultsFields, 'errors' | 'failure'>): string {
  const errors = response.errors.filter((one) => !isInQuery(one))
  if (errors.length > 0) return errors.map(getProblemText).join('; ')
  return getErrorText({ message: response.failure })
}

function getFileName(path: string): string {
  return path.slice(path.lastIndexOf('/') + 1)
}

function getFileStem(path: string): string {
  const name = getFileName(path)
  const dot = name.lastIndexOf('.')
  return dot > 0 ? name.slice(0, dot) : name
}

function isLastRunFailed(response: ResultsFields): boolean {
  if (response.failedAt === '') return false
  if (response.computedAt === '') return true
  return Date.parse(response.failedAt) >= Date.parse(response.computedAt)
}

function getRunState(response: ResultsFields): RunState {
  if (response.isRunning) return 'running'
  if (isLastRunFailed(response)) return 'failed'
  if (response.computedAt === '') return 'running'
  if (response.isStale) return 'stale'
  if (response.warnings.length > 0) return 'warned'
  return 'fresh'
}

function getLabel(state: RunState, response: ResultsFields): string {
  if (state === 'running')
    return t(response.computedAt === '' ? 'state.computing' : 'state.updating')
  if (state === 'failed') return t('state.failed')
  if (state === 'stale') return t('state.stale')
  if (state === 'warned') return t('state.withWarnings')
  return t('state.upToDate')
}

function getFacts(response: ResultsFields, locale: string): StatusFact[] {
  const facts: StatusFact[] = []
  if (response.computedAt !== '') {
    facts.push({
      label: t('status.computed'),
      value: formatTime(response.computedAt, locale),
      at: response.computedAt,
    })
    facts.push({ label: t('status.results'), value: String(response.results.length), at: '' })
  }
  if (isLastRunFailed(response))
    facts.push({
      label: t('status.failedAt'),
      value: formatTime(response.failedAt, locale),
      at: response.failedAt,
    })
  return facts
}

function getStatus(response: ResultsFields, locale: string): StatusView {
  const state = getRunState(response)
  return {
    state,
    label: getLabel(state, response),
    facts: getFacts(response, locale),
    errors: isLastRunFailed(response) && response.failure !== '' ? [getFailureText(response)] : [],
    warnings: response.warnings.map(getProblemText),
    locale,
  }
}

function getItem(result: ResultFields, index: number): ResultItemView {
  const isWholeFile = result.isWholeFile === true
  return {
    index,
    source: result.path,
    title: result.title,
    path: !isWholeFile && result.title === getFileStem(result.path) ? '' : result.path,
    place: isWholeFile ? '' : formatPlace(result.place),
    text: isWholeFile ? '' : (result.text ?? ''),
    kind: result.kind,
    isWholeFile,
  }
}

function getSources(results: readonly ResultFields[]): SourceView[] {
  const sources = new Map<string, SourceView>()
  for (const result of results) {
    if (!sources.has(result.path))
      sources.set(result.path, { path: result.path, title: result.title })
  }
  return [...sources.values()]
}

/** Computes what the tab draws for the answer, with the locale of the person. */
export function getResultsView(response: ResultsFields, locale: string): ResultsView {
  const isEmpty = response.computedAt !== '' && response.results.length === 0
  return {
    title: response.title,
    query: response.query,
    status: getStatus(response, locale),
    items: response.results.map((result, index) => getItem(result, index)),
    sources: getSources(response.results),
    emptyText: isEmpty ? t('results.noMatch') : '',
  }
}

function isMatch(item: ResultItemView, needle: string): boolean {
  return [item.text, item.title, item.place, getFileName(item.source)].some((field) =>
    field.toLocaleLowerCase().includes(needle),
  )
}

/**
 * The items whose source is not hidden and whose text, title, place or file name holds the filter text,
 * without regard to case; every item of a shown source for an empty filter.
 */
export function filterItems(
  items: readonly ResultItemView[],
  filter: string,
  hidden: ReadonlySet<string>,
): ResultItemView[] {
  const needle = filter.trim().toLocaleLowerCase()
  return items.filter(
    (item) => !hidden.has(item.source) && (needle === '' || isMatch(item, needle)),
  )
}

/** What empties the list of results: every source hidden, or a filter text that no result holds. */
export type EmptyReason = 'sources' | 'filter'

/** Why the filter leaves no result, in words, and the action that brings the results back. */
export interface FilterEmptyView {
  readonly reason: EmptyReason
  readonly text: string
  readonly actionText: string
}

/** Why the shown sources and the filter text leave no result of the sources. */
export function getFilterEmpty(
  sources: readonly SourceView[],
  hidden: ReadonlySet<string>,
  filter: string,
): FilterEmptyView {
  if (sources.every((source) => hidden.has(source.path)))
    return {
      reason: 'sources',
      text: t('results.allSourcesHidden'),
      actionText: t('sources.showAll'),
    }
  return {
    reason: 'filter',
    text: t('results.noFilterMatch', { filter: filter.trim() }),
    actionText: t('filter.clear'),
  }
}
