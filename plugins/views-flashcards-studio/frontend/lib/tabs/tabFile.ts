import type { BufferState } from '@numen/plugin-sdk'
import type { Marks } from '../marks'
import type { Recomputed } from './recomputed'

/** What a deck tab and a card model tab show of their file. */
export interface TabFileData {
  readonly buffer: Recomputed<BufferState>
  readonly isRead: Recomputed<boolean>
  readonly title: Recomputed<string>
  readonly marks: Recomputed<Marks>
  readonly errorMessage: Recomputed<string>
}

/** What a deck tab and a card model tab do with the file they show. */
export interface TabFileActions {
  /** Creates a removed file again with the text of the tab. */
  keepMine(this: void): void
  /** Gives up the unsaved text for the version on disk. */
  takeFile(this: void): void
  /** Writes the unsaved text, and answers once no write is on its way. */
  flush(this: void): Promise<void>
  /** Writes the unsaved text, and returns whether nothing is left unsaved, so the tab may close. */
  close(this: void): Promise<boolean>
  /** Releases the tab without writing, when its file was moved to the trash. */
  discard(this: void): void
  /** Records a change the person has not finished. A new version of the file is not shown until it ends. */
  setChanging(this: void, isChanging: boolean): void
}
