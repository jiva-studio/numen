import { onScopeDispose, shallowRef } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import { isEmbedding, type IndexState } from '../lib/indexState'

interface IndexStateOptions {
  readonly read: () => Promise<IndexState>
  readonly timer: Timer
  readonly isSearchOn: () => boolean
  readonly report: (error: unknown) => void
}

const refreshDelay = 2000

/** Reads the state of the index, and again every two seconds while the vault is scanned or indexed by meaning. */
export function useIndexState({ read, timer, isSearchOn, report }: IndexStateOptions) {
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
    const state = await read()
    if (reading !== generation) return
    index.value = state
    refreshWhileIndexing()
  }

  return { index, loadIndexState }
}
