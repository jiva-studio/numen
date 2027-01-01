import { parseKey } from '@numen/plugin-host'
import type { Keystroke } from '@numen/ui'
import type { ShortcutRow } from './shortcutChoices'

function getShortcutCap(key: string, isMac: boolean): Keystroke {
  const parsed = parseKey(key)
  if (!parsed) return { icons: [], letter: key }
  const icons: Keystroke['icons'][number][] = []
  if (parsed.ctrl || (parsed.mod && !isMac)) icons.push('control')
  if (parsed.meta || (parsed.mod && isMac)) icons.push('command')
  if (parsed.alt) icons.push('option')
  if (parsed.shift) icons.push('shift')
  return { icons, letter: getLetter(key) }
}

function getLetter(key: string): string {
  const letter = key.split('+').at(-1)?.trim() ?? ''
  return letter.length === 1 ? letter.toUpperCase() : letter
}

export function getShortcutText(key: string, isMac: boolean): string {
  if (!key) return ''
  const { icons, letter } = getShortcutCap(key, isMac)
  const labels = {
    control: 'Ctrl',
    command: isMac ? '⌘' : 'Meta',
    option: 'Alt',
    shift: 'Shift',
    return: 'Enter',
  }
  return [...icons.map((icon) => labels[icon]), letter].join(' + ')
}

function normalize(value: string): string {
  return value.toLowerCase().replaceAll(/\s+/g, '')
}

export function filterShortcuts(rows: readonly ShortcutRow[], query: string, isMac: boolean) {
  const search = normalize(query)
  const visible = rows.filter((row) =>
    [row.title, row.owner, ...row.keys, ...row.keys.map((key) => getShortcutText(key, isMac))].some(
      (item) => normalize(item).includes(search),
    ),
  )
  return visible.map((row) => ({
    id: row.id,
    title: row.title,
    owner: row.owner,
    caps: row.keys.map((key) => ({ key, cap: getShortcutCap(key, isMac) })),
  }))
}

export type ShortcutDisplay = ReturnType<typeof filterShortcuts>[number]
