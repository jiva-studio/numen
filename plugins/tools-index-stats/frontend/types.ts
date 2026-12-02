/**
 * What the view shows of the search index: the counts the host reads, split by kind, with the speed
 * of embedding and the time of the last change the plugin measures.
 */

/** The sort of source the file type of a source tells. */
export type Kind = 'notes' | 'pdf' | 'epub' | 'media' | 'other'

/** The sources of one kind and the chunks that can carry a vector among those they hold. */
export interface KindCount {
  readonly kind: Kind
  readonly sources: number
  readonly chunks: number
}

/** What the index holds, the model that fills it and the speed it fills at. */
export interface Stats {
  readonly vectors: number
  readonly chunks: number
  readonly waiting: number
  readonly sources: number
  readonly kinds: readonly KindCount[]
  readonly model: string
  readonly recipe: string
  readonly dimensions: number
  readonly speed?: number | undefined
  readonly changedAt?: string | undefined
  readonly databaseBytes: number
  readonly vectorBytes: number
}
