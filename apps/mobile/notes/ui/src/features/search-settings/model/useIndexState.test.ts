/** How the state of the index is read and followed, over the real clients of the core. */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, shallowRef } from 'vue'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { browserTimer } from '@numen/mobile-ui'
import { createSearchSettingsApi, type IndexState } from '@/entities/semantic-search'
import {
  INDEX_STATS,
  createScriptedSearchClients,
  createVaultAnswer,
  type SearchAnswer,
  type SearchAnswers,
} from '@/shared/testing/searchWire'
import { useIndexState } from './useIndexState'

const scopes: ReturnType<typeof effectScope>[] = []
const report = vi.fn()

const createStats = (vectorCount: bigint, chunkCount: bigint) => ({
  ...INDEX_STATS,
  vectorCount,
  chunkCount,
})

function openIndex(answers: SearchAnswers = {}, isSearchOn = true) {
  const index = shallowRef<IndexState>()
  const scope = effectScope()
  scopes.push(scope)
  const api = createSearchSettingsApi(createScriptedSearchClients(answers))
  const state = scope.run(() =>
    useIndexState({ index, api, timer: browserTimer, isSearchOn: () => isSearchOn, report }),
  )
  if (!state) throw new Error('the scope ran nothing')
  return { index, scope, ...state }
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
    const getIndexStats = vi.fn<SearchAnswer<'getIndexStats'>>(() => createStats(3n, 10n))
    const { index, loadIndexState } = openIndex({ getIndexStats })
    await loadIndexState()
    expect(index.value?.progress).toStrictEqual({ vectorCount: 3, chunkCount: 10 })

    getIndexStats.mockReturnValue(createStats(7n, 10n))
    vi.advanceTimersByTime(1_999)
    expect(vi.getTimerCount()).toBe(1)
    vi.advanceTimersByTime(1)
    await vi.waitFor(() => expect(index.value?.progress?.vectorCount).toBe(7))

    getIndexStats.mockReturnValue(createStats(10n, 10n))
    vi.advanceTimersByTime(2_000)
    await vi.waitFor(() => expect(index.value?.progress?.vectorCount).toBe(10))
    expect(vi.getTimerCount()).toBe(0)
  })

  it('reads the index until the first scan of the vault is done, also while semantic search is off', async () => {
    const getVaultState = vi.fn<SearchAnswer<'getVaultState'>>(() => createVaultAnswer(false))
    const { index, loadIndexState } = openIndex({ getVaultState }, false)
    await loadIndexState()
    expect(index.value?.isScanning).toBe(true)

    getVaultState.mockReturnValue(createVaultAnswer())
    vi.advanceTimersByTime(2_000)
    await vi.waitFor(() => expect(index.value?.isScanning).toBe(false))
    expect(vi.getTimerCount()).toBe(0)
  })

  it('reads no progress and does not follow it while semantic search is off', async () => {
    const getIndexStats = vi.fn<SearchAnswer<'getIndexStats'>>(() => createStats(3n, 10n))
    const { index, loadIndexState } = openIndex({ getIndexStats }, false)

    await loadIndexState()

    expect(index.value).toMatchObject({ progress: undefined, isScanning: false })
    expect(getIndexStats).not.toHaveBeenCalled()
    expect(vi.getTimerCount()).toBe(0)
  })

  it('knows no progress when no vault is shown', async () => {
    const { index, loadIndexState } = openIndex({
      getIndexStats: () => ({ error: WIRE_ERROR_CODE.NO_VAULT }),
      getVaultState: () => ({}),
    })

    await loadIndexState()

    expect(index.value).toMatchObject({ progress: undefined, isScanning: false })
    expect(vi.getTimerCount()).toBe(0)
  })

  it('reads nothing more once its scope is stopped', async () => {
    const { index, loadIndexState, scope } = openIndex({
      getIndexStats: () => createStats(3n, 10n),
    })
    await loadIndexState()
    const last = index.value

    scope.stop()
    expect(vi.getTimerCount()).toBe(0)
    await loadIndexState()

    expect(index.value).toBe(last)
  })
})
