/** What a deck tab and a card model tab do with the file they show. */
export interface TabFileActions {
  /** Creates a removed file again with the text of the tab. */
  keepMine(): void
  /** Gives up the unsaved text for the version on disk. */
  takeFile(): void
  /** Writes the unsaved text, and returns whether nothing is left unsaved, so the tab may close. */
  close(): Promise<boolean>
  /** Releases the tab without writing, when its file was moved to the trash. */
  discard(): void
}
