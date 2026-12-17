/** The words of the recipes the index keeps vectors of. */
export const WORDS = {
  title: 'Stored vectors',
  unnamed: 'Unnamed source',
  current: 'In use',
  detail: (width: string, size: string) => `${width} dimensions · ${size}`,
  delete: 'Delete',
  deleting: 'Deleting…',
  deleteLabel: (name: string) => `Delete the vectors of ${name}`,
  inUse: 'Search uses these vectors now, so they cannot be deleted.',
}
