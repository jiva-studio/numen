/** Items and groups to draw a palette from in a test. */
import type { PaletteGroup, PaletteItem } from '../lib/item'

const OPEN = [{ id: 'open', text: 'Open' }]

export const createItem = (id: string, more: Partial<PaletteItem> = {}): PaletteItem => ({
  id,
  title: id,
  actions: OPEN,
  ...more,
})

export const createGroup = (
  id: string,
  items: PaletteItem[],
  more: Partial<PaletteGroup> = {},
): PaletteGroup => ({
  id,
  title: id,
  items,
  ...more,
})

/** Two groups, four items, and one of them not to be landed on. */
export const SECTIONS: PaletteGroup[] = [
  createGroup('names', [createItem('one'), createItem('two')]),
  createGroup('text', [createItem('three', { isDisabled: true }), createItem('four')]),
]
