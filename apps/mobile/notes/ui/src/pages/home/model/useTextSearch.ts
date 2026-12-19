import { computed, onScopeDispose, shallowRef, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { Timer } from '@numen/mobile-ui'
import type { FileApi, TextSearchHits, TextSearchMode } from '@/entities/file'

/** How long the typing pauses before the text is searched, in milliseconds. */
const PAUSE = 250

interface TextSearchDeps {
  readonly search: Pick<FileApi, 'findText'>
  readonly query: Readonly<Ref<string>>
  readonly timer: Timer
  readonly onError: (text: string) => void
}

/** A nonempty excerpt of the words search replaces one of the meaning search, which marks no matched words. */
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

/** The matching file excerpts, asked of the core once the typing pauses. */
export function useTextSearch({ search, query, timer, onError }: TextSearchDeps) {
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

  const ask = async (words: string): Promise<void> => {
    const controller = new AbortController()
    asking = controller
    try {
      await Promise.all([
        publish(words, controller.signal, 'words'),
        publish(words, controller.signal, 'meaning'),
      ])
    } finally {
      if (!controller.signal.aborted) {
        asking = null
        found.value = { ...found.value, isPending: false }
      }
    }
  }

  const publish = async (
    query: string,
    signal: AbortSignal,
    mode: TextSearchMode,
  ): Promise<void> => {
    const answer = await search.findText(query, signal, mode)
    if (signal.aborted) return
    if (answer.ok)
      found.value = { ...found.value, hits: appendMatches(found.value.hits, answer.value, mode) }
    else onError(answer.error)
  }

  watch(wordsTyped, (words) => {
    stop()
    found.value = { query: words, hits: empty, isPending: words !== '' }
    if (!words) return
    waiting = timer.start(() => {
      waiting = null
      runInBackground(ask(words), reportFailure)
    }, PAUSE)
  })
  onScopeDispose(stop)

  const excerpts = computed(() =>
    found.value.query === wordsTyped.value ? found.value.hits : empty,
  )
  const isPending = computed(
    () =>
      wordsTyped.value !== '' && (found.value.query !== wordsTyped.value || found.value.isPending),
  )
  return { excerpts, isPending }
}
