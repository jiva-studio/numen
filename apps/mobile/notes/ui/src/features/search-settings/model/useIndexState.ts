import { onScopeDispose, shallowRef } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { SearchSettingsApi } from '@/entities/semantic-search'
import { isEmbedding, type IndexState } from '../lib/indexState'

interface IndexStateOptions {
  readonly api: Pick<SearchSettingsApi, 'listRecipes' | 'readIndexProgress' | 'isScanning'>
  readonly timer: Timer
  readonly isSearchOn: () => boolean
  readonly report: (error: unknown) => void
}

const refreshDelay = 2000

/**
 * Reads the stored vectors, how far the vault is indexed by meaning while semantic search is on, and whether its first
 * scan still runs, and reads them again every two seconds while the vault is scanned or indexed by meaning.
 */
export function useIndexState({ api, timer, isSearchOn, report }: IndexStateOptions) {
  const index = shallowRef<IndexState>({ recipes: [], progress: undefined, isScanning: false })
  let refresh: number | undefined
  let generation = 0
  let isClosed = false

  function stopRefresh(): void {
    if (refresh !== undefined) timer.stop(refresh)
    refresh = undefined
  }

  onScopeDispose(() => {
    isClosed = true
    generation++
    stopRefresh()
  })

  function refreshWhileIndexing(): void {
    if (!index.value.isScanning && !(isSearchOn() && isEmbedding(index.value))) return
    refresh = timer.start(() => {
      refresh = undefined
      loadIndexState().catch(report)
    }, refreshDelay)
  }

  async function loadIndexState(): Promise<void> {
    if (isClosed) return
    stopRefresh()
    const reading = ++generation
    const [recipes, progress, isScanning] = await Promise.all([
      api.listRecipes(),
      isSearchOn() ? api.readIndexProgress() : undefined,
      api.isScanning(),
    ])
    if (reading !== generation) return
    index.value = { recipes, progress, isScanning }
    refreshWhileIndexing()
  }

  return { index, loadIndexState }
}
