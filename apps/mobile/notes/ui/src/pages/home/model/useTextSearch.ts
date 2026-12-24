import { computed, onScopeDispose, shallowRef, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { Timer } from '@numen/mobile-ui'
import type { FileApi, TextSearchHits, TextSearchMode } from '@/entities/file'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { FAILURE_WORDS } from '../words'

/** How long the typing pauses before the text is searched, in milliseconds. */
const PAUSE = 250

interface TextSearchDeps {
  readonly search: Pick<FileApi, 'findText'>
  readonly query: Readonly<Ref<string>>
  readonly timer: Timer
  readonly onFailure: (failure: ActionFailure) => void
}

function appendMatches(
  current: TextSearchHits,
  incoming: TextSearchHits,
  mode: TextSearchMode,
): TextSearchHits {
  const matches = new Map(current)
  for (const [path, excerpt] of incoming) {
    const isWordMatch = mode === 'words' && excerpt.length > 0
    if (isWordMatch || !matches.get(path)?.length) matches.set(path, excerpt)
  }
  return matches
}

/**
 * The matching file excerpts, asked of the core once the typing pauses, and again after the same pause when `askAgain`
 * says the vault changed. A query asked again keeps its shown hits until both of its answers are in, and then shows
 * only those; one that fails keeps them.
 */
export function useTextSearch({ search, query, timer, onFailure }: TextSearchDeps) {
  const reportFailed = createFailureReporter(onFailure)
  const empty: TextSearchHits = new Map()
  const wordsTyped = computed(() => query.value.trim())
  const found = shallowRef<{
    readonly query: string
    readonly hits: TextSearchHits
    readonly isPending: boolean
  }>({
    query: '',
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
      const answer = await search.findText(words, controller.signal, mode)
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

  watch(wordsTyped, (words) => {
    stop()
    found.value = { query: words, hits: empty, isPending: words !== '' }
    if (words) askAfterPause(words, false)
  })
  const askAgain = (): void => {
    const words = wordsTyped.value
    if (!words) return
    stop()
    askAfterPause(words, found.value.query === words && !found.value.isPending)
  }
  onScopeDispose(stop)

  const excerpts = computed(() =>
    found.value.query === wordsTyped.value ? found.value.hits : empty,
  )
  const isPending = computed(
    () =>
      wordsTyped.value !== '' && (found.value.query !== wordsTyped.value || found.value.isPending),
  )
  return { excerpts, isPending, askAgain }
}
