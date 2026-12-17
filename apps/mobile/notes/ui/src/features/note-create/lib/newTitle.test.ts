import { describe, expect, it } from 'vitest'
import type { VaultFile } from '@/entities/file'
import { getNewTitle } from './newTitle'

const FILES: readonly VaultFile[] = [
  {
    path: 'Beds/Tomatoes.md',
    title: 'Tomatoes',
    folder: 'Beds',
    kind: 'text',
    isNote: true,
    isAbsent: false,
  },
  {
    path: 'Plans/catalog.pdf',
    title: 'catalog',
    folder: 'Plans',
    kind: 'document',
    isNote: false,
    isAbsent: false,
  },
]

describe('getNewTitle', () => {
  it('offers the query, without the spaces around it', () => {
    expect(getNewTitle(FILES, '  Seed trays ')).toBe('Seed trays')
  })

  it('offers nothing for the title of a note, in any case', () => {
    expect(getNewTitle(FILES, 'tomatoes')).toBe('')
  })

  it('offers the title of a file that is no note', () => {
    expect(getNewTitle(FILES, 'Catalog')).toBe('Catalog')
  })

  it('offers nothing for an empty query', () => {
    expect(getNewTitle(FILES, '   ')).toBe('')
  })
})
