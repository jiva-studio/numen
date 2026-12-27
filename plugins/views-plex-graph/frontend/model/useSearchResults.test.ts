/**
 * When a search runs as the query is typed, and which of its answers is shown.
 */
import { effectScope } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SEARCH_DEBOUNCE_MS } from './searchDebounce'
import { useSearchResults } from './useSearchResults'

interface PendingAnswer {
  resolve(found: readonly string[]): void
  reject(error: Error): void
}

/** A search whose answers a test gives one at a time, by the query they are for. */
const createSearch = () => {
  const queries: string[] = []
  const pending = new Map<string, PendingAnswer>()
  const search = (query: string) => {
    queries.push(query)
    return new Promise<readonly string[]>((resolve, reject) => {
      pending.set(query, { resolve, reject })
    })
  }
  const resolve = async (query: string, found: readonly string[]) => {
    pending.get(query)?.resolve(found)
    await vi.advanceTimersByTimeAsync(0)
  }
  const reject = async (query: string) => {
    pending.get(query)?.reject(new Error('the vault is closed'))
    await vi.advanceTimersByTimeAsync(0)
  }
  return { queries, search, resolve, reject }
}

const setUp = () => {
  const vault = createSearch()
  const scope = effectScope()
  const state = scope.run(() => useSearchResults(() => vault.search))!
  /** Types a query and waits until its search runs. */
  const type = async (text: string) => {
    void state.setQuery(text)
    await vi.advanceTimersByTimeAsync(SEARCH_DEBOUNCE_MS)
  }
  return { ...vault, ...state, scope, type }
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('when a search runs', () => {
  it('searches once, for the last query, when keystrokes follow one another within the pause', async () => {
    const one = setUp()

    void one.setQuery('q')
    await vi.advanceTimersByTimeAsync(SEARCH_DEBOUNCE_MS - 1)
    void one.setQuery('qu')
    await vi.advanceTimersByTimeAsync(SEARCH_DEBOUNCE_MS - 1)
    expect(one.queries).toStrictEqual([])

    await vi.advanceTimersByTimeAsync(1)
    expect(one.queries).toStrictEqual(['qu'])
  })

  it('searches without the spaces around the query', async () => {
    const one = setUp()

    await one.type('  quantum ')

    expect(one.queries).toStrictEqual(['quantum'])
  })

  it('searches nothing for a query of spaces', async () => {
    const one = setUp()

    await one.type('   ')

    expect(one.queries).toStrictEqual([])
    expect(one.isLoading.value).toBe(false)
  })
})

describe('the results', () => {
  it('are those of the later query when the answers arrive out of order', async () => {
    const one = setUp()
    await one.type('a')
    await one.type('ab')

    await one.resolve('ab', ['Later'])
    await one.resolve('a', ['Earlier'])

    expect(one.results.value).toStrictEqual(['Later'])
  })

  it('stay while the next search runs', async () => {
    const one = setUp()
    await one.type('a')
    await one.resolve('a', ['Alpha'])

    await one.type('ab')

    expect(one.results.value).toStrictEqual(['Alpha'])
  })

  it('are emptied at once, and the pending search dropped, when the query is cleared', async () => {
    const one = setUp()
    await one.type('a')
    await one.resolve('a', ['Alpha'])

    void one.setQuery('ab')
    void one.setQuery('')
    expect(one.results.value).toStrictEqual([])
    expect(one.isLoading.value).toBe(false)

    await vi.advanceTimersByTimeAsync(SEARCH_DEBOUNCE_MS)
    expect(one.queries).toStrictEqual(['a'])
  })

  it('are emptied when the search fails', async () => {
    const one = setUp()
    await one.type('a')
    await one.resolve('a', ['Alpha'])

    await one.type('ab')
    await one.reject('ab')

    expect(one.results.value).toStrictEqual([])
    expect(one.isLoading.value).toBe(false)
  })

  it('are left alone by the failure of an earlier search', async () => {
    const one = setUp()
    await one.type('a')
    await one.type('ab')
    await one.resolve('ab', ['Later'])

    await one.reject('a')

    expect(one.results.value).toStrictEqual(['Later'])
  })

  it('take no answer that arrives after the scope of the search has ended', async () => {
    const one = setUp()
    await one.type('a')

    one.scope.stop()
    await one.resolve('a', ['Alpha'])

    expect(one.results.value).toStrictEqual([])
  })
})

describe('the loading state', () => {
  it('starts with the keystroke and ends with the answer', async () => {
    const one = setUp()
    expect(one.isLoading.value).toBe(false)

    void one.setQuery('a')
    expect(one.isLoading.value).toBe(true)

    await vi.advanceTimersByTimeAsync(SEARCH_DEBOUNCE_MS)
    await one.resolve('a', [])
    expect(one.isLoading.value).toBe(false)
  })

  it('lasts until the current search is answered, whatever an earlier one answers', async () => {
    const one = setUp()
    await one.type('a')
    await one.type('ab')

    await one.resolve('a', ['Earlier'])
    expect(one.isLoading.value).toBe(true)
    expect(one.results.value).toStrictEqual([])

    await one.resolve('ab', [])
    expect(one.isLoading.value).toBe(false)
  })
})
