/** The words of the search settings of the phone. */
export const WORDS = {
  semanticSearch: 'Semantic search',
  computeDescription: 'Index and find notes by meaning.',
  unavailable: 'Semantic search is unavailable.',
  waitingForVectors: 'Waiting to index notes.',
  indexingNotes: 'Indexing notes',
  indexedByMeaning: (vectors: number, chunks: number) =>
    `Indexed by meaning: ${vectors} of ${chunks}`,
  vectors: 'Stored vectors',
  unnamed: 'Unnamed source',
  current: 'In use',
  detail: (width: string, size: string) => `${width} dimensions · ${size}`,
  delete: 'Delete',
  cancel: 'Cancel',
  deleting: 'Deleting…',
  notTurnedOn: 'Semantic search not turned on',
  notTurnedOff: 'Semantic search not turned off',
  notDeleted: 'Stored vectors not deleted',
} as const
