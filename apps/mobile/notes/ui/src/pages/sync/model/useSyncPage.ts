import { computed, ref, shallowRef } from 'vue'
import type { IdentityApi, PhoneIdentity } from '@/entities/identity'
import { getSyncLabel, useSyncStatus, type SyncApi } from '@/entities/synced-vault'
import { useIdentityCreate } from '@/features/identity-create'
import { useIdentityRestore } from '@/features/identity-restore'
import { useRecoveryWords } from '@/features/recovery-words'
import { useVaultConnect } from '@/features/vault-connect'
import { formatError } from '@/shared/api/errors'
import type { RecoveryWordsApi } from '@/shared/api/recoveryWords'

/**
 * Where the screen stands: reading the identity, offering to make one, making or restoring it, asking before a restore
 * replaces an identity without backup, or the phone with it.
 */
type SyncStage = 'loading' | 'noIdentity' | 'create' | 'restore' | 'replace' | 'identity'

/**
 * The Numen Sync screen: the identity of the phone is read first; with none, the person creates or restores one, and a
 * created identity asks for three of its words, which make its backup; with one, the vault of the phone is connected
 * and its status followed. Until the backup is made the words can be shown and checked, and a restore may replace the
 * identity once the person agrees.
 */
export function useSyncPage(apis: {
  identity: IdentityApi
  sync: SyncApi
  words: RecoveryWordsApi
}) {
  const stage = ref<SyncStage>('loading')
  const phoneIdentity = shallowRef<PhoneIdentity | undefined>()
  const problem = ref('')
  const recoveryWords = useRecoveryWords(apis)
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
    phoneIdentity.value = undefined
    stage.value = 'noIdentity'
  }

  async function startCreate(): Promise<void> {
    if (await create.start()) stage.value = 'create'
  }

  /** Offers the words of a restore; over an identity of the phone, asks first whether to replace it. */
  function startRestore(): void {
    recoveryWords.hide()
    stage.value = phoneIdentity.value === undefined ? 'restore' : 'replace'
  }

  function confirmReplace(): void {
    stage.value = 'restore'
  }

  async function cancelRestore(): Promise<void> {
    restore.cancel()
    await open()
  }

  async function finishCreate(): Promise<void> {
    const created = await create.finish()
    if (created === undefined) return
    const words = create.words.value
    create.clear()
    await showIdentity(created)
    recoveryWords.startCheck(words)
  }

  async function finishRestore(): Promise<void> {
    const restored = await restore.restore()
    if (restored === undefined) return
    await showIdentity(restored)
  }

  /** Ends the shown words: the check of three of them follows when they were shown for it. */
  function finishWords(): void {
    if (recoveryWords.purpose.value === 'check') recoveryWords.startCheck()
    else recoveryWords.hide()
  }

  /** Makes the backup when the three words are right, and reads the identity with its backup again. */
  async function confirmWords(): Promise<void> {
    if (!(await recoveryWords.confirm())) return
    const found = await apis.identity.getIdentity()
    if (found.ok && found.value !== undefined) phoneIdentity.value = found.value
  }

  const isConnectable = computed(() => status.value?.vault?.state === 'notConnected')
  /** The status of the vault of the phone once it is connected; empty while it is not. */
  const label = computed(() => {
    const current = status.value
    return current?.vault === undefined || current.vault.state === 'notConnected'
      ? ''
      : getSyncLabel(current)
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
    steps: {
      startCreate,
      startRestore,
      confirmReplace,
      cancelRestore,
      finishCreate,
      finishRestore,
      finishWords,
      confirmWords,
    },
  }
}
