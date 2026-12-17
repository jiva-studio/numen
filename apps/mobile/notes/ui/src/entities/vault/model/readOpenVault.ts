import type { Vault, VaultApi } from '../lib/vault'

/** The vault the core shows, read once as the phone starts; a failure stops the start with its text. */
export async function readOpenVault(api: VaultApi): Promise<Vault> {
  const shown = await api.getOpenVault()
  if (!shown.ok) throw new Error(shown.error)
  return shown.value
}
