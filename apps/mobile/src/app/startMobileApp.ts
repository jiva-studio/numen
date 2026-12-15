import { createRelations } from '@numen/plugin-loader'
import type { VaultNotes, VaultRelations } from '@numen/plugin-sdk'
import { createIdentityApi, type IdentityApi } from '@/entities/identity'
import { createNoteApi, createPhoneVaultNotes, listNotes, type NoteApi, type NoteRow } from '@/entities/note'
import { createSyncApi, type SyncApi } from '@/entities/synced-vault'
import { watchVaultChanges, type WatchVaultChanges } from '@/entities/vault'
import { createMobileClients, startCore } from '@/shared/api/clients'
import { createRecoveryWordsApi, type RecoveryWordsApi } from '@/shared/api/recoveryWords'

/** The domain APIs wired over the single core transport started for the app. */
interface MobileServices {
  readonly notes: NoteApi
  readonly listNotes: () => Promise<readonly NoteRow[]>
  readonly watchVault: WatchVaultChanges
  readonly vaultNotes: VaultNotes
  readonly relations: VaultRelations
  readonly identity: IdentityApi
  readonly sync: SyncApi
  readonly words: RecoveryWordsApi
}

/** Starts the native core once and wires the domain APIs over its single transport. */
export async function startMobileApp(): Promise<MobileServices> {
  const { transport, plugins, syncService } = await startCore()
  const clients = createMobileClients(transport)
  const notes = createNoteApi(clients.notes)
  return {
    notes,
    listNotes: () => listNotes(clients.files),
    watchVault: (signal) => watchVaultChanges(clients.vault, signal),
    vaultNotes: createPhoneVaultNotes(clients.notes, notes),
    relations: createRelations(clients.notes, () => Promise.resolve([])),
    identity: createIdentityApi(clients.identity),
    sync: createSyncApi(plugins, syncService),
    words: createRecoveryWordsApi(),
  }
}
