import type { Component } from 'vue'
import { Cloud, File, Undo2 } from '@lucide/vue'
import { createNamedIcon } from '@numen/ui'
import { getNoteIcon } from '@/entities/note'
import { findCloudRemoteId } from '@/entities/vault'
import { findIcon } from '@/shared/model/command'
import { KEEP_SUFFIX } from './view/stepGroups'
import type { Commands } from './palette/palette'
import type { SearchState } from './search/search'

/** What the window knows of the icons of the rows: of the files a search turns up and of the notes. */
export interface RowIconLookups {
  /** The icon of the reader that opens a non-note file, or undefined when none does. */
  findFileIcon?(this: void, path: string): Component | undefined
  /** The icon of the tab kind that opens a note, or undefined when it has none. */
  findKindIcon?(this: void, tabKind: string): Component | undefined
}

type KindIconLookup = (tabKind: string) => Component | undefined

const findMarkIcon = (id: string): Component | undefined => {
  if (id.endsWith(KEEP_SUFFIX)) return Undo2
  return findCloudRemoteId(id) ? Cloud : undefined
}

function findPaletteIcon(id: string, commands: Commands, findKindIcon: KindIconLookup) {
  const picked = commands.view.findTabKind(id)
  return picked === null
    ? (commands.view.findCommandIcon(id) ?? findIcon(id) ?? commands.view.findItemIcon())
    : getNoteIcon(picked, findKindIcon)
}

/** The emoji a row draws in place of an icon: the one a vault of the step that opens a vault starts its name with. */
export function findRowEmoji(id: string, commands: Commands): string {
  return commands.palette.open.value ? commands.view.findItemEmoji(id) : ''
}

export function findRowIcon(
  id: string,
  commands: Commands,
  search: SearchState,
  lookups: RowIconLookups = {},
) {
  const findKindIcon: KindIconLookup = (tabKind) => lookups.findKindIcon?.(tabKind)
  const mark = findMarkIcon(id)
  if (mark) return mark
  if (commands.palette.open.value) return findPaletteIcon(id, commands, findKindIcon)
  const tabKind = search.reads.findTabKind(id)
  if (tabKind !== null) return getNoteIcon(tabKind, findKindIcon)
  const file = search.reads.findHitFile(id)
  return file ? (lookups.findFileIcon?.(file) ?? File) : null
}

/** The icon a question of a plugin names for one of its options, or null when it names none. */
export const findOptionIcon = (
  icons: ReadonlyMap<string, string>,
  id: string,
): Component | null => {
  const name = icons.get(id)
  return name ? createNamedIcon(name) : null
}
