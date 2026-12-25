import { describe, expect, it } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { FileApi, SearchScope } from '@/entities/file'
import { useSearch } from './useSearch'

const NO_FILES = ref([])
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
    const search = effects.run(() => useSearch(api, NO_FILES, timer, () => undefined))!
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

  it('clears the query when the search closes', async () => {
    const search = useSearch(NO_TEXTS, NO_FILES, NO_TIMER, () => undefined)
    search.isSearching.value = true
    search.query.value = 'Seed trays'
    await nextTick()

    search.isSearching.value = false
    await nextTick()

    expect(search.query.value).toBe('')
  })

  it('keeps the query while the search is open', async () => {
    const search = useSearch(NO_TEXTS, NO_FILES, NO_TIMER, () => undefined)
    search.isSearching.value = true
    search.query.value = 'Seed trays'
    await nextTick()

    expect(search.query.value).toBe('Seed trays')
  })
})
