import { describe, expect, it } from 'vitest'
import { nextTick } from 'vue'
import { useSearch } from './useSearch'

describe('useSearch', () => {
  it('clears the query when the search closes', async () => {
    const search = useSearch()
    search.isSearching.value = true
    search.query.value = 'Seed trays'
    await nextTick()

    search.isSearching.value = false
    await nextTick()

    expect(search.query.value).toBe('')
  })

  it('keeps the query while the search is open', async () => {
    const search = useSearch()
    search.isSearching.value = true
    search.query.value = 'Seed trays'
    await nextTick()

    expect(search.query.value).toBe('Seed trays')
  })
})
