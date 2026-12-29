/**
 * The pages of changes of a vault as they are loaded, newest first, which both History tabs read.
 */
import { ref, shallowRef } from 'vue'
import {
  asValue,
  formatErrorMessage,
  type HistoryChange,
  type HistoryHost,
  type HistoryQuery,
} from '@numen/plugin-sdk'
import { addPlugins, describeHistoryFailure } from '../lib/changes'

export type HistoryPhase = 'loading' | 'ready' | 'failed' | 'unavailable'

/** Where the pages of changes are read from, and the vault and filter they are read for. */
export type PageQuery = Omit<HistoryQuery, 'before' | 'limit'>

async function listNewest(
  history: HistoryHost,
  query: PageQuery,
  { pageSize, wanted }: { pageSize: number; wanted: number },
  isOutdated: () => boolean,
) {
  let rows: readonly HistoryChange[] = []
  let isFull = true
  while (isFull && rows.length < wanted) {
    const before = rows.at(-1)?.id ?? 0
    const answer = await history.listChanges({ ...query, before, limit: pageSize })
    if (isOutdated()) return undefined
    if (!answer.ok) return answer
    rows = [...rows, ...answer.value]
    isFull = answer.value.length === pageSize
  }
  return asValue({ rows, isFull })
}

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

  const showPage = (page: readonly HistoryChange[], isReset: boolean, isFull: boolean) => {
    loaded.value = isReset ? page : [...loaded.value, ...page]
    plugins.value = addPlugins(plugins.value, page)
    hasMore.value = isFull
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
      showFailure(answer.error.error)
      return
    }
    showPage(answer.value, isReset, answer.value.length === pageSize)
  }

  const showFailure = (error: Parameters<typeof describeHistoryFailure>[0]) => {
    phase.value = 'failed'
    failure.value = describeHistoryFailure(error)
  }

  /** Lists again as many changes as are loaded, leaving the list on screen until they arrive. */
  const refresh = async (query: PageQuery): Promise<void> => {
    if (!history || query.vaultId === '') return
    const asked = startReset()
    const wanted = Math.max(loaded.value.length, pageSize)
    const listed = await listNewest(history, query, { pageSize, wanted }, () => asked !== request)
    if (!listed) return
    isResetting = false
    isLoading.value = false
    if (!listed.ok) {
      showFailure(listed.error.error)
      return
    }
    showPage(listed.value.rows, true, listed.value.isFull)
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
      refresh,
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
