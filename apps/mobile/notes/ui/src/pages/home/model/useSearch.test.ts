import { describe, expect, it } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { FileApi, SearchScope } from '@/entities/file'
import { useSearch } from './useSearch'

const NO_ITEMS = { view: ref('notes'), files: ref([]), open: () => undefined, focus: () => undefined }
const NO_TIMER: Timer = { start: () => 0, stop: () => undefined }
const NO_TEXTS: Pick<FileApi, 'findText'> = {
  findText: () => Promise.resolve({ ok: true, value: new Map() }),
}

describe('useSearch', () => {
  it('asks both search modes for the selected source and resets it for a new query', async () => {
    const requested: SearchScope[] = []
    const api: Pick<FileApi, 'findText' | 'findSources'> = {
      ...NO_TEXTS,
      findSources: async (_query, _signal, _mode, scope) => {
        requested.push(scope)
        return { ok: true, value: { files: new Map(), collections: [] } }
      },
    }
    const timer: Timer = {
      start: (run) => {
        run()
        return 1
      },
      stop: () => undefined,
    }
    const effects = effectScope()
    const search = effects.run(() => useSearch(api, NO_ITEMS, timer, () => undefined))!
    search.query.value = 'offline'
    await nextTick()
    search.scope.value = 'notes'
    await nextTick()
    search.scope.value = 'files'
    await nextTick()
    search.scope.value = 'chats'
    await nextTick()
    search.query.value = 'trail'
    await nextTick()
    expect(requested).toEqual([
      'all',
      'all',
      'notes',
      'notes',
      'files',
      'files',
      'chats',
      'chats',
      'all',
      'all',
    ])
    effects.stop()
  })

  it('searches only the chats over their list, and everything over another view', async () => {
    const view = ref('chats')
    const api: Pick<FileApi, 'findText' | 'findSources'> = {
      ...NO_TEXTS,
      findSources: () =>
        Promise.resolve({ ok: true, value: { files: new Map(), collections: [] } }),
    }
    const search = useSearch(api, { ...NO_ITEMS, view }, NO_TIMER, () => undefined)
    search.query.value = 'offline'
    await nextTick()
    expect(search.scope.value).toBe('chats')

    view.value = 'plex'
    await nextTick()
    expect(search.scope.value).toBe('all')
  })

  it('clears the query when the search closes', async () => {
    const search = useSearch(NO_TEXTS, NO_ITEMS, NO_TIMER, () => undefined)
    search.isSearching.value = true
    search.query.value = 'Seed trays'
    await nextTick()

    search.isSearching.value = false
    await nextTick()

    expect(search.query.value).toBe('')
  })

  it('keeps the query while the search is open', async () => {
    const search = useSearch(NO_TEXTS, NO_ITEMS, NO_TIMER, () => undefined)
    search.isSearching.value = true
    search.query.value = 'Seed trays'
    await nextTick()

    expect(search.query.value).toBe('Seed trays')
  })

  it.each([
    ['openItem', 'open'],
    ['focusItem', 'focus'],
  ] as const)('ends and clears its query once a file is picked with %s', async (pick, call) => {
    const picked: string[][] = []
    const items = {
      ...NO_ITEMS,
      open: (path: string) => picked.push(['open', path]),
      focus: (path: string) => picked.push(['focus', path]),
    }
    const search = useSearch(NO_TEXTS, items, NO_TIMER, () => undefined)
    search.isSearching.value = true
    search.query.value = 'eggs'
    await nextTick()

    search[pick]('Recipes/Shakshuka.md')
    await nextTick()

    expect(picked).toEqual([[call, 'Recipes/Shakshuka.md']])
    expect(search.isSearching.value).toBe(false)
    expect(search.query.value).toBe('')
  })
})
