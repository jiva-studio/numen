import type { NoteConnection, PathRename, RelatedNote } from '@numen/plugin-sdk'
import type { PlexRelation } from './plexGraph'

/** What a note is: a note, or a type a plugin declares. */
export type NoteType = string

/** Focus of a note graph. */
export interface Focus {
  readonly path: string
  readonly title: string
}

/** One note joined to the focus. */
export type { RelatedNote }

/**
 * A note and the notes related to it: the note in focus, the notes joined to it, and the connection of
 * every line drawn between them.
 */
export interface NoteGraph {
  readonly focus: Focus
  readonly focusType: NoteType
  readonly focusTabKind?: string
  readonly related: readonly RelatedNote[]
  readonly noteConnections: readonly NoteConnection[]
}

/** Note relation as stored in the vault. */
export type NoteRelation = PlexRelation

/** A path rename. */
export type { PathRename }

/** The one query a plex makes of the vault: the related notes of a note. */
export interface RelatedNoteQueries {
  listRelatedNotes(paths: readonly string[], depth?: 1 | 2): Promise<readonly NoteGraph[]>
}
