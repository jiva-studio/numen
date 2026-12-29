/** Where the vectors are made: by the model on the phone, or through a connection. */
export type SearchSource = 'local' | 'connection'

/** The plugin of semantic search, found by its capability, whether it is on, and its source. */
export interface SemanticSearch {
  readonly pluginId: string
  readonly isOn: boolean
  readonly source: SearchSource
}

/** One recipe the index keeps vectors of. The name is empty for vectors kept before names were recorded; the size is in bytes. */
export interface VectorRecipe {
  readonly recipe: string
  readonly name: string
  readonly width: number
  readonly size: number
  readonly isCurrent: boolean
}

/** How many chunks of the shown vault can carry a vector, and how many of them do under the recipe in use. */
export interface IndexProgress {
  readonly vectorCount: number
  readonly chunkCount: number
}

/** The stored vectors, how far the vault is indexed by meaning, and whether its first scan still runs. */
export interface IndexState {
  readonly recipes: readonly VectorRecipe[]
  readonly progress: IndexProgress | undefined
  readonly isScanning: boolean
}
