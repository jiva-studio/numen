import { createFileApi, type FileApi } from '@/entities/file'
import { createIdentityApi, type IdentityApi } from '@/entities/identity'
import { createNoteApi, type NoteApi } from '@/entities/note'
import { createSyncApi, type SyncApi } from '@/entities/synced-vault'
import { createMobileClients, startCore } from '@/shared/api/clients'
import { createRecoveryWordsApi, type RecoveryWordsApi } from '@/shared/api/recoveryWords'

/** The domain APIs wired over the single core transport started for the app. */
interface MobileServices {
  readonly notes: NoteApi
  readonly files: FileApi
  readonly identity: IdentityApi
  readonly sync: SyncApi
  readonly words: RecoveryWordsApi
}

/** Starts the native core once and wires the domain APIs over its single transport. */
export async function startMobileApp(): Promise<MobileServices> {
  const { transport, plugins, syncService } = await startCore()
  const clients = createMobileClients(transport)
  return {
    notes: createNoteApi(clients.notes),
    files: createFileApi(clients.files),
    identity: createIdentityApi(clients.identity),
    sync: createSyncApi(plugins, syncService),
    words: createRecoveryWordsApi(),
  }
}
