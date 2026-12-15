import { computed, ref, shallowRef } from 'vue'
import type { IdentityApi, PhoneIdentity } from '@/entities/identity'
import { getSyncLabel, useSyncStatus, type SyncApi } from '@/entities/synced-vault'
import { useIdentityCreate } from '@/features/identity-create'
import { readWords, useIdentityRestore } from '@/features/identity-restore'
import { useRecoveryWords } from '@/features/recovery-words'
import { useVaultConnect } from '@/features/vault-connect'
import { formatError } from '@/shared/api/errors'
import type { RecoveryWordsApi } from '@/shared/api/recoveryWords'

/** Where the screen stands: reading the identity, offering to make one, making or restoring it, or the phone with it. */
type SyncStage = 'loading' | 'noIdentity' | 'create' | 'restore' | 'identity'

/**
 * The Numen Sync screen: the identity of the phone is read first; with none, the person creates or restores one, and
 * the recovery words are kept behind the screen lock; with one, the vault of the phone is connected and its status
 * followed.
 */
export function useSyncPage(apis: { identity: IdentityApi; sync: SyncApi; words: RecoveryWordsApi }) {
  const stage = ref<SyncStage>('loading')
  const phoneIdentity = shallowRef<PhoneIdentity | undefined>()
  const problem = ref('')
  const recoveryWords = useRecoveryWords(apis.words)
  const create = useIdentityCreate(apis.identity)
  const restore = useIdentityRestore(apis.identity)
  const { status } = useSyncStatus(apis.sync, () => stage.value === 'identity')
  const connect = useVaultConnect(apis.sync, () => status.value?.vault?.id)

  async function showIdentity(found: PhoneIdentity): Promise<void> {
    phoneIdentity.value = found
    stage.value = 'identity'
    await connect.load()
  }

  async function open(): Promise<void> {
    const found = await apis.identity.getIdentity()
    if (!found.ok) problem.value = found.error
    if (found.ok && found.value !== undefined) return showIdentity(found.value)
    stage.value = 'noIdentity'
  }

  async function startCreate(): Promise<void> {
    if (await create.start()) stage.value = 'create'
  }

  function startRestore(): void {
    stage.value = 'restore'
  }

  async function finishCreate(isSaved: boolean): Promise<void> {
    const created = await create.finish()
    if (created === undefined) return
    if (!(await recoveryWords.save(create.words.value, isSaved))) return
    create.clear()
    await showIdentity(created)
  }

  async function finishRestore(): Promise<void> {
    const words = readWords(restore.text.value)
    const restored = await restore.restore()
    if (restored === undefined) return
    await recoveryWords.save(words, true)
    await showIdentity(restored)
  }

  const isConnectable = computed(() => status.value?.vault?.state === 'notConnected')
  /** The status of the vault of the phone once it is connected; empty while it is not. */
  const label = computed(() => {
    const current = status.value
    const state = current?.vault?.state
    return current === undefined || state === undefined || state === 'notConnected' ? '' : getSyncLabel(current)
  })

  open().catch((error: unknown) => {
    problem.value = formatError(error)
  })

  return {
    stage,
    phoneIdentity,
    problem,
    recoveryWords,
    create,
    restore,
    connection: { connect, isConnectable, label },
    steps: { startCreate, startRestore, finishCreate, finishRestore },
  }
}
