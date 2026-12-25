import { computed, onScopeDispose, shallowRef, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { Timer } from '@numen/mobile-ui'
import { asValue } from '@numen/result'
import type { FileApi, SearchScope, SourceHits, TextSearchMode } from '@/entities/file'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { FAILURE_WORDS } from '../words'

/** How long the typing pauses before the text is searched, in milliseconds. */
const PAUSE = 250

interface TextSearchDeps {
  readonly search: Pick<FileApi, 'findText' | 'findSources'>
  readonly scope?: Readonly<Ref<SearchScope>>
  readonly query: Readonly<Ref<string>>
  readonly timer: Timer
  readonly onFailure: (failure: ActionFailure) => void
}

interface SearchResponse {
  readonly query: string
  readonly scope: SearchScope
  readonly hits: SourceHits
  readonly isPending: boolean
}

function appendMatches(
  current: SourceHits,
  incoming: SourceHits,
  mode: TextSearchMode,
): SourceHits {
  const matches = new Map(current.files)
  for (const [path, excerpt] of incoming.files) {
    const isWordMatch = mode === 'words' && excerpt.length > 0
    if (isWordMatch || !matches.get(path)?.length) matches.set(path, excerpt)
  }
  const collections = new Map(current.collections.map((hit) => [getKey(hit), hit]))
  for (const hit of incoming.collections) {
    const key = getKey(hit)
    if (mode === 'words' || !collections.has(key)) collections.set(key, hit)
  }
  return { files: matches, collections: [...collections.values()] }
}

function getKey(hit: SourceHits['collections'][number]): string {
  return JSON.stringify([hit.pluginId, hit.collection, hit.groupId, hit.sourceId])
}

async function readHits(
  search: TextSearchDeps['search'],
  query: { words: string; scope: SearchScope },
  signal: AbortSignal,
  mode: TextSearchMode,
) {
  if (search.findSources) return search.findSources(query.words, signal, mode, query.scope)
  const result = await search.findText(query.words, signal, mode)
  return result.ok ? asValue({ files: result.value, collections: [] }) : result
}

/**
 * The matching file excerpts, asked of the core once the typing pauses, and again after the same pause when `askAgain`
 * says the vault changed. A query asked again keeps its shown hits until both of its answers are in, and then shows
 * only those; one that fails keeps them.
 */
export function useTextSearch({ search, query, scope, timer, onFailure }: TextSearchDeps) {
  const reportFailed = createFailureReporter(onFailure)
  const empty: SourceHits = { files: new Map(), collections: [] }
  const source = computed(() => scope?.value ?? 'all')
  const wordsTyped = computed(() => query.value.trim())
  const found = shallowRef<SearchResponse>({
    query: '',
    scope: source.value,
    hits: empty,
    isPending: false,
  })
  let waiting: number | null = null
  let asking: AbortController | null = null

  const stop = (): void => {
    if (waiting !== null) timer.stop(waiting)
    waiting = null
    asking?.abort()
    asking = null
  }

  const ask = async (words: string, isAgain: boolean): Promise<void> => {
    const controller = new AbortController()
    asking = controller
    let hits = empty
    let hasFailed = false
    const publish = async (mode: TextSearchMode): Promise<void> => {
      const answer = await readHits(search, { words, scope: source.value }, controller.signal, mode)
      if (controller.signal.aborted) return
      if (!answer.ok) {
        hasFailed = true
        reportFailed(FAILURE_WORDS.searchFailed, answer.error)
        return
      }
      hits = appendMatches(hits, answer.value, mode)
      if (!isAgain) found.value = { ...found.value, hits }
    }
    try {
      await Promise.all([publish('words'), publish('meaning')])
    } finally {
      if (!controller.signal.aborted) {
        asking = null
        const isReplaced = isAgain && !hasFailed
        found.value = {
          ...found.value,
          hits: isReplaced ? hits : found.value.hits,
          isPending: false,
        }
      }
    }
  }

  const askAfterPause = (words: string, isAgain: boolean): void => {
    waiting = timer.start(() => {
      waiting = null
      runInBackground(ask(words, isAgain), reportFailure)
    }, PAUSE)
  }

  watch([wordsTyped, source], ([words, selected]) => {
    stop()
    found.value = { query: words, scope: selected, hits: empty, isPending: words !== '' }
    if (words) askAfterPause(words, false)
  })
  const askAgain = (): void => {
    const words = wordsTyped.value
    if (!words) return
    stop()
    askAfterPause(words, found.value.query === words && !found.value.isPending)
  }
  onScopeDispose(stop)

  const { excerpts, collections, isPending } = useVisibleHits(found, wordsTyped, source, empty)
  return { excerpts, collections, isPending, askAgain }
}

function useVisibleHits(
  found: Readonly<Ref<SearchResponse>>,
  wordsTyped: Readonly<Ref<string>>,
  source: Readonly<Ref<SearchScope>>,
  empty: SourceHits,
) {
  const hits = computed(() =>
    found.value.query === wordsTyped.value && found.value.scope === source.value
      ? found.value.hits
      : empty,
  )
  const isPending = computed(
    () =>
      wordsTyped.value !== '' &&
      (found.value.query !== wordsTyped.value ||
        found.value.scope !== source.value ||
        found.value.isPending),
  )
  const excerpts = computed(() => hits.value.files)
  const collections = computed(() => hits.value.collections)
  return { excerpts, collections, isPending }
}
