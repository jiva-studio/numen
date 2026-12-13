import type { Component, Ref } from 'vue'
import type {
  CommandItem,
  CommandTarget,
  SlotItem,
  Disposable,
  VaultRelations,
} from '@numen/plugin-sdk'
import type { PlexDestination } from '../lib/plexGraph'
import type { PlexLook } from './plexLook'
import type { PlexTabState } from './plexTabState'
import type { PlexWidgetSide } from './plexWidgets'

/** What a plex requests of the relationships between notes. */
export type PlexEditor = Pick<
  VaultRelations,
  'createRelated' | 'join' | 'getNoteConnection' | 'saveNoteConnection' | 'deleteNoteConnection'
>

/** What a plex requests of the relationships between notes, and the roles a new one may take. */
export type PlexRelations = PlexEditor & Pick<VaultRelations, 'roles'>

export interface OpenNoteOptions {
  title?: string
  showing?: PlexDestination
  line?: number
  state?: PlexTabState
}

/** What a plex tab requests of the window: the notes it opens, selects and drags, and the messages it shows. */
export interface PlexWindowDeps {
  readonly isReady: Readonly<Ref<boolean>>
  readonly openingPath: Readonly<Ref<string>>
  readonly dragged: Readonly<Ref<readonly string[]>>
  openNote(path: string, options?: OpenNoteOptions): void
  onSelectPath?(path: string, title?: string, state?: PlexTabState): void
  /** The icon the window draws a type of note with. */
  getNoteIcon(tabKind: string): Component | null
  showMessage(text: string): void
  readOpeningPath(): Promise<string>
}

/** What a plex tab requests for its menu. */
export interface PlexMenuDeps {
  /** The entries of the slot `plexGraph.context` over the note of a node, or over the canvas. */
  getMenuEntries(target: CommandTarget): readonly SlotItem[]
  /** The items a command of the menu offers over the note of a node. */
  listItems(command: string, target: CommandTarget): Promise<readonly CommandItem[]>
  /**
   * Runs a command of the menu over the note of a node; with `itemId`, the item picked. Answers
   * the path of the note it made, empty where none.
   */
  runCommand(
    command: string,
    target: CommandTarget,
    itemId?: string,
    values?: Readonly<Record<string, string>>,
  ): Promise<string>
}

/** Dependencies for plex tab state. */
export interface PlexTabDeps {
  readonly tabId: string
  readonly relations: PlexRelations
  readonly window: PlexWindowDeps
  readonly menu: PlexMenuDeps
  readonly watchWidgets?: (
    side: PlexWidgetSide,
    handler: (entries: readonly SlotItem[]) => void,
  ) => Disposable
  readonly searchNames?: (
    query: string,
    limit?: number,
  ) => Promise<readonly { path: string; title: string }[]>
  readonly look: PlexLook
}
