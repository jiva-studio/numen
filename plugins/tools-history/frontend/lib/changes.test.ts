import { describe, expect, it } from 'vitest'
import type { HistoryChange } from '@numen/plugin-sdk'
import {
  addPlugins,
  describeRunOutcome,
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
  run: '',
  isRunUndone: false,
  ...fields,
})

describe('the rows of the history', () => {
  it('names the person, an agent run and a plugin by its name as the source', () => {
    const items = groupChanges(
      [
        change(3, { caller: 'md.numen.importers.clip', callerName: 'Web clipper' }),
        change(2, { caller: 'md.numen.agents.tools.vault', callerName: 'Vault tools', run: RUN }),
        change(1, {}),
      ],
      FORMAT,
    )

    expect(
      items.map((item) => (item.kind === 'run' ? item.rows[0]?.sourceText : item.row.sourceText)),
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

  it('groups the changes of a run at the place of its newest change', () => {
    const items = groupChanges(
      [
        change(4, { run: RUN, path: 'Garden/Peppers.md' }),
        change(3, {}),
        change(2, { run: RUN, kind: 'create', path: 'Garden/Basil.md' }),
        change(1, { run: '01JRUNOTHER000000000000000' }),
      ],
      FORMAT,
    )

    expect(items.map((item) => item.key)).toStrictEqual([
      `run:${RUN}`,
      'change:3',
      'run:01JRUNOTHER000000000000000',
    ])
    const [run] = items
    expect(run?.kind === 'run' && run.rows.map((row) => row.path)).toStrictEqual([
      'Garden/Peppers.md',
      'Garden/Basil.md',
    ])
  })
})

describe('the source filter', () => {
  it('offers each plugin that made a change outside a run, by its name', () => {
    const plugins = addPlugins(new Map(), [
      change(2, { caller: 'md.numen.importers.clip', callerName: 'Web clipper' }),
      change(1, { caller: 'md.numen.agents.tools.vault', callerName: 'Vault tools', run: RUN }),
    ])

    expect(listSourceChoices(plugins).map((one) => one.text)).toStrictEqual([
      'All sources',
      'You',
      'Agent',
      'Plugins',
      'Web clipper',
    ])
  })

  it('keeps the source and the plugin a choice names', () => {
    expect(parseSourceChoice('plugin:md.numen.importers.clip')).toStrictEqual({
      source: 'plugin',
      caller: 'md.numen.importers.clip',
    })
    expect(parseSourceChoice('agent')).toStrictEqual({ source: 'agent', caller: '' })
    expect(parseSourceChoice('all')).toStrictEqual({ source: 'all', caller: '' })
  })
})

describe('the outcome of an undo of a run', () => {
  it('names the files undone and the files kept', () => {
    expect(describeRunOutcome({ undone: ['Garden/Basil.md'], kept: ['Garden/Peppers.md'] })).toBe(
      'Undone: Garden/Basil.md. Kept, changed since: Garden/Peppers.md',
    )
    expect(describeRunOutcome({ undone: [], kept: [] })).toBe('No changes to undo.')
  })
})
