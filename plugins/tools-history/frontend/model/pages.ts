/**
 * The pages of changes of a vault as they are loaded, newest first, which both History tabs read.
 */
import { ref, shallowRef } from 'vue'
import {
  formatErrorMessage,
  type HistoryChange,
  type HistoryHost,
  type HistoryQuery,
} from '@numen/plugin-sdk'
import { addPlugins, describeHistoryFailure } from '../lib/changes'

export type HistoryPhase = 'loading' | 'ready' | 'failed' | 'unavailable'

/** Where the pages of changes are read from, and the vault and filter they are read for. */
export type PageQuery = Omit<HistoryQuery, 'before' | 'limit'>

export function createChangePages(history: HistoryHost | undefined, pageSize: number) {
  const loaded = shallowRef<readonly HistoryChange[]>([])
  const plugins = shallowRef<ReadonlyMap<string, string>>(new Map())
  const phase = ref<HistoryPhase>(history ? 'loading' : 'unavailable')
  const failure = ref('')
  const hasMore = ref(false)
  const isLoading = ref(false)
  let request = 0
  let isResetting = false

  const startReset = (): number => {
    isResetting = true
    hasMore.value = false
    return ++request
  }

  const showPage = (page: readonly HistoryChange[], isReset: boolean) => {
    loaded.value = isReset ? page : [...loaded.value, ...page]
    plugins.value = addPlugins(plugins.value, page)
    hasMore.value = page.length === pageSize
    phase.value = 'ready'
  }

  const getPageCursor = (isReset: boolean): number => (isReset ? 0 : (loaded.value.at(-1)?.id ?? 0))

  const load = async (query: PageQuery, isReset: boolean): Promise<void> => {
    if (!history || query.vaultId === '' || (!isReset && isResetting)) return
    const asked = isReset ? startReset() : ++request
    isLoading.value = true
    const answer = await history.listChanges({
      ...query,
      before: getPageCursor(isReset),
      limit: pageSize,
    })
    if (asked !== request) return
    isResetting = false
    isLoading.value = false
    if (!answer.ok) {
      phase.value = 'failed'
      failure.value = describeHistoryFailure(answer.error.error)
      return
    }
    showPage(answer.value, isReset)
  }

  return {
    loaded,
    phase,
    failure,
    hasMore,
    isLoading,
    plugins,
    requests: {
      load,
      cancel: () => {
        request++
      },
      fail: (error: unknown) => {
        isResetting = false
        isLoading.value = false
        phase.value = 'failed'
        failure.value = formatErrorMessage(error)
      },
    },
  }
}
