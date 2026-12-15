import type { Component } from 'vue'
import { createNamedIcon, getCurrentDate } from '@numen/ui'

/** The icon of an entry of the vault: a folder open or shut, and a file for anything else. */
export function getEntryIcon(entry: { readonly isFolder: boolean } | null, isOpen: boolean): Component {
  if (!entry?.isFolder) return createNamedIcon('file')
  return createNamedIcon(isOpen ? 'folder-open' : 'folder')
}

/** The current day as the local calendar writes it, `YYYY-MM-DD`. */
export function getToday(): string {
  const date = getCurrentDate()
  return [date.getFullYear(), date.getMonth() + 1, date.getDate()]
    .map((part) => String(part).padStart(2, '0'))
    .join('-')
}
