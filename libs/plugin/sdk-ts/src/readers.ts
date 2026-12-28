import type { Component } from 'vue'
import type { Selector } from './texts'
import type { TextRange } from './types'

// ReaderRegistration registers a viewer component for files. The manifest declares, under
// `contributes.readers` with the same id, the content types it opens. The component gets a ReaderTabState as
// its `state` prop.
export interface ReaderRegistration {
  id: string
  component: Component
  title?: string
  icon?: Component
  capabilities?: readonly string[]
}

// ReaderHandle is what a reader component lets its tab call: moving the keyboard into the reader, and
// laying it out again once the tab is visible.
export interface ReaderHandle {
  focus(): void
  measure(): void
}

// ReaderBuffer is the unsaved text of a reader that edits its file, which the window settles before the tab
// closes.
export interface ReaderBuffer {
  // Writes the unsaved text, and answers false when it could not be written.
  save(): Promise<boolean>
  // Releases the text without writing it, when the file was moved to the trash.
  discard(): void
}

// ReaderTabState is the `state` prop the window passes the component of a reader tab.
export interface ReaderTabState {
  readonly path: string
  readonly title: string
  readonly selector: Selector | null
  readonly ranges: readonly TextRange[] | null
  // Saves the place the reader shows. The window keeps it with the tab and passes it back as
  // `selector` when the tab opens after a restart.
  savePlace(place: Selector): void
  // Reports the place the reader shows to the window, which an agent reads with the open tabs. The
  // place is JSON in the shape of a contract such as `readerplace`; the window passes it on unread.
  reportPlace(place: string): void
  // Hands the window the reader, which it focuses and lays out when the tab is shown.
  attachReader?(reader: ReaderHandle | null): void
  // Hands the window the unsaved text of the reader. A reader that edits nothing attaches none, and its tab
  // closes at once.
  attachBuffer?(buffer: ReaderBuffer | null): void
}
