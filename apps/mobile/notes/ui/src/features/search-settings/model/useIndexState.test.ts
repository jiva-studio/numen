/** How the state of the index is read and followed, over the real search client and a core held in memory. */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, shallowRef } from 'vue'
import { browserTimer } from '@numen/mobile-ui'
import { createSearchSettingsApi, type IndexState } from '@/entities/semantic-search'
import { createSearchCore } from '@/shared/testing/searchCore'
import { useIndexState } from './useIndexState'

const scopes: ReturnType<typeof effectScope>[] = []
const report = vi.fn()

function openIndex(options: Parameters<typeof createSearchCore>[0] = {}, isSearchOn = true) {
  const core = createSearchCore({ settings: { enabled: true }, ...options })
  const index = shallowRef<IndexState>()
  const scope = effectScope()
  scopes.push(scope)
  const api = createSearchSettingsApi(core.clients)
  const state = scope.run(() =>
    useIndexState({ index, api, timer: browserTimer, isSearchOn: () => isSearchOn, report }),
  )
  if (!state) throw new Error('the scope ran nothing')
  return { core, index, scope, ...state }
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  report.mockClear()
})

afterEach(() => {
  for (const scope of scopes.splice(0)) scope.stop()
  vi.useRealTimers()
  expect(report).not.toHaveBeenCalled()
})

describe('useIndexState', () => {
  it('reads the index every two seconds until every chunk has a vector', async () => {
    const { core, index, loadIndexState } = openIndex({
      chunks: { vectorCount: 3, chunkCount: 10 },
    })
    await loadIndexState()
    expect(index.value?.progress).toStrictEqual({ vectorCount: 3, chunkCount: 10 })

    core.setChunks({ vectorCount: 7, chunkCount: 10 })
    vi.advanceTimersByTime(1_999)
    expect(vi.getTimerCount()).toBe(1)
    vi.advanceTimersByTime(1)
    await vi.waitFor(() => expect(index.value?.progress?.vectorCount).toBe(7))

    core.setChunks({ vectorCount: 10, chunkCount: 10 })
    vi.advanceTimersByTime(2_000)
    await vi.waitFor(() => expect(index.value?.progress?.vectorCount).toBe(10))
    expect(vi.getTimerCount()).toBe(0)
  })

  it('reads the index until the first scan of the vault is done, also while semantic search is off', async () => {
    const { core, index, loadIndexState } = openIndex({ isScanReady: false }, false)
    await loadIndexState()
    expect(index.value?.isScanning).toBe(true)

    core.finishScan()
    vi.advanceTimersByTime(2_000)
    await vi.waitFor(() => expect(index.value?.isScanning).toBe(false))
    expect(vi.getTimerCount()).toBe(0)
  })

  it('reads no progress and does not follow it while semantic search is off', async () => {
    const chunks = { vectorCount: 3, chunkCount: 10 }
    const { index, loadIndexState } = openIndex({ chunks }, false)

    await loadIndexState()

    expect(index.value?.progress).toBeUndefined()
    expect(vi.getTimerCount()).toBe(0)
  })

  it('knows no progress when no vault is shown', async () => {
    const { index, loadIndexState } = openIndex({ hasVault: false })

    await loadIndexState()

    expect(index.value).toMatchObject({ progress: undefined, isScanning: false })
    expect(vi.getTimerCount()).toBe(0)
  })

  it('reads nothing more once its scope is stopped', async () => {
    const { index, loadIndexState, scope } = openIndex({
      chunks: { vectorCount: 3, chunkCount: 10 },
    })
    await loadIndexState()
    const last = index.value

    scope.stop()
    expect(vi.getTimerCount()).toBe(0)
    await loadIndexState()

    expect(index.value).toBe(last)
  })
})
