import { createFileApi, type FileApi } from '@/entities/file'
import { createNoteApi, type NoteApi } from '@/entities/note'
import { createVaultApi, type VaultApi } from '@/entities/vault'
import { createMobileClients, startCore } from '@/shared/api/clients'

/** The domain APIs wired over the single core transport started for the app. */
interface MobileServices {
  readonly vault: VaultApi
  readonly notes: NoteApi
  readonly files: FileApi
}

/** Starts the native core once and wires the domain APIs over its single transport. */
export async function startMobileApp(): Promise<MobileServices> {
  const { transport } = await startCore()
  const clients = createMobileClients(transport)
  return {
    vault: createVaultApi(clients.vault),
    notes: createNoteApi(clients.notes),
    files: createFileApi(clients.files),
  }
}
