import { describe, expect, it } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import type { Timer } from '@numen/mobile-ui'
import type { TextSearch } from '@/entities/file'
import { useTextSearch } from './useTextSearch'

/** A timer that runs what waits on it only when the test says so. */
function createHeldTimer() {
  const waiting = new Map<number, () => void>()
  let next = 0
  const timer: Timer = {
    start: (run) => {
      next += 1
      waiting.set(next, run)
      return next
    },
    stop: (handle) => {
      waiting.delete(handle)
    },
  }
  const runAll = () => {
    const runs = [...waiting.values()]
    waiting.clear()
    for (const run of runs) run()
  }
  return { timer, runAll, count: () => waiting.size }
}

/** A search over a few notes of a garden, which answers the paths whose text holds the query. */
function createGardenSearch() {
  const texts: Readonly<Record<string, string>> = {
    'Beds/Tomatoes.md': 'San Marzano, staked in June',
    'Plans/Watering schedule.md': 'Water at the root in June',
  }
  const asked: string[] = []
  const signals: AbortSignal[] = []
  const search: TextSearch = {
    findText: (query, signal): Promise<Result<readonly string[]>> => {
      asked.push(query)
      signals.push(signal)
      if (query === 'fail') return Promise.resolve(asFailure('the index is closed'))
      // A search of a large vault answers only once it is stopped.
      if (query === 'everything')
        return new Promise((resolve) =>
          signal.addEventListener('abort', () => resolve(asFailure('stopped'))),
        )
      const words = query.toLowerCase()
      return Promise.resolve(
        asValue(Object.keys(texts).filter((path) => texts[path]?.toLowerCase().includes(words))),
      )
    },
  }
  return { search, asked, signals }
}

function mountSearch() {
  const query = ref('')
  const errors: string[] = []
  const held = createHeldTimer()
  const garden = createGardenSearch()
  const scope = effectScope()
  const text = scope.run(() =>
    useTextSearch({
      search: garden.search,
      query,
      timer: held.timer,
      onError: (error) => errors.push(error),
    }),
  )!
  return { query, errors, held, garden, text, scope }
}

const settle = async () => {
  await nextTick()
  await Promise.resolve()
  await nextTick()
}

describe('useTextSearch', () => {
  it('finds the notes whose text holds the query once the typing pauses', async () => {
    const { query, held, garden, text } = mountSearch()

    query.value = 'jun'
    await nextTick()
    query.value = 'june'
    await nextTick()
    expect(held.count()).toBe(1)
    held.runAll()
    await settle()

    expect(garden.asked).toStrictEqual(['june'])
    expect(text.paths.value).toStrictEqual(['Beds/Tomatoes.md', 'Plans/Watering schedule.md'])
  })

  it('shows no paths of an earlier query while the next one is asked, and none for an empty one', async () => {
    const { query, held, text } = mountSearch()
    query.value = 'marzano'
    await nextTick()
    held.runAll()
    await settle()
    expect(text.paths.value).toStrictEqual(['Beds/Tomatoes.md'])

    query.value = 'root'
    await nextTick()
    expect(text.paths.value).toStrictEqual([])

    query.value = '  '
    await nextTick()
    expect(held.count()).toBe(0)
    expect(text.paths.value).toStrictEqual([])
  })

  it('stops waiting for a search the next query replaces', async () => {
    const { query, held, garden } = mountSearch()
    query.value = 'everything'
    await nextTick()
    held.runAll()
    query.value = 'root'
    await nextTick()

    expect(garden.signals[0]?.aborted).toBe(true)
  })

  it('says a failed search', async () => {
    const { query, held, errors, text } = mountSearch()
    query.value = 'fail'
    await nextTick()
    held.runAll()
    await settle()

    expect(errors).toStrictEqual(['the index is closed'])
    expect(text.paths.value).toStrictEqual([])
  })

  it('stops the search it waits for when its scope ends', async () => {
    const { query, held, garden, scope } = mountSearch()
    query.value = 'everything'
    await nextTick()
    held.runAll()

    scope.stop()

    expect(garden.signals.map((signal) => signal.aborted)).toStrictEqual([true])
  })

  it('stops the timer when its scope ends', async () => {
    const { query, held, garden, scope } = mountSearch()
    query.value = 'june'
    await nextTick()

    scope.stop()
    held.runAll()

    expect(held.count()).toBe(0)
    expect(garden.asked).toStrictEqual([])
  })
})
