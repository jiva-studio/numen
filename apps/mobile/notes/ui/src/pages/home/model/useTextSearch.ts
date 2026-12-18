import { computed, onScopeDispose, shallowRef, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { Timer } from '@numen/mobile-ui'
import type { FileApi, TextSearchMode } from '@/entities/file'

/** How long the typing pauses before the text is searched, in milliseconds. */
const PAUSE = 200

interface TextSearchDeps {
  readonly search: Pick<FileApi, 'findText'>
  readonly query: Readonly<Ref<string>>
  readonly timer: Timer
  readonly onError: (text: string) => void
}

function mergeMatches(
  words: ReadonlyMap<string, string>,
  meaning: ReadonlyMap<string, string>,
): ReadonlyMap<string, string> {
  const matches = new Map(words)
  for (const [path, excerpt] of meaning) {
    if (!matches.has(path)) matches.set(path, excerpt)
  }
  return matches
}

/** The matching file excerpts, asked of the core once the typing pauses. */
export function useTextSearch({ search, query, timer, onError }: TextSearchDeps) {
  const empty = new Map<string, string>()
  const found = shallowRef<{
    readonly query: string
    readonly words: ReadonlyMap<string, string>
    readonly meaning: ReadonlyMap<string, string>
  }>({
    query: '',
    words: empty,
    meaning: empty,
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
    found.value = { query: words, words: empty, meaning: empty }
    await Promise.all([
      publish(words, controller.signal, 'words'),
      publish(words, controller.signal, 'meaning'),
    ])
    if (controller.signal.aborted) return
    asking = null
  }

  const publish = async (
    query: string,
    signal: AbortSignal,
    mode: TextSearchMode,
  ): Promise<void> => {
    const answer = await search.findText(query, signal, mode)
    if (signal.aborted) return
    if (answer.ok) found.value = { ...found.value, [mode]: answer.value }
    else onError(answer.error)
  }

  watch(query, (typed) => {
    stop()
    const words = typed.trim()
    if (!words) return
    waiting = timer.start(() => {
      waiting = null
      runInBackground(ask(words), reportFailure)
    }, PAUSE)
  })
  onScopeDispose(stop)

  const excerpts = computed(() => {
    const { query: answered, words, meaning } = found.value
    return answered === query.value.trim() ? mergeMatches(words, meaning) : empty
  })
  return { excerpts }
}
