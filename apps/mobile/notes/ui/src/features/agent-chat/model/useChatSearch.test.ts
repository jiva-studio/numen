import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick, shallowRef } from 'vue'
import { asValue } from '@numen/result'
import type { useChatArchive } from './useChatArchive'
import { useChatSearch } from './useChatSearch'

type Archive = ReturnType<typeof useChatArchive>

function createSearch() {
  const page = shallowRef({ revision: 1 })
  const signals: AbortSignal[] = []
  let title = 'Wolves'
  const archive = {
    catalogue: { page },
    search: async (_: string, signal: AbortSignal) => {
      signals.push(signal)
      return asValue([{ chatId: 'chat', title, excerpt: '', ranges: [] }])
    },
  } as unknown as Archive
  const scope = effectScope()
  const search = scope.run(() => useChatSearch({ archive }))!
  const getTitles = () => search.rows.value.map((row) => row.title)
  function changeChats(renamed: string) {
    title = renamed
    page.value = { revision: page.value.revision + 1 }
  }
  return { search, signals, changeChats, getTitles, stop: () => scope.stop() }
}

describe('chat list search', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  async function searchWolves() {
    const history = createSearch()
    history.search.query.value = 'wol'
    await vi.advanceTimersByTimeAsync(250)
    expect(history.getTitles()).toEqual(['Wolves'])
    return history
  }

  it('keeps the results while a changed chat list is searched again', async () => {
    const { changeChats, getTitles, stop } = await searchWolves()
    changeChats('Wolverines')
    await nextTick()
    expect(getTitles()).toEqual(['Wolves'])
    await vi.advanceTimersByTimeAsync(250)
    expect(getTitles()).toEqual(['Wolverines'])
    stop()
  })

  it('clears the results and cancels the search of the previous query at once', async () => {
    const { search, signals, getTitles, stop } = await searchWolves()
    search.query.value = 'fox'
    await nextTick()
    expect(getTitles()).toEqual([])
    expect(signals[0]?.aborted).toBe(true)
    stop()
  })
})
