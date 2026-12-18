/** The words of the search settings of the phone. */
export const WORDS = {
  title: 'Search',
  semanticSearch: 'Semantic search',
  vectors: 'Stored vectors',
  unnamed: 'Unnamed source',
  current: 'In use',
  detail: (width: string, size: string) => `${width} dimensions · ${size}`,
  delete: 'Delete',
  deleting: 'Deleting…',
  deleteLabel: (name: string) => `Delete the vectors of ${name}`,
} as const
