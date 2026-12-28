/** A tab kind: the state its tabs hold, and the operations a kind may request from the window. */
import type { Component } from 'vue'
import type { Result } from '@numen/result'
import type { JsonValue, Selector, TabPlacement, TextRange } from '@numen/plugin-sdk'

/**
 * Opens a file in its reader, at the location the selector names, with the ranges of its text
 * version highlighted; the reader scrolls to the first range.
 */
export type SourceReader = (
  path: string,
  selector: Selector | null,
  ranges?: readonly TextRange[] | null,
) => void

/**
 * The target of a command issued against one tab: the note the tab represents,
 * and the file a run is issued against. A kind with neither returns an empty target.
 */
interface TabTarget {
  readonly path?: string
  readonly title?: string
  readonly file?: string
}

/**
 * The file one tab shows, and the JSON of the place its reader last reported, as reported to an agent
 * acting on the user's behalf. The place is left out where the reader reported none.
 */
export interface OpenTab {
  readonly path: string
  readonly place?: string
}

/** How a kind is drawn in the window: icon, place, mark, and the tab coming into view. */
export interface TabKindDisplay<TabState> {
  /** The tab became visible, so its content can be measured. */
  onShow?(state: TabState, id: string): void
  /** The one word the tab carries beside its title, or nothing. */
  getMark?(state: TabState): string | undefined
  readonly icon?: Component
  readonly placement?: TabPlacement
  readonly isTool?: boolean
}

/** What a kind receives from the window and the user: closing, text and key presses. */
export interface TabKindEvents<TabState> {
  /**
   * The person closes the tab. The kind writes what is unsaved and answers whether the tab may
   * close; the window keeps the tab open with its text where it answers false.
   */
  onClose?(state: TabState, id: string): Promise<boolean>
  /** The file of the tab was moved to the trash: what it holds is released and nothing is written. */
  onDiscard?(state: TabState, id: string): void
  /**
   * The window is closing, and nothing this tab holds outlives it. A kind that
   * omits this hook releases its state the same way as a tab close.
   */
  onDestroy?(state: TabState, id: string): void
  /** Writes what the tab holds out to its file; answers once nothing is on its way. */
  flushPending?(state: TabState): Promise<void>
  /** The tab is handed text meant for it, such as a question the window puts to it. */
  receiveText?(state: TabState, text: string): void
  /**
   * A key press while one of its tabs is focused. Returns whether the tab
   * handled it. Several panes are visible at once, so the tab offered the key
   * is the one in the focused pane, followed by the other visible tabs.
   */
  onKeyPress?(state: TabState, event: KeyboardEvent): boolean
  isAsking?(state: TabState): boolean
}

/** What a kind's tabs stand on: how they are found again, saved, moved and commanded. */
export interface TabKindAddress<TabState> {
  /**
   * The JSON value kept with the tab across restarts and passed back to open
   * as `saved`. A kind that declares none opens its tabs again on their path.
   */
  getState?(state: TabState): JsonValue | undefined
  /**
   * The identity a tab of this kind takes from what it opens on. A kind that
   * declares one has a tab per thing, so the same thing opened twice is the
   * tab it already has.
   */
  getIdentity?(targetPath: string): string
  /** The address of a tab that holds no file. Opening the kind at the address shows this tab. */
  getAddress?(state: TabState): string
  /**
   * Whether a tab of this kind can show the path. A kind that declares it can
   * be linked, and its tabs follow the paths it accepts.
   */
  canShow?(path: string): boolean
  /**
   * The tab moves to a path it accepts. A kind that declares none has its tab
   * opened again on the path, under the same id.
   */
  navigate?(state: TabState, path: string, title: string): void | Promise<void>
  /** The target of a command issued against one of its tabs. */
  getTarget?(state: TabState): TabTarget
  getOpenTab?(state: TabState): OpenTab
  /** A file made in a folder under a name, as the file this kind edits. */
  createFile?(folder: string, name: string): Promise<Result<{ path: string }, string>>
}

/** A tab kind: its identity, what it opens and draws, and the parts that say how its tabs behave. */
export interface TabKind<TabState, K extends string = string> {
  readonly kind: K
  readonly pluginId?: string
  /**
   * What one of its tabs holds, made as the tab opens on what it was given.
   * It is made at once, so whatever it watches is caught by the tab's scope
   * and release with the tab.
   */
  open(targetPath: string, id: string, saved?: JsonValue): TabState
  readonly pane: Component
  /** The title of the tab, derived from its current state. */
  getTitle?(state: TabState): string
  readonly display?: TabKindDisplay<TabState>
  readonly events?: TabKindEvents<TabState>
  readonly address?: TabKindAddress<TabState>
}

/**
 * A kind as the window stores it. The state of its tabs is private to the kind,
 * and the window passes it back to the kind unchanged.
 */
export type AnyTabKind = TabKind<object>

export function getReaderKindId(id: string): string {
  return id.startsWith('reader:') ? id : `reader:${id}`
}
