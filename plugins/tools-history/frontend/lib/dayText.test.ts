import { afterEach, describe, expect, it, vi } from 'vitest'
import type { HistoryChange } from '@numen/plugin-sdk'
import { formatDay, getFileMeta, getRunTitle, getTitle } from './dayText'

const change: HistoryChange = {
  id: 1,
  time: new Date(2026, 3, 14, 12).getTime(),
  kind: 'write',
  path: 'Garden/Tomatoes.md',
  pathBefore: '',
  caller: '',
  callerName: '',
  changeSet: '',
  revertsChangeSet: '',
  isReverted: false,
}

afterEach(() => {
  vi.unstubAllEnvs()
})

describe('the name of a day', () => {
  it('includes the year only for days outside the current year', () => {
    const now = new Date(2026, 3, 14, 12).getTime()
    const thisYear = formatDay(new Date(2026, 3, 12).getTime(), now, 'en-GB')
    const lastYear = formatDay(new Date(2025, 3, 12).getTime(), now, 'en-GB')
    expect(thisYear).toContain('12 April')
    expect(thisYear).not.toContain('2026')
    expect(lastYear).toContain('12 April 2025')
  })

  it('is Yesterday for the day before one that starts without a midnight', () => {
    vi.stubEnv('TZ', 'America/Havana')
    const now = new Date(2027, 2, 14, 12, 0).getTime()
    const start = new Date(2027, 2, 13).setHours(0, 0, 0, 0)

    expect(formatDay(start, now, 'en')).toBe('Yesterday')
  })
})

describe('the phone history rows', () => {
  it('names the previous file for a rename and the previous folder for a move', () => {
    const rename: HistoryChange = { ...change, kind: 'move', pathBefore: 'Garden/Seeds.md' }
    const move = { ...rename, pathBefore: 'Drafts/Seeds.md' }
    expect(getTitle({ change: rename, first: rename })).toBe('Tomatoes')
    expect(getFileMeta({ change: rename, first: rename })).toBe('Renamed from Seeds')
    expect(getFileMeta({ change: move, first: move })).toBe('Moved from Drafts')
  })

  it('shows the plugin name only outside an agent run', () => {
    const plugin = { ...change, caller: 'clip', callerName: 'Web clipper' }
    const run = { ...plugin, changeSet: 'run' }
    expect(getFileMeta({ change: plugin, first: plugin })).toBe('Edited · Web clipper')
    expect(getFileMeta({ change: run, first: run })).toBe('Edited')
    expect(getFileMeta({ change, first: change })).toBe('Edited')
  })

  it('names an undo by the change set it reverses', () => {
    const undo = { ...change, changeSet: 'undo', revertsChangeSet: 'run' }
    const files = [{ change: undo, first: undo }]
    expect(getRunTitle({ key: 'undo', isSet: true, files })).toBe('Undo, 1 file')
  })

  it('keeps an extension that only starts with md and names a regular run', () => {
    const file = { ...change, path: 'Garden/Beds.mdx', changeSet: 'run' }
    const row = { change: file, first: file }
    expect(getTitle(row)).toBe('Beds.mdx')
    expect(getRunTitle({ key: 'run', isSet: true, files: [row] })).toBe('Numen changed 1 file')
  })
})
