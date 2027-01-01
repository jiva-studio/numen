import {
  getKeybindingId,
  getPhysicalChord,
  parseKey,
  type UserKeybinding,
} from '@numen/plugin-host'
import type { JsonObject, JsonValue } from '@/shared/api/json'
import type { ShortcutEntry } from './shortcutEntries'

export interface ShortcutRow extends ShortcutEntry {
  readonly keys: readonly string[]
  readonly isChanged: boolean
}

const isRecord = (value: JsonValue | undefined): value is JsonObject =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

export function readChoices(value: JsonValue | undefined): readonly UserKeybinding[] {
  if (!Array.isArray(value)) return []
  return value.flatMap((item: JsonValue) => {
    if (!isRecord(item)) return []
    const { owner, command, key, values, when } = item
    if (typeof owner !== 'string' || typeof command !== 'string' || typeof key !== 'string')
      return []
    if (key && !parseKey(key)) return []
    if (when !== undefined && typeof when !== 'string') return []
    if (values !== undefined && !isRecord(values)) return []
    const args: Record<string, string> = {}
    for (const [name, arg] of Object.entries(values ?? {})) {
      if (typeof arg !== 'string') return []
      args[name] = arg
    }
    return [{ owner, command, key, ...(when ? { when } : {}), ...(values ? { values: args } : {}) }]
  })
}

export function getChord(key: string, isMac: boolean): string {
  const parsed = parseKey(key)
  return parsed ? getPhysicalChord(parsed, isMac) : ''
}

function getAssignment(key: string, when: string | undefined, isMac: boolean): string {
  return JSON.stringify([getChord(key, isMac), when ?? ''])
}

export function getRows(
  entries: readonly ShortcutEntry[],
  choices: readonly UserKeybinding[],
  isMac: boolean,
): readonly ShortcutRow[] {
  const assigned = new Map(choices.map((one) => [getKeybindingId(one), one]))
  const taken = new Set(
    choices.filter((one) => one.key).map((one) => getAssignment(one.key, one.when, isMac)),
  )
  return entries.map((entry) => {
    const choice = assigned.get(entry.id)
    const keys = choice
      ? choice.key
        ? [choice.key]
        : []
      : entry.defaults.filter((key) => !taken.has(getAssignment(key, entry.source.when, isMac)))
    return {
      ...entry,
      keys,
      isChanged: choice !== undefined || keys.length !== entry.defaults.length,
    }
  })
}

export function getConflicts(
  rows: readonly ShortcutRow[],
  selected: ShortcutEntry,
  key: string,
  isMac: boolean,
): readonly ShortcutRow[] {
  const chord = getChord(key, isMac)
  return rows.filter(
    (one) => one.id !== selected.id && one.keys.some((other) => getChord(other, isMac) === chord),
  )
}

/** A reassignment takes the chosen chord from all of the rows that display it. */
export function assignShortcut(
  choices: readonly UserKeybinding[],
  entry: ShortcutEntry,
  key: string,
  isMac: boolean,
): readonly UserKeybinding[] {
  const chord = getAssignment(key, entry.source.when, isMac)
  const others = choices.filter((one) => getKeybindingId(one) !== entry.id)
  const remaining = others.map((one) =>
    getAssignment(one.key, one.when, isMac) === chord ? { ...one, key: '' } : one,
  )
  return [{ ...entry.source, key }, ...remaining]
}

export function resetShortcut(
  choices: readonly UserKeybinding[],
  entry: ShortcutEntry,
  isMac: boolean,
): readonly UserKeybinding[] {
  const defaults = new Set(
    entry.defaults.map((key) => getAssignment(key, entry.source.when, isMac)),
  )
  return choices.filter(
    (one) =>
      getKeybindingId(one) !== entry.id && !defaults.has(getAssignment(one.key, one.when, isMac)),
  )
}
