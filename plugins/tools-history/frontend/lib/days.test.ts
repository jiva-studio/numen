import { describe, expect, it } from 'vitest'
import type { HistoryChange } from '@numen/plugin-sdk'
import { getFileKind, getFilePath, getFilePathBefore, groupByDay } from './days'

const change = (id: number, changeSet = ''): HistoryChange => ({
  id,
  time: new Date(2026, 3, 14, 12, 0).getTime(),
  kind: 'write',
  path: 'Garden/Tomatoes.md',
  pathBefore: '',
  caller: '',
  callerName: '',
  changeSet,
  revertsChangeSet: '',
  isReverted: false,
})

const make = (id: number, fields: Partial<HistoryChange>): HistoryChange => ({
  ...change(id, 'run'),
  ...fields,
})

const getFiles = (changes: readonly HistoryChange[]) =>
  groupByDay(changes)[0]?.items[0]?.files.map((file) => [
    getFileKind(file),
    getFilePathBefore(file),
    getFilePath(file),
  ])

const getKeys = (changes: readonly HistoryChange[]) =>
  groupByDay(changes)[0]?.items.map((item) => item.key)

describe('the rows of a day', () => {
  it('joins edits of one file that follow each other', () => {
    expect(getKeys([change(2), change(1)])).toStrictEqual(['2'])
  })

  it('keeps consecutive edits apart when the author or file differs', () => {
    const plugin = { ...change(2), caller: 'md.numen.importers.clip' }
    const other = { ...change(1), path: 'Garden/Basil.md' }
    expect(getKeys([change(3), plugin, other])).toStrictEqual(['3', '2', '1'])
    expect(getKeys([change(3), other])).toStrictEqual(['3', '1'])
  })

  it('starts a separate row for a move or deletion', () => {
    const move: HistoryChange = { ...change(2), kind: 'move', pathBefore: 'Tomatoes.md' }
    const remove: HistoryChange = { ...change(2), kind: 'remove', pathBefore: 'Garden/Tomatoes.md' }
    expect(getKeys([move, change(1)])).toStrictEqual(['2', '1'])
    expect(getKeys([change(3), move])).toStrictEqual(['3', '2'])
    expect(getKeys([change(3), remove])).toStrictEqual(['3', '2'])
  })

  it('keeps two edits apart with a change of an agent run between them', () => {
    const changes = [change(4, 'run'), change(3), change(2, 'run'), change(1)]

    expect(getKeys(changes)).toStrictEqual(['run', '3', '1'])
  })
})

describe('the files of an agent run', () => {
  it('keeps the original path of a single move and the final path of a single edit', () => {
    expect(
      getFiles([make(2, { kind: 'move', path: 'Beds.md', pathBefore: 'Garden/Beds.md' })]),
    ).toStrictEqual([['move', 'Garden/Beds.md', 'Beds.md']])
    expect(getFiles([make(1, { path: 'Seeds.md', pathBefore: 'Other.md' })])).toStrictEqual([
      ['write', 'Seeds.md', 'Seeds.md'],
    ])
  })

  it('keeps a deletion separate from the edit of another file in the same run', () => {
    const changes = [
      make(2, { path: 'Seeds.md' }),
      make(1, { kind: 'remove', path: '.trash/Beds.md', pathBefore: 'Beds.md' }),
    ]

    expect(getFiles(changes)).toStrictEqual([
      ['write', 'Seeds.md', 'Seeds.md'],
      ['remove', 'Beds.md', 'Beds.md'],
    ])
  })

  it('lists a note that was created, moved and edited once, as created', () => {
    const changes = [
      make(5, { path: 'Garden/Beds.md' }),
      make(4, { kind: 'move', path: 'Garden/Beds.md', pathBefore: 'Beds.md' }),
      make(3, { kind: 'create', path: 'Beds.md' }),
      make(2, { path: 'Garden.md' }),
      make(1, { kind: 'create', path: 'Garden.md' }),
    ]

    expect(getFiles(changes)).toStrictEqual([
      ['create', 'Beds.md', 'Garden/Beds.md'],
      ['create', 'Garden.md', 'Garden.md'],
    ])
  })

  it('names the folder a note was in before its first move', () => {
    const changes = [
      make(4, { path: 'Archive/Beds.md' }),
      make(3, { kind: 'move', path: 'Archive/Beds.md', pathBefore: 'Garden/Beds.md' }),
      make(2, { kind: 'move', path: 'Garden/Beds.md', pathBefore: 'Drafts/Beds.md' }),
      make(1, { path: 'Drafts/Beds.md' }),
    ]

    expect(getFiles(changes)).toStrictEqual([['move', 'Drafts/Beds.md', 'Archive/Beds.md']])
  })

  it('lists a note that was moved away and back as edited', () => {
    const changes = [
      make(2, { kind: 'move', path: 'Beds.md', pathBefore: 'Garden/Beds.md' }),
      make(1, { kind: 'move', path: 'Garden/Beds.md', pathBefore: 'Beds.md' }),
    ]

    expect(getFiles(changes)).toStrictEqual([['write', 'Beds.md', 'Beds.md']])
  })

  it('lists a note that was edited and deleted as deleted', () => {
    const changes = [
      make(2, { kind: 'remove', path: '.trash/Beds.md', pathBefore: 'Beds.md' }),
      make(1, { path: 'Beds.md' }),
    ]

    expect(getFiles(changes)).toStrictEqual([['remove', 'Beds.md', 'Beds.md']])
  })

  it('keeps a new note apart from the one moved from its path', () => {
    const changes = [
      make(2, { kind: 'create', path: 'Beds.md' }),
      make(1, { kind: 'move', path: 'Garden/Beds.md', pathBefore: 'Beds.md' }),
    ]

    expect(getFiles(changes)).toStrictEqual([
      ['create', 'Beds.md', 'Beds.md'],
      ['move', 'Beds.md', 'Garden/Beds.md'],
    ])
  })
})
