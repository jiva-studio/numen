/** Invented counts of a search index for the stories of the indicator. */
import type { Stats } from '../types'

/** A made-up vault that is embedding: notes, a PDF and a book, with no media in it. */
export const EMBEDDING: Stats = {
  vectors: 12480,
  chunks: 13100,
  waiting: 620,
  sources: 84,
  kinds: [
    { kind: 'notes', sources: 70, chunks: 4100 },
    { kind: 'pdf', sources: 9, chunks: 7000 },
    { kind: 'epub', sources: 5, chunks: 2000 },
    { kind: 'media', sources: 0, chunks: 0 },
  ],
  model: 'bge-m3',
  recipe: 'local|bge-m3|1024|512|mean|int8@0.4',
  dimensions: 1024,
  speed: 18.5,
  changedAt: '2026-11-02T12:00:07Z',
  databaseBytes: 73400320,
  vectorBytes: 52428800,
}
