import { computed, onScopeDispose, shallowRef, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { Timer } from '@numen/mobile-ui'
import type { FileApi } from '@/entities/file'

/** How long the typing pauses before the text is searched, in milliseconds. */
const PAUSE = 200

interface TextSearchDeps {
  readonly search: Pick<FileApi, 'findText'>
  readonly query: Readonly<Ref<string>>
  readonly timer: Timer
  readonly onError: (text: string) => void
}

/** The paths of the files whose text holds the query, asked of the core once the typing pauses. */
export function useTextSearch({ search, query, timer, onError }: TextSearchDeps) {
  const found = shallowRef<{ readonly query: string; readonly paths: readonly string[] }>({
    query: '',
    paths: [],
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
    const answer = await search.findText(words, controller.signal)
    if (controller.signal.aborted) return
    asking = null
    if (answer.ok) found.value = { query: words, paths: answer.value }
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

  const paths = computed(() => (found.value.query === query.value.trim() ? found.value.paths : []))
  return { paths }
}
