import type { Component } from 'vue'
import { createNamedIcon } from '@numen/ui'

/** The icon of an entry of the vault: a folder open or shut, and a file for anything else. */
export function getEntryIcon(
  entry: { readonly isFolder: boolean } | null,
  isOpen: boolean,
): Component {
  if (!entry?.isFolder) return createNamedIcon('file')
  return createNamedIcon(isOpen ? 'folder-open' : 'folder')
}
