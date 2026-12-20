import { describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { FileApi } from '@/entities/file'
import { useSearch } from './useSearch'

const NO_FILES = ref([])
const NO_TIMER: Timer = { start: () => 0, stop: () => undefined }
const NO_TEXTS: Pick<FileApi, 'findText'> = {
  findText: () => Promise.resolve({ ok: true, value: new Map() }),
}

describe('useSearch', () => {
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
