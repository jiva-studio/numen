/** Interface copy of a vault's summary. */
// Stryker disable StringLiteral: interface copy that code never compares
export const VAULTS_WORDS = {
  /** A vault whose count has not arrived because it is still being read. */
  indexing: 'Indexing the vault',
} as const

export type VaultsWords = typeof VAULTS_WORDS
