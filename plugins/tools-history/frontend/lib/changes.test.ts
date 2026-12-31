import { describe, expect, it } from 'vitest'
import type { HistoryChange } from '@numen/plugin-sdk'
import {
  addPlugins,
  describeSetOutcome,
  groupChanges,
  listSourceChoices,
  parseSourceChoice,
} from './changes'

const FORMAT = { locale: 'en-GB', timeZone: 'UTC' }
const AT = Date.UTC(2026, 3, 14, 9, 30)
const RUN = '01JRUNTOMATO00000000000000'

const change = (id: number, fields: Partial<HistoryChange>): HistoryChange => ({
  id,
  time: AT + id * 60_000,
  kind: 'write',
  path: 'Garden/Tomatoes.md',
  pathBefore: '',
  caller: '',
  callerName: '',
  changeSet: '',
  revertsChangeSet: '',
  isReverted: false,
  ...fields,
})

describe('the rows of the history', () => {
  it('names the person, an agent run and a plugin by its name as the source', () => {
    const items = groupChanges(
      [
        change(3, { caller: 'md.numen.importers.clip', callerName: 'Web clipper' }),
        change(2, {
          caller: 'md.numen.agents.tools.vault',
          callerName: 'Vault tools',
          changeSet: RUN,
        }),
        change(1, {}),
      ],
      FORMAT,
    )

    expect(
      items.map((item) =>
        item.kind === 'changeSet' ? item.rows[0]?.sourceText : item.row.sourceText,
      ),
    ).toStrictEqual(['Web clipper', 'Agent', 'You'])
  })

  it('shows the time, the action and where a moved file was', () => {
    const [item] = groupChanges(
      [change(1, { kind: 'move', path: 'Beds/Tomatoes.md', pathBefore: 'Garden/Tomatoes.md' })],
      FORMAT,
    )

    expect(item?.kind === 'change' && item.row).toStrictEqual({
      id: 1,
      timeText: '14 Apr 2026, 09:31',
      path: 'Beds/Tomatoes.md',
      pathBefore: 'Garden/Tomatoes.md',
      actionText: 'Moved',
      sourceText: 'You',
    })
  })

  it('shows the id of an unnamed plugin and omits a repeated path', () => {
    const [item] = groupChanges(
      [change(1, { caller: 'md.numen.importers.clip', pathBefore: 'Garden/Tomatoes.md' })],
      FORMAT,
    )

    expect(item?.kind === 'change' && item.row).toMatchObject({
      sourceText: 'md.numen.importers.clip',
      pathBefore: '',
    })
  })

  it('groups the changes of a run at the place of its newest change', () => {
    const items = groupChanges(
      [
        change(4, { changeSet: RUN, path: 'Garden/Peppers.md' }),
        change(3, {}),
        change(2, { changeSet: RUN, kind: 'create', path: 'Garden/Basil.md' }),
        change(1, { changeSet: '01JRUNOTHER000000000000000' }),
      ],
      FORMAT,
    )

    expect(items.map((item) => item.key)).toStrictEqual([
      `set:${RUN}`,
      'change:3',
      'set:01JRUNOTHER000000000000000',
    ])
    const [run] = items
    expect(run?.kind === 'changeSet' && run.rows.map((row) => row.path)).toStrictEqual([
      'Garden/Peppers.md',
      'Garden/Basil.md',
    ])
  })
})

describe('the source filter', () => {
  it('offers each plugin that made a change outside a run, by its name', () => {
    const plugins = addPlugins(new Map(), [
      change(2, { caller: 'md.numen.importers.clip', callerName: 'Web clipper' }),
      change(1, {
        caller: 'md.numen.agents.tools.vault',
        callerName: 'Vault tools',
        changeSet: RUN,
      }),
      change(3, {}),
      change(4, { caller: 'md.numen.importers.pdf' }),
    ])

    expect(listSourceChoices(plugins)).toStrictEqual([
      { id: 'all', text: 'All sources' },
      { id: 'person', text: 'You' },
      { id: 'agent', text: 'Agent' },
      { id: 'plugin', text: 'Plugins' },
      { id: 'plugin:md.numen.importers.clip', text: 'Web clipper' },
      { id: 'plugin:md.numen.importers.pdf', text: 'md.numen.importers.pdf' },
    ])
  })

  it('keeps the source and the plugin a choice names', () => {
    expect(parseSourceChoice('plugin:md.numen.importers.clip')).toStrictEqual({
      source: 'plugin',
      caller: 'md.numen.importers.clip',
    })
    expect(parseSourceChoice('agent')).toStrictEqual({ source: 'agent', caller: '' })
    expect(parseSourceChoice('plugin')).toStrictEqual({ source: 'plugin', caller: '' })
    expect(parseSourceChoice('person')).toStrictEqual({ source: 'person', caller: '' })
    expect(parseSourceChoice('unknown')).toStrictEqual({ source: 'all', caller: '' })
    expect(parseSourceChoice('all')).toStrictEqual({ source: 'all', caller: '' })
  })
})

describe('the outcome of an undo of a run', () => {
  it('names the files undone and the files kept', () => {
    expect(describeSetOutcome({ undone: ['Garden/Basil.md'], kept: ['Garden/Peppers.md'] })).toBe(
      'Undone: Garden/Basil.md. Kept, changed since: Garden/Peppers.md',
    )
    expect(describeSetOutcome({ undone: [], kept: [] })).toBe('No changes to undo.')
  })

  it('lists every file when only one outcome applies', () => {
    const paths = ['Garden/Basil.md', 'Garden/Peppers.md']
    expect(describeSetOutcome({ undone: paths, kept: [] })).toBe(
      'Undone: Garden/Basil.md, Garden/Peppers.md',
    )
    expect(describeSetOutcome({ undone: [], kept: paths })).toBe(
      'Kept, changed since: Garden/Basil.md, Garden/Peppers.md',
    )
  })
})
