/**
 * The graph of a note as the note service answers it, in the words of the SDK. Moved with `mapNoteGraph` from the
 * editor, which shares it with the phone.
 */
import { describe, expect, it } from 'vitest'
import {
  NOTE_LINK_DIRECTION,
  NOTE_MARKER,
  NOTE_RELATION,
  NOTE_ROLE,
  type NoteLinkDirectionCode,
  type NoteRelationCode,
} from '@numen/core-client'
import { mapNoteGraph } from '.'

interface RelatedWire {
  note?: { path: string; title: string }
  type?: string
  tabKind?: string
  relation: NoteRelationCode
  direction?: NoteLinkDirectionCode
}

/** An answer with the defaults the schema gives a field that is not set. */
const createAnswer = (
  answer: {
    focus?: { path: string; title: string }
    focusType?: string
    focusTabKind?: string
    relatedNotes?: readonly RelatedWire[]
    noteConnections?: Parameters<typeof mapNoteGraph>[0]['noteConnections']
  } = {},
): Parameters<typeof mapNoteGraph>[0] => ({
  focusType: '',
  noteConnections: [],
  ...answer,
  relatedNotes: (answer.relatedNotes ?? []).map((one) => ({ type: '', ...one })),
})

describe('mapNoteGraph', () => {
  it('names an absent focus with empty strings', () => {
    expect(mapNoteGraph(createAnswer())).toEqual({
      focus: { path: '', title: '' },
      focusType: 'note',
      related: [],
      noteConnections: [],
    })
  })

  it('carries the focus, and every related note that has a relation and a note, with their tab kinds', () => {
    const answer = createAnswer({
      focus: { path: 'Cooking.md', title: 'Cooking' },
      focusType: 'sample',
      focusTabKind: 'samples',
      relatedNotes: [
        {
          note: { path: 'Kitchen.md', title: 'Kitchen' },
          type: 'sheet',
          tabKind: 'sheets',
          relation: NOTE_RELATION.PARENT,
        },
        {
          note: { path: 'Pantry.md', title: 'Pantry' },
          relation: NOTE_RELATION.UNSPECIFIED,
        },
        { relation: NOTE_RELATION.CHILD },
      ],
      noteConnections: [
        {
          first: 'Kitchen.md',
          second: 'Cooking.md',
          role: NOTE_ROLE.CHILD,
          firstSide: { label: 'holds', marker: NOTE_MARKER.ARROW, note: '' },
          secondSide: { label: 'part of', marker: NOTE_MARKER.UNSPECIFIED, note: '' },
        },
      ],
    })

    expect(mapNoteGraph(answer)).toEqual({
      focus: { path: 'Cooking.md', title: 'Cooking' },
      focusType: 'sample',
      focusTabKind: 'samples',
      related: [
        {
          path: 'Kitchen.md',
          title: 'Kitchen',
          type: 'sheet',
          tabKind: 'sheets',
          relation: 'parent',
        },
      ],
      noteConnections: [
        {
          first: 'Kitchen.md',
          second: 'Cooking.md',
          role: 'child',
          type: '',
          firstSide: { label: 'holds', marker: 'arrow', note: '' },
          secondSide: { label: 'part of', marker: null, note: '' },
        },
      ],
    })
  })

  it('carries the child of the note in focus, as the plex of the phone draws it', () => {
    const answer = createAnswer({
      focus: { path: 'Cooking.md', title: 'Cooking' },
      relatedNotes: [{ note: { path: 'Bread.md', title: 'Bread' }, relation: NOTE_RELATION.CHILD }],
    })

    expect(mapNoteGraph(answer).related).toEqual([
      { path: 'Bread.md', title: 'Bread', type: 'note', relation: 'child' },
    ])
  })
})

describe('mapNoteGraph references', () => {
  const map = (direction: NoteLinkDirectionCode | undefined) =>
    mapNoteGraph(
      createAnswer({
        focus: { path: 'Cooking.md', title: 'Cooking' },
        relatedNotes: [
          {
            note: { path: 'Salt.md', title: 'Salt' },
            relation: NOTE_RELATION.REFERENCE,
            ...(direction === undefined ? {} : { direction }),
          },
        ],
      }),
    ).related

  it.each(['OUTGOING', 'INCOMING', 'BOTH'] as const)(
    'carries a reference linked %s with that direction',
    (name) => {
      const word = name.toLowerCase()
      expect(map(NOTE_LINK_DIRECTION[name])).toEqual([
        { path: 'Salt.md', title: 'Salt', type: 'note', relation: 'reference', direction: word },
      ])
    },
  )

  it('keeps a reference of no direction, with no direction', () => {
    const [note] = map(NOTE_LINK_DIRECTION.UNSPECIFIED)

    expect(note?.relation).toBe('reference')
    expect(note?.direction).toBeUndefined()
  })

  it('carries no direction on a note that is not a reference', () => {
    const [note] = mapNoteGraph(
      createAnswer({
        focus: { path: 'Cooking.md', title: 'Cooking' },
        relatedNotes: [
          {
            note: { path: 'Kitchen.md', title: 'Kitchen' },
            relation: NOTE_RELATION.PARENT,
            direction: NOTE_LINK_DIRECTION.OUTGOING,
          },
        ],
      }),
    ).related

    expect(note?.direction).toBeUndefined()
  })
})
