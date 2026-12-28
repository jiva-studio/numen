import type { Result } from '@numen/result'
import type { Component } from 'vue'
import type { JsonValue } from './json'

// TabTarget identifies the tab a command applies to.
export interface TabTarget {
  readonly path?: string
  readonly title?: string
  readonly file?: string
}

// TabPlacement is where a tab of a kind opens in a window that starts with nothing to restore.
export interface TabPlacement {
  readonly pane: 'main' | 'aside'
  readonly order: number
}

// TabKindIdentity names a tab kind and the tab an opened path resolves to.
export interface TabKindIdentity<State extends object = object> {
  kind: string
  // The identity a tab takes from what it opens on: the same `at` opened twice is one tab.
  getIdentity?(this: void, targetPath: string): string
  // The address of a tab that holds no file, such as a chat. Opening the kind at the address shows this tab.
  getAddress?(this: void, state: State): string
  // The title of one tab. A tab of a kind that declares none has the title of the kind in the manifest.
  getTitle?(this: void, state: State): string
}

// TabKindPresentation is how the tabs of a kind look and where they open.
export interface TabKindPresentation<State extends object = object> {
  component: Component
  icon?: Component
  placement?: TabPlacement
  isTool?: boolean
  // The one word its tabs carry beside their title, and nothing where a tab carries none.
  getMark?(this: void, state: State): string | undefined
}

// TabKindLifecycle is what a tab holds from its opening to its end.
export interface TabKindLifecycle<State extends object = object> {
  // What the tab `id` holds, made as it opens on `at`, inside the tab's effect scope. `saved` is
  // what getState returned for the tab before a restart, and absent for a new tab.
  open?(targetPath: string, id: string, saved?: JsonValue): State
  // The JSON value the window keeps for the tab and passes to open after a restart.
  getState?(this: void, state: State): JsonValue
  onShow?(this: void, state: State, id: string): void
  // The person closes the tab. The kind writes what is unsaved and returns whether the tab may close; the
  // tab stays open with its text when it answers false.
  onClose?(this: void, state: State, id: string): Promise<boolean>
  // The file of the tab was moved to the trash; what the tab holds is released and nothing is written.
  onDiscard?(this: void, state: State, id: string): void
  // The window is going; what the tab holds is released without asking.
  onDestroy?(this: void, state: State, id: string): void
}

// TabKindInput is what a tab receives from the window.
export interface TabKindInput<State extends object = object> {
  // The tab is handed text meant for it, such as a question the window puts to it.
  receiveText?(this: void, state: State, text: string): void
  // A key struck while the tab is in front, answered with whether the tab took it.
  onKeyPress?(this: void, state: State, event: KeyboardEvent): boolean
  // Whether a tab of the kind can show the vault path. A kind that declares it can be linked, and its
  // tabs follow the paths it accepts.
  canShow?(this: void, path: string): boolean
  // The tab moves to a vault path it accepts. A kind that declares none has its tab opened again on the path.
  navigate?(this: void, state: State, path: string, title: string): void | Promise<void>
}

// TabKindFiles is how a tab relates to the files it shows and edits.
export interface TabKindFiles<State extends object = object> {
  getTarget?(this: void, state: State): TabTarget
  // Returns the vault path of the file the tab shows, and the JSON of the place its reader last
  // reported, left out when it reported none.
  getOpenTab?(this: void, state: State): { readonly path: string; readonly place?: string }
  isAsking?(this: void, state: State): boolean
  // Writes what the tab holds out to its file, and answers once nothing is on its way.
  flushPending?(this: void, state: State): Promise<void>
  // A file made in a folder under a name, as the file this kind edits.
  createFile?(this: void, folder: string, name: string): Promise<Result<{ path: string }, string>>
}

// TabKindRegistration registers a workspace tab kind, as the union of its hook groups. A
// registration that declares open owns the content of its tabs; one that does not displays the
// note at the path its tab opens on. A kind that declares getState has its tabs reopened after a
// restart with the saved state.
export interface TabKindRegistration<State extends object = object>
  extends
    TabKindIdentity<State>,
    TabKindPresentation<State>,
    TabKindLifecycle<State>,
    TabKindInput<State>,
    TabKindFiles<State> {}
