/**
 * Two vaults made up for the phone screen: a garden and some work. Each file has its prose, and the notes it is a
 * child of, the children it has, and the notes it jumps to, which the plex draws.
 */
import type { SheetSection } from '@numen/mobile-ui'
import type { HomeItem, HomeVault } from '@/pages/home'

/** A file of a made-up vault and the notes it is joined to. */
interface Entry extends HomeItem {
  readonly parents?: readonly string[]
  readonly children?: readonly string[]
  readonly jumps?: readonly string[]
}

const createFiller = (title: string): Entry => ({
  path: `Beds/${title}.md`,
  title,
  folder: 'Beds',
  kind: 'text',
  body: `# ${title}\nNotes on ${title.toLowerCase()}.`,
})

const GARDEN_ENTRIES: readonly Entry[] = [
  {
    path: 'Garden.md',
    title: 'Garden',
    folder: '',
    kind: 'text',
    children: [
      'Beds/Tomatoes.md',
      'Beds/Compost.md',
      'Plans/Seeds 2027.md',
      'Plans/Watering schedule.md',
    ],
    jumps: ['Recipes.md'],
    body: '# Garden\nThe beds behind the house and what grows in them.\n## This year\n- [[Tomatoes]] in the south bed\n- [[Compost]] turned every two weeks\n- Order from [[Seeds 2027]] before March\n## See also\n[[Recipes]] for what to do with the harvest.',
  },
  {
    path: 'Beds/Tomatoes.md',
    title: 'Tomatoes',
    folder: 'Beds',
    kind: 'text',
    parents: ['Garden.md'],
    children: ['Kitchen/Tomato sauce.md', 'Beds/south-bed.jpg'],
    jumps: ['Plans/Watering schedule.md'],
    body: '# Tomatoes\nSan Marzano and Black Krim, eight plants each.\n## Notes\n- Stake them in June\n- Water at the root, see [[Watering schedule]]\n- Most of the harvest goes to [[Tomato sauce]]',
  },
  {
    path: 'Beds/Compost.md',
    title: 'Compost',
    folder: 'Beds',
    kind: 'text',
    parents: ['Garden.md'],
    body: '# Compost\nTwo bins: one filling, one resting.\n- Green and brown in equal parts\n- Turn every two weeks',
  },
  {
    path: 'Plans/Seeds 2027.md',
    title: 'Seeds 2027',
    folder: 'Plans',
    kind: 'text',
    parents: ['Garden.md'],
    children: ['Plans/seed-catalog.pdf'],
    body: '# Seeds 2027\n- Black Krim tomato\n- Lacinato kale\n- Sugar snap peas\nPrices are in the catalog PDF.',
  },
  {
    path: 'Plans/Watering schedule.md',
    title: 'Watering schedule',
    folder: 'Plans',
    kind: 'text',
    parents: ['Garden.md'],
    jumps: ['Beds/Tomatoes.md'],
    body: '# Watering schedule\n- Morning, before 9\n- Twice a week in May, every day in July',
  },
  {
    path: 'Recipes.md',
    title: 'Recipes',
    folder: '',
    kind: 'text',
    children: ['Kitchen/Tomato sauce.md'],
    jumps: ['Garden.md'],
    body: '# Recipes\n- [[Tomato sauce]]',
  },
  {
    path: 'Kitchen/Tomato sauce.md',
    title: 'Tomato sauce',
    folder: 'Kitchen',
    kind: 'text',
    parents: ['Beds/Tomatoes.md', 'Recipes.md'],
    children: ['Kitchen/grandma-sauce.m4a'],
    body: '# Tomato sauce\nRoast the [[Tomatoes]] with garlic for 40 minutes, then pass them through a food mill.',
  },
  {
    path: 'Plans/seed-catalog.pdf',
    title: 'seed-catalog.pdf',
    folder: 'Plans',
    kind: 'document',
    isAbsent: true,
    parents: ['Plans/Seeds 2027.md'],
  },
  {
    path: 'Beds/south-bed.jpg',
    title: 'south-bed.jpg',
    folder: 'Beds',
    kind: 'image',
    parents: ['Beds/Tomatoes.md'],
  },
  {
    path: 'Kitchen/grandma-sauce.m4a',
    title: 'grandma-sauce.m4a',
    folder: 'Kitchen',
    kind: 'audio',
    isAbsent: true,
    parents: ['Kitchen/Tomato sauce.md'],
  },
  ...[
    'Apple tree',
    'Beans',
    'Fertilizer',
    'Harvest log',
    'Kale',
    'Mulch',
    'Peas',
    'Pests',
    'Raspberries',
    'Zucchini',
  ].map(createFiller),
]

const WORK_ENTRIES: readonly Entry[] = [
  {
    path: 'Work.md',
    title: 'Work',
    folder: '',
    kind: 'text',
    children: ['Projects/Launch plan.md', 'Team/Hiring.md'],
    body: '# Work\n- [[Launch plan]]\n- [[Hiring]]',
  },
  {
    path: 'Projects/Launch plan.md',
    title: 'Launch plan',
    folder: 'Projects',
    kind: 'text',
    parents: ['Work.md'],
    children: ['Projects/launch-deck.pdf'],
    jumps: ['Team/Hiring.md'],
    body: '# Launch plan\n- Beta in February\n- Talk to [[Hiring]] about support',
  },
  {
    path: 'Team/Hiring.md',
    title: 'Hiring',
    folder: 'Team',
    kind: 'text',
    parents: ['Work.md'],
    jumps: ['Projects/Launch plan.md'],
    body: '# Hiring\n- One support engineer',
  },
  {
    path: 'Projects/launch-deck.pdf',
    title: 'launch-deck.pdf',
    folder: 'Projects',
    kind: 'document',
    parents: ['Projects/Launch plan.md'],
  },
]

/** A made-up vault, the note its plex opens on, and the notes each file is joined to. */
export interface StoryVault extends HomeVault {
  readonly home: string
  readonly entries: readonly Entry[]
}

export const GARDEN: StoryVault = {
  id: 'garden',
  name: 'Garden',
  initial: 'G',
  hue: 4,
  home: 'Garden.md',
  items: GARDEN_ENTRIES,
  entries: GARDEN_ENTRIES,
}
export const WORK: StoryVault = {
  id: 'work',
  name: 'Work',
  initial: 'W',
  hue: 6,
  home: 'Work.md',
  items: WORK_ENTRIES,
  entries: WORK_ENTRIES,
}

export const VAULTS: Readonly<Record<string, StoryVault>> = { garden: GARDEN, work: WORK }

/** The vaults the sheet offers, with `current` marked: the two on the phone and one in Numen Sync. */
export function getVaultSections(current: string): readonly SheetSection[] {
  const meta = (vault: StoryVault) => `${vault.items.length} items · synced`
  return [
    {
      id: 'phone',
      title: 'On this phone',
      choices: [GARDEN, WORK].map((vault) => ({
        id: vault.id,
        name: vault.name,
        meta: meta(vault),
        initial: vault.initial,
        hue: vault.hue,
        isCurrent: vault.id === current,
      })),
    },
    {
      id: 'sync',
      title: 'In Numen Sync',
      choices: [
        {
          id: 'reading',
          name: 'Reading',
          meta: 'Not on this phone · 212 notes',
          initial: 'R',
          hue: 2,
          isAway: true,
        },
      ],
    },
  ]
}
