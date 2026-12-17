/** One recipe the index keeps vectors of. */
export interface VectorRecipe {
  /** The key the vectors are kept under, opaque to the window. */
  readonly recipe: string
  /** The name of the search source that made the vectors; empty for vectors kept before names were recorded. */
  readonly name: string
  readonly width: number
  /** The bytes the vectors take in the index. */
  readonly size: number
  /** Whether search answers by these vectors now. */
  readonly isCurrent: boolean
}

/** One recipe as its row shows it. */
export interface VectorRecipeRow {
  readonly recipe: string
  readonly name: string
  readonly detail: string
  readonly isCurrent: boolean
}
