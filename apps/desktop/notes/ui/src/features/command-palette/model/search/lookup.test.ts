/**
 * The target of a search hit, and where choosing one navigates the user.
 */
import { describe, expect, it } from 'vitest'
import { COMMAND, ROW } from '@/shared/model/command'
import type { SlotCommand } from '@numen/plugin-host'
import {
  createNameItem,
  createResultItem,
  resolveChoice,
  type NameMatch,
  type SearchResult,
  type SearchHit,
} from './lookup'
import type { Words } from './search'

const WORDS: Words = {
  names: 'Names',
  text: 'Text',
  meaning: 'Meaning',
  read: 'Open note',
  readAt: 'Open at this heading',
  readDocument: 'Open the document',
  noneFound: 'Nothing',
  noQuery: 'Search failed',
  creates: 'Create note',
  asChild: 'Create as child',
  asParent: 'Create as parent',
  asJump: 'Create as jump',
}

/** The first action of a note is the id of the editor command that opens it. */
const OPEN_NOTE = COMMAND.openFile

const createName = (overrides: Partial<NameMatch> = {}): NameMatch => ({
  path: 'physics/Ontology.md',
  title: 'Ontology',
  heading: '',
  line: 0,
  at: [],
  type: 'note',
  ...overrides,
})

const createSearchResult = (overrides: Partial<SearchResult> = {}): SearchResult => ({
  path: 'physics/Ontology.md',
  title: 'Ontology',
  isNote: true,
  type: 'note',
  selector: null,
  text: 'what is',
  start: 12,
  length: 4,
  matchLine: 3,
  matchRanges: [],
  ...overrides,
})

/** The fields of a hit, flat: where it is found, the ids of its actions, its type and selector. */
type HitFields = Partial<SearchHit['spot']> &
  Partial<Pick<SearchHit, 'type' | 'selector'>> & { actionIds?: readonly string[] }

const createHit = ({
  actionIds = [OPEN_NOTE],
  type = 'note',
  selector = null,
  ...spot
}: HitFields = {}): SearchHit => ({
  spot: { path: 'physics/Ontology.md', title: 'Ontology', line: -1, start: 0, length: 0, ...spot },
  actionIds,
  type,
  selector,
})

const ATLAS = 'org.example.atlas'

const entry = (
  command: string,
  title: string,
  overrides: Partial<SlotCommand> = {},
): SlotCommand => ({
  kind: 'command',
  key: `${ATLAS}/command/${command}`,
  pluginId: ATLAS,
  command,
  title,
  shortcut: '',
  hasItems: false,
  ...overrides,
})

const SHOW = entry(`${ATLAS}:graph.showNote`, 'Show note in plex')
const OTHER = entry(`${ATLAS}:other.run`, 'Another')
const ENTRIES = [SHOW, OTHER]
const showId = SHOW.command
const otherId = OTHER.command

describe('a note found by its title', () => {
  it('is placed under its path, offers opening it, and is a note', () => {
    const row = createNameItem(createName(), WORDS)

    expect(row.item.id).toBe('physics/Ontology.md')
    expect(row.item.actions).toStrictEqual([{ id: OPEN_NOTE, text: WORDS.read }])
    expect(row.hit).toStrictEqual(createHit({ line: -1 }))
  })

  it('offers opening the note and then each entry in the order it is given', () => {
    const row = createNameItem(createName(), WORDS, ENTRIES)

    expect(row.item.actions).toStrictEqual([
      { id: OPEN_NOTE, text: 'Open note' },
      { id: showId, text: 'Show note in plex' },
      { id: otherId, text: 'Another' },
    ])
    expect(row.hit.actionIds).toStrictEqual([OPEN_NOTE, showId, otherId])
  })
})

describe('a heading found by its name', () => {
  it('is placed under its path and line, offers the note at the heading, and is a note', () => {
    const row = createNameItem(createName({ heading: 'Being', line: 7, type: 'sample' }), WORDS)

    expect(row.item.id).toBe('physics/Ontology.md#7')
    expect(row.item.title).toBe('Being')
    expect(row.item.detail).toBe('Ontology')
    expect(row.item.actions).toStrictEqual([{ id: OPEN_NOTE, text: WORDS.readAt }])
    expect(row.hit).toStrictEqual(createHit({ line: 7, type: 'sample' }))
  })

  it('offers opening the note at the heading and then the entries', () => {
    const row = createNameItem(createName({ heading: 'Polyps', line: 7 }), WORDS, ENTRIES)

    expect(row.item.actions).toStrictEqual([
      { id: OPEN_NOTE, text: 'Open at this heading' },
      { id: showId, text: 'Show note in plex' },
      { id: otherId, text: 'Another' },
    ])
    expect(row.hit.actionIds).toStrictEqual([OPEN_NOTE, showId, otherId])
  })
})

describe('a passage found in a note', () => {
  it('offers the note, and remains at its line', () => {
    const row = createResultItem('text', createSearchResult(), WORDS)

    expect(row.item.id).toBe('text:physics/Ontology.md:12')
    expect(row.item.actions).toStrictEqual([{ id: OPEN_NOTE, text: WORDS.read }])
    expect(row.hit).toStrictEqual(createHit({ line: 3, start: 12, length: 4 }))
  })

  it('offers opening the note and then the entries', () => {
    const row = createResultItem('text', createSearchResult(), WORDS, ENTRIES)

    expect(row.item.actions).toStrictEqual([
      { id: OPEN_NOTE, text: 'Open note' },
      { id: showId, text: 'Show note in plex' },
      { id: otherId, text: 'Another' },
    ])
    expect(row.hit.actionIds).toStrictEqual([OPEN_NOTE, showId, otherId])
  })
})

describe('a passage found in a file that is no note', () => {
  it('offers opening the file at its selector, remains at no line, and is of no note type', () => {
    const row = createResultItem(
      'meaning',
      createSearchResult({ isNote: false, selector: { page: 3 }, title: '', type: 'sample' }),
      WORDS,
    )

    expect(row.item.title).toBe('physics/Ontology.md')
    expect(row.item.actions).toStrictEqual([{ id: ROW.openDocument, text: WORDS.readDocument }])
    expect(row.hit).toStrictEqual(
      createHit({
        title: '',
        line: -1,
        start: 12,
        length: 4,
        actionIds: [ROW.openDocument],
        type: null,
        selector: { page: 3 },
      }),
    )
  })

  it('offers opening the document alone', () => {
    const row = createResultItem(
      'meaning',
      createSearchResult({ isNote: false, selector: { page: 3 }, title: '', type: 'sample' }),
      WORDS,
      ENTRIES,
    )

    expect(row.item.actions).toStrictEqual([{ id: ROW.openDocument, text: 'Open the document' }])
    expect(row.hit.actionIds).toStrictEqual([ROW.openDocument])
  })
})

describe('what choosing an action of an item runs', () => {
  it('is nothing where nothing was found, or the item does not carry that action', () => {
    expect(resolveChoice(undefined, ROW.openDocument)).toBeNull()
    expect(resolveChoice(createHit({ actionIds: [ROW.openDocument] }), 'other')).toBeNull()
  })

  it('is the command that opens the file at the selector of the hit, for a file that is no note', () => {
    const searchHit = createHit({
      type: null,
      actionIds: [ROW.openDocument],
      selector: { t: [12, 14] },
    })

    expect(resolveChoice(searchHit, ROW.openDocument)).toStrictEqual({
      command: 'app:file.open#document',
      over: {
        path: '',
        file: 'physics/Ontology.md',
        title: 'Ontology',
        selector: { t: [12, 14] },
      },
      input: '',
    })
  })

  it('is the command that opens the note at its line, for a note', () => {
    expect(resolveChoice(createHit({ line: 5 }), OPEN_NOTE)).toStrictEqual({
      command: 'app:file.open',
      over: {
        path: 'physics/Ontology.md',
        file: 'physics/Ontology.md',
        title: 'Ontology',
        line: 5,
      },
      input: '',
    })
    expect(resolveChoice(createHit({ line: 0 }), OPEN_NOTE)?.over?.line).toBe(0)
    expect(resolveChoice(createHit({ line: -1 }), OPEN_NOTE)?.over).not.toHaveProperty('line')
  })

  it('is the file with no selector where a file that is no note remains at none', () => {
    const document = createHit({ type: null, actionIds: [ROW.openDocument], line: -1 })

    expect(resolveChoice(document, ROW.openDocument)?.over).toStrictEqual({
      path: '',
      file: 'physics/Ontology.md',
      title: 'Ontology',
    })
  })

  it('defaults the input of a creation action to empty when typed text is omitted', () => {
    const hit = {
      ...createHit({ actionIds: ['app:note.create'] }),
      creationIds: ['app:note.create'],
    }
    expect(resolveChoice(hit, 'app:note.create')).toStrictEqual({
      command: 'app:note.create',
      over: null,
      input: '',
    })
  })

  it('is the command of the entry over the note of the hit', () => {
    expect(
      resolveChoice(createHit({ line: 3, actionIds: [OPEN_NOTE, showId, otherId] }), showId),
    ).toStrictEqual({
      command: SHOW.command,
      over: {
        path: 'physics/Ontology.md',
        file: 'physics/Ontology.md',
        title: 'Ontology',
        line: 3,
      },
      input: '',
    })
  })

  it('is none for an entry of the menu over a hit in a file that is no note', () => {
    expect(
      resolveChoice(
        createHit({ type: null, actionIds: [ROW.openDocument, showId], selector: { page: 3 } }),
        showId,
      ),
    ).toBeNull()
  })
})

describe('an entry that holds values', () => {
  const WITH_VALUES = entry(`${ATLAS}:graph.show`, 'Show', { values: { where: 'plex' } })

  const getActionId = (row: ReturnType<typeof createNameItem>, text: string): string =>
    row.item.actions?.find((one) => one.text === text)?.id ?? ''

  it('gives the values to the choice of its action, and none to the choice of another', () => {
    const multiValues = entry(`${ATLAS}:graph.show`, 'Two', {
      values: { z: 'last', a: 'first' },
    })
    const row = createNameItem(createName(), WORDS, [WITH_VALUES, multiValues, OTHER])

    expect(getActionId(row, 'Show')).toBe(`${ATLAS}:graph.show?where=plex`)
    expect(getActionId(row, 'Two')).toBe(`${ATLAS}:graph.show?a=first&z=last`)
    const choice = resolveChoice(row.hit, getActionId(row, 'Show'))

    expect(choice?.command).toBe(WITH_VALUES.command)
    expect(choice?.values).toStrictEqual({ where: 'plex' })
    expect(resolveChoice(row.hit, OTHER.command)).not.toHaveProperty('values')
  })

  it('keeps the plain open of a note free of the values of an entry for the same command', () => {
    const splitEntry = entry(COMMAND.openFile, 'Open in split', { values: { placement: 'split' } })
    const row = createNameItem(createName(), WORDS, [splitEntry])

    expect(resolveChoice(row.hit, COMMAND.openFile)).not.toHaveProperty('values')
    expect(resolveChoice(row.hit, getActionId(row, 'Open in split'))).toMatchObject({
      command: COMMAND.openFile,
      values: { placement: 'split' },
    })
  })

  it('gives the values to the choice on a passage of a note', () => {
    const row = createResultItem('text', createSearchResult(), WORDS, [WITH_VALUES])

    expect(resolveChoice(row.hit, getActionId(row, 'Show'))?.values).toStrictEqual({
      where: 'plex',
    })
  })

  it('leaves the hit without values where no entry holds any', () => {
    const emptyValues = entry(`${ATLAS}:empty.run`, 'Empty', { values: {} })
    const row = createNameItem(createName(), WORDS, [...ENTRIES, emptyValues])

    expect(getActionId(row, 'Empty')).toBe(`${ATLAS}:empty.run`)
    expect(row.hit).not.toHaveProperty('actionValues')
    expect(row.hit).not.toHaveProperty('actionCommands')
  })
})
