import { describe, expect, it } from 'vitest'
import type { VaultFile } from '@/entities/file'
import { findItems, findRecent, getItemMeta } from './home'
import { readProse } from './prose'

const ITEMS: readonly VaultFile[] = [
  {
    path: 'Plans/Seeds 2027.md',
    title: 'Seeds 2027',
    folder: 'Plans',
    kind: 'text',
    isNote: true,
    isAbsent: false,
  },
  {
    path: 'Beds/Compost.md',
    title: 'Compost',
    folder: 'Beds',
    kind: 'text',
    isNote: true,
    isAbsent: false,
  },
  {
    path: 'Plans/seed-catalog.pdf',
    title: 'seed-catalog.pdf',
    folder: 'Plans',
    kind: 'document',
    isNote: false,
    isAbsent: true,
  },
  { path: 'LICENSE', title: 'LICENSE', folder: '', kind: 'other', isNote: false, isAbsent: false },
]

const MARKS = { absent: 'not downloaded', downloading: 'downloading' }

describe('the files of a vault', () => {
  it('are listed by title and found by any part of it', () => {
    expect(findItems(ITEMS, '').map((item) => item.title)).toEqual([
      'Compost',
      'LICENSE',
      'seed-catalog.pdf',
      'Seeds 2027',
    ])
    expect(findItems(ITEMS, ' SEED ').map((item) => item.title)).toEqual([
      'seed-catalog.pdf',
      'Seeds 2027',
    ])
  })

  it('carry their folder, their kind and whether they are on the phone', () => {
    expect(getItemMeta(ITEMS[0]!, 'Garden', MARKS, false)).toBe('Plans')
    expect(getItemMeta(ITEMS[2]!, 'Garden', MARKS, false)).toBe('Plans · PDF · not downloaded')
    expect(getItemMeta(ITEMS[2]!, 'Garden', MARKS, true)).toBe('Plans · PDF · downloading')
    expect(getItemMeta(ITEMS[3]!, 'Garden', MARKS, false)).toBe('Garden')
  })

  it('are recent in the order opened, without those the vault no longer has', () => {
    expect(
      findRecent(ITEMS, ['Beds/Compost.md', 'Gone.md', 'LICENSE']).map((item) => item.path),
    ).toEqual(['Beds/Compost.md', 'LICENSE'])
  })
})

describe('the prose of a note', () => {
  it('reads a title, headings, items and links', () => {
    const find = (title: string) => (title === 'Compost' ? 'Beds/Compost.md' : undefined)
    expect(
      readProse('# Garden\n\n## This year\n- [[Compost]] turned\nSee [[Nowhere]].', find),
    ).toEqual([
      { kind: 'title', segments: [{ text: 'Garden' }] },
      { kind: 'heading', segments: [{ text: 'This year' }] },
      {
        kind: 'item',
        segments: [{ text: 'Compost', path: 'Beds/Compost.md' }, { text: ' turned' }],
      },
      { kind: 'text', segments: [{ text: 'See ' }, { text: 'Nowhere' }, { text: '.' }] },
    ])
  })
})
