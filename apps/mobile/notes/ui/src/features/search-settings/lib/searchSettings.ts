/** One recipe as its row shows it. `deletion` is what the sheet that deletes its vectors says of them. */
export interface VectorRecipeRow {
  readonly recipe: string
  readonly name: string
  readonly detail: string
  readonly deletion: string
  readonly isCurrent: boolean
}
