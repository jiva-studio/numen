import { describe, expect, it } from 'vitest'
import { findItems, getChatPreview, getChatTitle, getItemMeta, type HomeItem } from './home'
import { readProse } from './prose'

const ITEMS: readonly HomeItem[] = [
  { path: 'Plans/Seeds 2027.md', title: 'Seeds 2027', folder: 'Plans', kind: 'text' },
  { path: 'Beds/Compost.md', title: 'Compost', folder: 'Beds', kind: 'text' },
  {
    path: 'Plans/seed-catalog.pdf',
    title: 'seed-catalog.pdf',
    folder: 'Plans',
    kind: 'document',
    isAbsent: true,
  },
]

describe('the files of a vault', () => {
  it('are listed by title and found by any part of it', () => {
    expect(findItems(ITEMS, '').map((item) => item.title)).toEqual([
      'Compost',
      'seed-catalog.pdf',
      'Seeds 2027',
    ])
    expect(findItems(ITEMS, ' SEED ').map((item) => item.title)).toEqual([
      'seed-catalog.pdf',
      'Seeds 2027',
    ])
  })

  it('carry their folder, their kind and whether they are on the phone', () => {
    expect(getItemMeta(ITEMS[0]!, 'Garden', 'not downloaded')).toBe('Plans')
    expect(getItemMeta(ITEMS[2]!, 'Garden', 'not downloaded')).toBe('Plans · PDF · not downloaded')
    expect(getItemMeta({ ...ITEMS[1]!, folder: '' }, 'Garden', 'not downloaded')).toBe('Garden')
  })
})

describe('a chat', () => {
  it('is shown by what the agent did last, or what was said last', () => {
    const turns = [
      { isMine: true, text: 'Add peas' },
      { isMine: false, text: '', action: 'Added peas' },
    ]
    expect(getChatPreview({ id: 'a', title: 'Peas', when: 'Now', turns })).toBe('Added peas')
    expect(getChatPreview({ id: 'a', title: 'Peas', when: 'Now', turns: turns.slice(0, 1) })).toBe(
      'Add peas',
    )
  })

  it('is titled by its first message, cut to one row', () => {
    expect(getChatTitle('Peas in March')).toBe('Peas in March')
    expect(getChatTitle('What should I plant along the south fence this spring?')).toBe(
      'What should I plant along the sou…',
    )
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
