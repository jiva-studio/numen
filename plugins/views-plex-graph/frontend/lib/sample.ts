/**
 * The sample plex: a few invented notes with a link of every kind, drawn in the settings in place of the notes of a
 * vault. A note is addressed by its English title.
 */
import { NOTE_TYPE, type LinkDirection } from '@numen/plugin-sdk'
import type { NoteGraph, RelatedNote } from './noteGraph'
import { t } from './t'

const TITLE_KEYS = {
  Home: 'sample.home',
  Garden: 'sample.garden',
  Kitchen: 'sample.kitchen',
  Herbs: 'sample.herbs',
  Roses: 'sample.roses',
  Mint: 'sample.mint',
  Basil: 'sample.basil',
  Seasons: 'sample.seasons',
  Recipes: 'sample.recipes',
  Weather: 'sample.weather',
} as const

type SampleNote = keyof typeof TITLE_KEYS

type SampleLink = readonly [from: SampleNote, to: SampleNote]

/** The note the sample is drawn around first. */
export const SAMPLE_FOCUS = 'Garden'

/** Every link from a parent to its child. */
const CHILD_LINKS: readonly SampleLink[] = [
  ['Home', 'Garden'],
  ['Home', 'Kitchen'],
  ['Garden', 'Herbs'],
  ['Garden', 'Roses'],
  ['Herbs', 'Mint'],
  ['Herbs', 'Basil'],
]

const JUMPS: readonly SampleLink[] = [
  ['Garden', 'Seasons'],
  ['Herbs', 'Recipes'],
]

/** Every link written in the text of a note. */
const REFERENCES: readonly SampleLink[] = [['Garden', 'Weather']]

const listTargets = (links: readonly SampleLink[], path: string): string[] =>
  links.filter(([from]) => from === path).map(([, to]) => to)

const listSources = (links: readonly SampleLink[], path: string): string[] =>
  links.filter(([, to]) => to === path).map(([from]) => from)

const getTitle = (path: string): string => t(TITLE_KEYS[path as SampleNote])

const createRelated =
  (relation: RelatedNote['relation'], direction?: LinkDirection) =>
  (path: string): RelatedNote => ({
    path,
    title: getTitle(path),
    relation,
    type: NOTE_TYPE,
    ...(direction ? { direction } : {}),
  })

const createConnection =
  (role: 'child' | 'jump') =>
  ([first, second]: SampleLink) => ({
    first,
    second,
    role,
    type: '',
    firstSide: null,
    secondSide: null,
  })

/** The notes of the sample related to the note `path`, as a vault answers them. */
export function getSampleNoteGraph(path: string): NoteGraph {
  const parents = listSources(CHILD_LINKS, path)
  const siblings = parents
    .flatMap((parent) => listTargets(CHILD_LINKS, parent))
    .filter((one) => one !== path)
  return {
    focus: { path, title: getTitle(path) },
    focusType: NOTE_TYPE,
    related: [
      ...parents.map(createRelated('parent')),
      ...listTargets(CHILD_LINKS, path).map(createRelated('child')),
      ...siblings.map(createRelated('sibling')),
      ...[...listTargets(JUMPS, path), ...listSources(JUMPS, path)].map(createRelated('jump')),
      ...listTargets(REFERENCES, path).map(createRelated('reference', 'outgoing')),
      ...listSources(REFERENCES, path).map(createRelated('reference', 'incoming')),
    ],
    noteConnections: [
      ...CHILD_LINKS.map(createConnection('child')),
      ...JUMPS.map(createConnection('jump')),
    ],
  }
}
