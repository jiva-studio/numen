/** The strings of a files tab: its name and the actions it offers on a row. */
// Stryker disable StringLiteral: interface copy that code never compares
export const WORDS = {
  files: 'Files',
  /** The tree, announced to screen readers. */
  tree: 'Vault files',
  /** The context menu of a row in the file tree. */
  menu: 'File actions',
  empty: 'No files in this vault',
  /** The name of the cloud icon and the hint of a file whose bytes are not on this device. */
  absent: 'Not on this device',
  /** The hint of a file whose bytes are being brought. */
  downloading: 'Downloading…',
  /** What the tab itself offers in the menu on a row. */
  rename: 'Rename',
  new: 'New',
  newNote: 'Create note',
  newFolder: 'New folder',
  /** The row of a submenu of items while they are read. */
  loadingItems: 'Loading…',
  /** The name a folder is made under, which renaming it is what changes. */
  /** How many rows are being dragged, shown at the pointer while they are. */
  dragging: (files: number) => `${files} files`,
  /** The rows that kept their positions, because the folder holds those names. */
  taken: 'Not moved, names already exist:',
}
