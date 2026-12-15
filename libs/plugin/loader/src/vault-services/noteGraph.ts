/**
 * The graph of a note as the note service answers it, in the words of the SDK.
 */
import {
  NOTE_LINK_DIRECTION,
  NOTE_RELATION,
  type NoteLinkDirectionCode,
  type NoteRelationCode,
} from '@numen/core-client'
import type { LinkDirection, NoteGraph, NoteRelation } from '@numen/plugin-sdk'
import { mapConnection, type ConnectionWire } from './relationWords'

/** A note graph as the note service answers it. */
export interface NoteGraphWire {
  readonly focus?: { readonly path: string; readonly title: string } | undefined
  readonly focusType: string
  readonly focusTabKind?: string
  readonly relatedNotes: readonly {
    readonly note?: { readonly path: string; readonly title: string } | undefined
    readonly type: string
    readonly tabKind?: string
    readonly relation: NoteRelationCode
    readonly direction?: NoteLinkDirectionCode
    readonly relatedTo?: string
  }[]
  readonly noteConnections: readonly ConnectionWire[]
}

const relationByWire: Record<NoteRelationCode, NoteRelation | null> = {
  [NOTE_RELATION.UNSPECIFIED]: null,
  [NOTE_RELATION.PARENT]: 'parent',
  [NOTE_RELATION.CHILD]: 'child',
  [NOTE_RELATION.JUMP]: 'jump',
  [NOTE_RELATION.SIBLING]: 'sibling',
  [NOTE_RELATION.REFERENCE]: 'reference',
}

/** Which note wrote a text link. An unspecified one has no direction. */
const directionByWire: Record<NoteLinkDirectionCode, LinkDirection | null> = {
  [NOTE_LINK_DIRECTION.UNSPECIFIED]: null,
  [NOTE_LINK_DIRECTION.OUTGOING]: 'outgoing',
  [NOTE_LINK_DIRECTION.INCOMING]: 'incoming',
  [NOTE_LINK_DIRECTION.BOTH]: 'both',
}

/** A note with no type is a plain note. */
const mapNoteType = (type: string): string => type || 'note'

/** A note graph in the words of the SDK. */
export const mapNoteGraph = (answer: NoteGraphWire): NoteGraph => ({
  focus: { path: answer.focus?.path ?? '', title: answer.focus?.title ?? '' },
  focusType: mapNoteType(answer.focusType),
  ...(answer.focusTabKind ? { focusTabKind: answer.focusTabKind } : {}),
  related: answer.relatedNotes.flatMap((one) => {
    const relation = relationByWire[one.relation] ?? null
    if (relation === null || one.note === undefined) return []
    const direction =
      relation === 'reference' && one.direction !== undefined
        ? (directionByWire[one.direction] ?? null)
        : null
    return [
      {
        path: one.note.path,
        title: one.note.title,
        type: mapNoteType(one.type),
        ...(one.tabKind ? { tabKind: one.tabKind } : {}),
        relation,
        ...(direction === null ? {} : { direction }),
        ...(one.relatedTo ? { relatedTo: one.relatedTo } : {}),
      },
    ]
  }),
  noteConnections: answer.noteConnections.map((one) => mapConnection(one, '')),
})
