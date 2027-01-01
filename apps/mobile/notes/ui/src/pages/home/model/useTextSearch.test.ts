import { describe, expect, it } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { asFailure, asValue, type Result } from '@numen/result'
import type { Timer } from '@numen/mobile-ui'
import type {
  CollectionHit,
  FileApi,
  SearchExcerpt,
  SearchScope,
  SourceHits,
  TextSearchHits,
} from '@/entities/file'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { useTextSearch } from './useTextSearch'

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

function createGardenSearch() {
  const texts: Readonly<Record<string, string>> = {
    'Beds/Tomatoes.md': 'San Marzano, staked in June',
    'Plans/Watering schedule.md': 'Water at the root in June',
  }
  const asked: string[] = []
  const signals: AbortSignal[] = []
  const search: Pick<FileApi, 'findText'> = {
    findText: (query, signal, mode): Promise<Result<TextSearchHits>> => {
      if (mode === 'meaning') return Promise.resolve(asValue(new Map()))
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
        asValue(
          new Map(
            Object.entries(texts)
              .filter(([, text]) => text.toLowerCase().includes(words))
              .map(([path, text]) => [path, excerpt(text)]),
          ),
        ),
      )
    },
  }
  return { search, asked, signals }
}

function mountSearch() {
  const query = ref('')
  const failures: ActionFailure[] = []
  const held = createHeldTimer()
  const garden = createGardenSearch()
  const scope = effectScope()
  const text = scope.run(() =>
    useTextSearch({
      search: garden.search,
      query,
      timer: held.timer,
      onFailure: (failure) => failures.push(failure),
    }),
  )!
  return { query, failures, held, garden, text, scope }
}

const settle = async () => {
  await nextTick()
  await Promise.resolve()
  await nextTick()
}

const excerpt = (text: string): SearchExcerpt => [{ text, isMatch: false }]

const message: CollectionHit = {
  pluginId: 'history',
  collection: 'chats',
  groupId: 'draft',
  sourceId: 'one',
  title: 'Article',
  at: '2026-12-01T10:00:00Z',
  excerpt: excerpt('Silver reeds'),
}

function createSearch(findSources: NonNullable<FileApi['findSources']>) {
  const query = ref('')
  const scope = ref<SearchScope>('all')
  const held = createHeldTimer()
  const effects = effectScope()
  const failures: ActionFailure[] = []
  const text = effects.run(() =>
    useTextSearch({
      query,
      scope,
      timer: held.timer,
      onFailure: (failure) => failures.push(failure),
      search: { findText: () => Promise.resolve(asValue(new Map())), findSources },
    }),
  )!
  return { text, query, scope, held, effects, failures }
}

describe('search results from collections', () => {
  it.each(['words', 'meaning'] as const)(
    'keeps the word match when %s answers first',
    async (first) => {
      const other = { ...message, sourceId: 'two' }
      const byMeaning = { ...message, excerpt: excerpt('Pale plants') }
      const { text, query, held, effects } = createSearch(async (_query, _signal, mode) => {
        if (mode !== first) await Promise.resolve()
        const collections = mode === 'words' ? [message] : [byMeaning, other]
        return asValue({ files: new Map(), collections })
      })
      query.value = 'reeds'
      await nextTick()
      held.runAll()
      await flushPromises()
      expect(text.collections.value).toStrictEqual([message, other])
      effects.stop()
    },
  )

  it('hides the previous hits immediately when the query or the scope changes', async () => {
    const { text, query, scope, held, effects } = createSearch(() =>
      Promise.resolve(asValue({ files: new Map(), collections: [message] })),
    )
    expect(text.isPending.value).toBe(false)
    query.value = 'reeds'
    expect(text.isPending.value).toBe(true)
    await nextTick()
    held.runAll()
    await flushPromises()
    expect(text.collections.value).toStrictEqual([message])
    scope.value = 'chats'
    expect(text.collections.value).toStrictEqual([])
    expect(text.isPending.value).toBe(true)
    await flushPromises()
    expect(text.collections.value).toStrictEqual([message])
    query.value = 'heron'
    expect(text.collections.value).toStrictEqual([])
    expect(text.isPending.value).toBe(true)
    query.value = ''
    expect(text.isPending.value).toBe(false)
    effects.stop()
  })

  it('does not let a late answer change the results or the pending flag of a newer search', async () => {
    let resolveFirst!: (value: Result<SourceHits>) => void
    const first = new Promise<Result<SourceHits>>((resolve) => {
      resolveFirst = resolve
    })
    const { text, query, held, effects, failures } = createSearch((words) =>
      words === 'reeds' ? first : Promise.resolve(asValue({ files: new Map(), collections: [] })),
    )
    query.value = 'reeds'
    await nextTick()
    held.runAll()
    query.value = 'heron'
    await nextTick()
    resolveFirst(asValue({ files: new Map(), collections: [message] }))
    await flushPromises()
    expect(text.isPending.value).toBe(true)
    expect(text.collections.value).toStrictEqual([])
    expect(failures).toStrictEqual([])
    held.runAll()
    await flushPromises()
    expect(text.isPending.value).toBe(false)
    effects.stop()
  })

  it('keeps the previous results on a failed refresh and replaces them on success', async () => {
    let searchCount = 0
    const { text, query, held, effects, failures } = createSearch((_query, _signal, mode) => {
      if (mode === 'words') searchCount++
      if (searchCount === 2 && mode === 'meaning') return Promise.resolve(asFailure('Offline'))
      const collections = searchCount === 1 ? [message] : []
      return Promise.resolve(asValue({ files: new Map(), collections }))
    })
    query.value = 'reeds'
    await nextTick()
    held.runAll()
    await flushPromises()
    text.askAgain()
    held.runAll()
    await flushPromises()
    expect(text.collections.value).toStrictEqual([message])
    expect(failures).toHaveLength(1)
    text.askAgain()
    held.runAll()
    await flushPromises()
    expect(text.collections.value).toStrictEqual([])
    expect(text.isPending.value).toBe(false)
    effects.stop()
  })

  it('clears saved replies when the search field is emptied', async () => {
    const { text, query, held, effects } = createSearch(() =>
      Promise.resolve(asValue({ files: new Map(), collections: [message] })),
    )
    query.value = 'reeds'
    await nextTick()
    held.runAll()
    await flushPromises()
    query.value = ''
    await nextTick()
    text.askAgain()
    expect(held.count()).toBe(0)
    query.value = 'reeds'
    await nextTick()
    expect(held.count()).toBe(1)
    expect(text.collections.value).toStrictEqual([])
    expect(text.isPending.value).toBe(true)
    effects.stop()
  })
})

describe('useTextSearch', () => {
  it('keeps a nonempty excerpt when the word search answers late and spaces change', async () => {
    const query = ref('')
    const held = createHeldTimer()
    let resolveWords!: (value: Result<TextSearchHits>) => void
    const words = new Promise<Result<TextSearchHits>>((resolve) => {
      resolveWords = resolve
    })
    const scope = effectScope()
    const { excerpts } = scope.run(() =>
      useTextSearch({
        query,
        timer: held.timer,
        onFailure: ({ reason }) => {
          throw new Error(reason)
        },
        search: {
          findText: (_query, _signal, mode) =>
            mode === 'words'
              ? words
              : Promise.resolve(
                  asValue(new Map([['Orchard.md', excerpt('Quinces ripen in autumn')]])),
                ),
        },
      }),
    )!

    query.value = 'О'
    await nextTick()
    held.runAll()
    await settle()
    expect(excerpts.value.get('Orchard.md')).toEqual(excerpt('Quinces ripen in autumn'))

    query.value = 'О '
    resolveWords(asValue(new Map([['Orchard.md', []]])))
    await settle()
    expect(held.count()).toBe(0)
    expect(excerpts.value.get('Orchard.md')).toEqual(excerpt('Quinces ripen in autumn'))
    scope.stop()
  })

  it('publishes word matches while semantic search is still waiting', async () => {
    const query = ref('')
    const held = createHeldTimer()
    let resolveMeaning!: (value: Result<TextSearchHits>) => void
    const meaning = new Promise<Result<TextSearchHits>>((resolve) => {
      resolveMeaning = resolve
    })
    const scope = effectScope()
    const { excerpts, isPending } = scope.run(() =>
      useTextSearch({
        query,
        timer: held.timer,
        onFailure: ({ reason }) => {
          throw new Error(reason)
        },
        search: {
          findText: (_query, _signal, mode) =>
            mode === 'words'
              ? Promise.resolve(asValue(new Map([['Beds.md', excerpt('Marigolds bloom here')]])))
              : meaning,
        },
      }),
    )!

    query.value = 'marigolds'
    await nextTick()
    held.runAll()
    await settle()
    expect(isPending.value).toBe(true)
    expect([...excerpts.value]).toEqual([['Beds.md', excerpt('Marigolds bloom here')]])

    resolveMeaning(
      asValue(
        new Map([
          ['Beds.md', excerpt('Flowers')],
          ['Fence.md', excerpt('A border of yellow flowers')],
        ]),
      ),
    )
    await settle()
    expect([...excerpts.value]).toEqual([
      ['Beds.md', excerpt('Marigolds bloom here')],
      ['Fence.md', excerpt('A border of yellow flowers')],
    ])
    scope.stop()
  })

  it('shows the matched words of the word search when the meaning search answered first', async () => {
    const query = ref('')
    const held = createHeldTimer()
    let resolveWords!: (value: Result<TextSearchHits>) => void
    const words = new Promise<Result<TextSearchHits>>((resolve) => {
      resolveWords = resolve
    })
    const matched: SearchExcerpt = [
      { text: 'Water at the ', isMatch: false },
      { text: 'root', isMatch: true },
    ]
    const scope = effectScope()
    const { excerpts } = scope.run(() =>
      useTextSearch({
        query,
        timer: held.timer,
        onFailure: ({ reason }) => {
          throw new Error(reason)
        },
        search: {
          findText: (_query, _signal, mode) =>
            mode === 'words'
              ? words
              : Promise.resolve(
                  asValue(
                    new Map([
                      ['Plans/Watering schedule.md', excerpt('Water in June')],
                      ['Beds/Tomatoes.md', excerpt('San Marzano')],
                    ]),
                  ),
                ),
        },
      }),
    )!

    query.value = 'root'
    await nextTick()
    held.runAll()
    await settle()
    resolveWords(asValue(new Map([['Plans/Watering schedule.md', matched]])))
    await settle()

    expect([...excerpts.value]).toEqual([
      ['Plans/Watering schedule.md', matched],
      ['Beds/Tomatoes.md', excerpt('San Marzano')],
    ])
    scope.stop()
  })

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
    expect([...text.excerpts.value.keys()]).toStrictEqual([
      'Beds/Tomatoes.md',
      'Plans/Watering schedule.md',
    ])
  })

  it('shows no paths of an earlier query while the next one waits, and none for an empty one', async () => {
    const { query, held, text } = mountSearch()
    query.value = 'marzano'
    await nextTick()
    held.runAll()
    await settle()
    expect([...text.excerpts.value.keys()]).toStrictEqual(['Beds/Tomatoes.md'])

    query.value = 'root'
    await nextTick()
    expect([...text.excerpts.value.keys()]).toStrictEqual([])

    query.value = '  '
    await nextTick()
    expect(held.count()).toBe(0)
    expect([...text.excerpts.value.keys()]).toStrictEqual([])
  })

  it('asks once for each scope of a query, and again after the vault changes', async () => {
    const query = ref('')
    const scope = ref<SearchScope>('all')
    const held = createHeldTimer()
    const asked: SearchScope[] = []
    const effects = effectScope()
    const text = effects.run(() =>
      useTextSearch({
        query,
        scope,
        timer: held.timer,
        onFailure: ({ reason }) => {
          throw new Error(reason)
        },
        search: {
          findText: () => Promise.resolve(asValue(new Map())),
          findSources: (_query, _signal, mode, selected) => {
            if (mode === 'words') asked.push(selected)
            const files = new Map([['Beds.md', excerpt('Marigolds')]])
            return Promise.resolve(asValue({ files, collections: [] }))
          },
        },
      }),
    )!
    query.value = 'marigolds'
    await nextTick()
    held.runAll()
    await flushPromises()
    const states: unknown[] = []
    for (const selected of ['notes', 'all', 'notes'] as const) {
      scope.value = selected
      await nextTick()
      states.push([selected, text.excerpts.value.size, text.isPending.value])
      await flushPromises()
    }
    expect(states).toEqual([
      ['notes', 1, false],
      ['all', 1, false],
      ['notes', 1, false],
    ])
    expect(asked).toEqual(['all', 'notes'])

    text.askAgain()
    held.runAll()
    await flushPromises()
    scope.value = 'all'
    await flushPromises()
    expect(asked).toEqual(['all', 'notes', 'notes', 'all'])
    effects.stop()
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
    const { query, held, failures, text } = mountSearch()
    query.value = 'fail'
    await nextTick()
    held.runAll()
    await settle()

    expect(failures).toStrictEqual([{ title: 'Search failed', reason: 'The index is closed' }])
    expect([...text.excerpts.value.keys()]).toStrictEqual([])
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
