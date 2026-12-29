import { computed, onScopeDispose, shallowRef, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { Timer } from '@numen/mobile-ui'
import { asValue } from '@numen/result'
import type { FileApi, SearchScope, SourceHits, TextSearchMode } from '@/entities/file'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { createAnswerCache, hasHits } from '../lib/searchAnswers'

/** How long the typing pauses before the text is searched, in milliseconds. */
const PAUSE = 250

const NO_HITS: SourceHits = { files: new Map(), collections: [] }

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

/** Reads the hits by the words and by the meaning at once, and tells of all found so far after each answer, and of a failure. */
async function readBothModes(
  search: TextSearchDeps['search'],
  query: { words: string; scope: SearchScope },
  signal: AbortSignal,
  tell: { readonly hits: (hits: SourceHits) => void; readonly failure: (reason: string) => void },
): Promise<{ hits: SourceHits; hasFailed: boolean }> {
  let hits = NO_HITS
  let hasFailed = false
  const read = async (mode: TextSearchMode): Promise<void> => {
    const answer = await readHits(search, query, signal, mode)
    if (signal.aborted) return
    if (!answer.ok) {
      hasFailed = true
      tell.failure(answer.error)
      return
    }
    hits = appendMatches(hits, answer.value, mode)
    tell.hits(hits)
  }
  await Promise.all([read('words'), read('meaning')])
  return { hits, hasFailed }
}

/**
 * The matching file excerpts, asked of the core once the typing pauses, and again after the same pause when `askAgain`
 * says the vault changed. A query asked again keeps its shown hits until both of its answers are in, and then shows
 * only those; one that fails keeps them. The answers are kept until the field is empty: a scope shown before is shown
 * again without asking, and another scope of the same query shows what is known of it and is asked at once.
 */
export function useTextSearch({ search, query, scope, timer, onFailure }: TextSearchDeps) {
  const reportFailed = createFailureReporter(onFailure)
  const source = computed(() => scope?.value ?? 'all')
  const wordsTyped = computed(() => query.value.trim())
  const found = shallowRef<SearchResponse>({
    query: '',
    scope: source.value,
    hits: NO_HITS,
    isPending: false,
  })
  const cache = createAnswerCache()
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
    const scopeAsked = source.value
    const publish = (hits: SourceHits): void => {
      if (isAgain) return
      found.value = { ...found.value, hits }
      cache.set(words, scopeAsked, { hits, isDone: false })
    }
    try {
      const query = { words, scope: scopeAsked }
      const { hits, hasFailed } = await readBothModes(search, query, controller.signal, {
        hits: publish,
        failure: (reason) => reportFailed(t('home.searchFailed'), reason),
      })
      if (controller.signal.aborted) return
      if (isAgain && !hasFailed) found.value = { ...found.value, hits }
      cache.set(words, scopeAsked, { hits: found.value.hits, isDone: !hasFailed })
    } finally {
      if (!controller.signal.aborted) {
        asking = null
        found.value = { ...found.value, isPending: false }
      }
    }
  }

  const askAfterPause = (words: string, isAgain: boolean): void => {
    waiting = timer.start(() => {
      waiting = null
      runInBackground(ask(words, isAgain), reportFailure)
    }, PAUSE)
  }

  const showScope = (words: string, selected: SearchScope): void => {
    const own = cache.get(words, selected)
    const start = own ?? cache.getAll(words)
    const hits = start?.hits ?? NO_HITS
    const isDone = own?.isDone === true
    const isPending = !isDone && !(start?.isDone === true && hasHits(hits, selected))
    found.value = { query: words, scope: selected, hits, isPending }
    if (!isDone) runInBackground(ask(words, hasHits(hits, selected)), reportFailure)
  }

  watch([wordsTyped, source], ([words, selected], [previous]) => {
    stop()
    if (words === '') cache.clear()
    if (words !== '' && (words === previous || cache.get(words, selected)?.isDone)) {
      showScope(words, selected)
      return
    }
    found.value = { query: words, scope: selected, hits: NO_HITS, isPending: words !== '' }
    if (words) askAfterPause(words, false)
  })
  const askAgain = (): void => {
    const words = wordsTyped.value
    if (!words) return
    cache.expire()
    stop()
    askAfterPause(words, found.value.query === words && !found.value.isPending)
  }
  onScopeDispose(stop)

  const { excerpts, collections, isPending } = useVisibleHits(found, wordsTyped, source)
  return { excerpts, collections, isPending, askAgain }
}

function useVisibleHits(
  found: Readonly<Ref<SearchResponse>>,
  wordsTyped: Readonly<Ref<string>>,
  source: Readonly<Ref<SearchScope>>,
) {
  const hits = computed(() =>
    found.value.query === wordsTyped.value && found.value.scope === source.value
      ? found.value.hits
      : NO_HITS,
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
