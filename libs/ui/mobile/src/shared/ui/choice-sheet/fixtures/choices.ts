/** Invented places to choose between. */
import type { SheetSection } from '../ChoiceSheet.types'

export const SECTIONS: readonly SheetSection[] = [
  {
    id: 'here',
    title: 'On this phone',
    choices: [
      {
        id: 'garden',
        name: 'Garden',
        meta: '19 items · synced',
        initial: 'G',
        hue: 4,
        isCurrent: true,
      },
      { id: 'work', name: 'Work', meta: '4 items · synced', initial: 'W', hue: 2 },
    ],
  },
  {
    id: 'away',
    title: 'In the cloud',
    choices: [
      {
        id: 'reading',
        name: 'Reading',
        meta: 'Not on this phone · 212 items',
        initial: 'R',
        hue: 6,
        isAway: true,
      },
    ],
  },
]
