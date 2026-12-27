import { describe, expect, it } from 'vitest'
import { createGroup, createItem, SECTIONS } from '../fixtures/items'
import { flatten } from './item'
import { getOptionId, listId, placePalette } from './place'

describe('one list drawn in groups', () => {
  it('gives the drawing the same numbers the keyboard counts in', () => {
    const paletteItems = placePalette(SECTIONS).flatMap((placed) => placed.items)
    const walked = flatten(SECTIONS)

    expect(paletteItems.map((placed) => placed.at)).toEqual(walked.map((_, index) => index))
    expect(paletteItems.map((placed) => placed.item.id)).toEqual(walked.map((p) => p.item.id))
  })

  it('splits every line it draws, so the view works nothing out', () => {
    const placedSections = placePalette([
      createGroup('names', [
        createItem('one', { title: 'Entropy', at: [{ start: 0, end: 3 }], detail: 'in: Ent' }),
      ]),
    ])

    expect(placedSections[0]?.items[0]?.name).toEqual([
      { text: 'Ent', isHit: true },
      { text: 'ropy', isHit: false },
    ])
    expect(placedSections[0]?.items[0]?.detail).toEqual([{ text: 'in: Ent', isHit: false }])
  })

  it('draws no second line for an item that has none', () => {
    expect(placePalette([createGroup('names', [createItem('one')])])[0]?.items[0]?.detail).toEqual(
      [],
    )
  })
})

describe('what the list and its rows are addressed by', () => {
  it('names the list and each row after the id given', () => {
    expect(listId('p1')).toBe('p1-list')
    expect(getOptionId('p1', 3)).toBe('p1-option-3')
  })
})
