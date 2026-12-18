/** The words of the search settings of the phone. */
export const WORDS = {
  title: 'Search',
  semanticSearch: 'Semantic search',
  notSignedIn: 'Numen Compute is not signed in',
  vectors: 'Stored vectors',
  unnamed: 'Unnamed source',
  current: 'In use',
  detail: (width: string, size: string) => `${width} dimensions · ${size}`,
  delete: 'Delete',
  deleting: 'Deleting…',
  deleteLabel: (name: string) => `Delete the vectors of ${name}`,
  inUse: 'Search uses these vectors now.',
} as const
