/** The keys and default ordering of slot entries. */
import { describe, expect, it } from 'vitest'
import {
  compareText,
  getEntryKey,
  getValuesKey,
  insertSeparators,
  sortSlotEntries,
} from './slotKeys'
import type { DeclaredSlotEntry } from './slotRegistry'

describe('compareText', () => {
  it('orders strings lexicographically and returns 0 for equal strings', () => {
    expect(compareText('a', 'b')).toBe(-1)
    expect(compareText('b', 'a')).toBe(1)
    expect(compareText('a', 'a')).toBe(0)
  })
})

describe('getValuesKey', () => {
  it('sorts value keys lexicographically, joins pairs with &, and encodes undefined as empty', () => {
    expect(getValuesKey(undefined)).toBe('')
    expect(getValuesKey({})).toBe('')
    expect(getValuesKey({ z: '1', a: '2' })).toBe('?a=2&z=1')
    const missing: any = undefined
    expect(getValuesKey({ a: missing })).toBe('?a=')
  })
})

describe('getEntryKey', () => {
  it('builds keys for command, view, and submenu entries and returns undefined for empty entries', () => {
    const commandEntry: DeclaredSlotEntry = {
      pluginId: 'org.example.ledger',
      slot: 'titleBar.commands',
      command: 'open',
      values: { b: '2', a: '1' },
    }
    const viewEntry: DeclaredSlotEntry = {
      pluginId: 'org.example.ledger',
      slot: 'titleBar.status',
      view: 'balance',
    }
    const submenuEntry: DeclaredSlotEntry = {
      pluginId: 'org.example.ledger',
      slot: 'fileTree.context',
      submenu: 'ledger.new',
    }
    const emptyEntry: DeclaredSlotEntry = {
      pluginId: 'org.example.ledger',
      slot: 'titleBar.commands',
    }

    expect(getEntryKey(commandEntry)).toBe(
      'org.example.ledger/command/org.example.ledger:open?a=1&b=2',
    )
    expect(getEntryKey(viewEntry)).toBe('org.example.ledger/view/balance')
    expect(getEntryKey(submenuEntry)).toBe('org.example.ledger/submenu/ledger.new')
    expect(getEntryKey(emptyEntry)).toBeUndefined()
  })
})

describe('sortSlotEntries', () => {
  it('sorts grouped entries before ungrouped entries regardless of input order', () => {
    const grouped: DeclaredSlotEntry = {
      pluginId: 'org.example.z',
      slot: 'titleBar.commands',
      command: 'open',
      group: '1-main',
    }
    const ungrouped: DeclaredSlotEntry = {
      pluginId: 'org.example.a',
      slot: 'titleBar.commands',
      command: 'close',
    }

    expect(sortSlotEntries([grouped, ungrouped], (one) => one)).toStrictEqual([grouped, ungrouped])
    expect(sortSlotEntries([ungrouped, grouped], (one) => one)).toStrictEqual([grouped, ungrouped])
  })

  it('sorts ordered entries before unordered entries regardless of input order', () => {
    const ordered: DeclaredSlotEntry = {
      pluginId: 'org.example.b',
      slot: 'titleBar.commands',
      command: 'ordered',
      order: 5,
    }
    const unorderedA: DeclaredSlotEntry = {
      pluginId: 'org.example.a',
      slot: 'titleBar.commands',
      command: 'unordered-a',
    }
    const unorderedC: DeclaredSlotEntry = {
      pluginId: 'org.example.c',
      slot: 'titleBar.commands',
      command: 'unordered-c',
    }

    expect(sortSlotEntries([unorderedA, ordered, unorderedC], (one) => one)).toStrictEqual([
      ordered,
      unorderedA,
      unorderedC,
    ])
    expect(sortSlotEntries([ordered, unorderedA, unorderedC], (one) => one)).toStrictEqual([
      ordered,
      unorderedA,
      unorderedC,
    ])
  })

  it('falls back to empty string when comparing keyless entries of the same plugin, group, and order', () => {
    const keyless: DeclaredSlotEntry = {
      pluginId: '0.plugin',
      slot: 'titleBar.status',
      group: '1',
      order: 1,
    }
    const withView: DeclaredSlotEntry = {
      pluginId: '0.plugin',
      slot: 'titleBar.status',
      group: '1',
      order: 1,
      view: 'alpha',
    }

    expect(sortSlotEntries([keyless, withView], (one) => one)).toStrictEqual([keyless, withView])
    expect(sortSlotEntries([withView, keyless], (one) => one)).toStrictEqual([keyless, withView])
  })

  it('keeps the earliest-sorting duplicate command, and the first seen when sort keys tie', () => {
    const order1: DeclaredSlotEntry = {
      pluginId: 'org.example.ledger',
      slot: 'titleBar.commands',
      command: 'open',
      order: 1,
      title: 'first',
    }
    const order2: DeclaredSlotEntry = {
      pluginId: 'org.example.ledger',
      slot: 'titleBar.commands',
      command: 'open',
      order: 2,
      title: 'second',
    }
    const tiedFirst: DeclaredSlotEntry = {
      pluginId: 'org.example.ledger',
      slot: 'titleBar.commands',
      command: 'open',
      order: 1,
      title: 'tied-first',
    }
    const tiedSecond: DeclaredSlotEntry = {
      pluginId: 'org.example.ledger',
      slot: 'titleBar.commands',
      command: 'open',
      order: 1,
      title: 'tied-second',
    }

    expect(sortSlotEntries([order2, order1], (one) => one)).toStrictEqual([order1])
    expect(sortSlotEntries([order1, order2], (one) => one)).toStrictEqual([order1])
    expect(sortSlotEntries([tiedFirst, tiedSecond], (one) => one)).toStrictEqual([tiedFirst])
  })
})

describe('insertSeparators', () => {
  it('passes an empty string as the group name when transitioning to an ungrouped entry', () => {
    const separators: string[] = []
    const rows = insertSeparators(
      [
        { id: 'a', group: '1-first' },
        { id: 'b', group: undefined },
      ],
      {
        group: (one) => one.group,
        buildRow: (one) => one.id,
        buildSeparator: (group) => {
          separators.push(group)
          return `|${group}`
        },
      },
    )

    expect(separators).toStrictEqual([''])
    expect(rows).toStrictEqual(['a', '|', 'b'])
  })
})
