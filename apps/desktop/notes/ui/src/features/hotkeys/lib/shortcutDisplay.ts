import { getShortcutCap } from '@/shared/model/command'
import type { ShortcutRow } from './shortcutChoices'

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
