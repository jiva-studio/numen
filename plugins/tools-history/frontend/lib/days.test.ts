import { describe, expect, it } from 'vitest'
import type { HistoryChange } from '@numen/plugin-sdk'
import { groupByDay } from './days'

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

const getKeys = (changes: readonly HistoryChange[]) =>
  groupByDay(changes)[0]?.items.map((item) => item.key)

describe('the rows of a day', () => {
  it('joins edits of one file that follow each other', () => {
    expect(getKeys([change(2), change(1)])).toStrictEqual(['2'])
  })

  it('keeps two edits apart with a change of an agent run between them', () => {
    const changes = [change(4, 'run'), change(3), change(2, 'run'), change(1)]

    expect(getKeys(changes)).toStrictEqual(['run', '3', '1'])
  })
})
