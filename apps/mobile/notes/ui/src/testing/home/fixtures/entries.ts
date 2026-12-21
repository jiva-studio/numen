/** The shapes of the files of a made-up vault, and the two ways to write one down. */
import type { RowKind } from '@numen/mobile-ui'

/**
 * A file of a made-up vault: its prose when it is a note, the tags of its frontmatter, the notes it is joined to, and
 * the label it writes on its link to another note, by that note's path.
 */
export interface Entry {
  readonly path: string
  readonly title: string
  readonly folder: string
  readonly kind: RowKind
  readonly isAbsent?: boolean
  readonly body?: string
  readonly tags?: readonly string[]
  readonly parents?: readonly string[]
  readonly children?: readonly string[]
  readonly jumps?: readonly string[]
  readonly labels?: Readonly<Record<string, string>>
}

type Links = Pick<Entry, 'parents' | 'children' | 'jumps' | 'labels' | 'tags' | 'isAbsent'>

const getName = (path: string): string => path.slice(path.lastIndexOf('/') + 1)
const getFolder = (path: string): string => path.slice(0, Math.max(path.lastIndexOf('/'), 0))

/** A note at `path`, titled by its file name, with its lines of Markdown below the frontmatter. */
export const createNote = (path: string, lines: readonly string[], links: Links = {}): Entry => ({
  path,
  title: getName(path).replace(/\.md$/u, ''),
  folder: getFolder(path),
  kind: 'text',
  body: lines.join('\n'),
  ...links,
})

/** A file other than a note at `path`. */
export const createFile = (path: string, kind: RowKind, links: Links = {}): Entry => ({
  path,
  title: getName(path),
  folder: getFolder(path),
  kind,
  ...links,
})
