/** The vault the core opened. */
interface VaultState {
  readonly id: string
  readonly name: string
  readonly path: string
}

/** The calls of the vault service, in the window's own types. */
export interface VaultApi {
  getVaultState(): Promise<VaultState>
}
