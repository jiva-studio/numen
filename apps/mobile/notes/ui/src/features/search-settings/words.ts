/** The words of the search settings of the phone. */
export const WORDS = {
  semanticSearch: 'Semantic search',
  computeDescription: 'Use Numen Compute to index and find notes by meaning.',
  unavailable: 'Semantic search is unavailable.',
  waitingForVectors: 'Waiting for Numen Compute to index notes.',
  indexingNotes: 'Indexing notes',
  indexedByMeaning: (vectors: number, chunks: number) =>
    `Indexed by meaning: ${vectors} of ${chunks}`,
  vectors: 'Stored vectors',
  unnamed: 'Unnamed source',
  current: 'In use',
  detail: (width: string, size: string) => `${width} dimensions · ${size}`,
  delete: 'Delete',
  deleting: 'Deleting…',
  deleteLabel: (name: string) => `Delete the vectors of ${name}`,
} as const
