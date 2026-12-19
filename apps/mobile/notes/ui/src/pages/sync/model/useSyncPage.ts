import { computed, ref, shallowRef, type Ref, type ShallowRef } from 'vue'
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

/** What the steps of a restore change and call on the screen. */
interface RestoreContext {
  readonly stage: Ref<SyncStage>
  readonly phoneIdentity: ShallowRef<PhoneIdentity | undefined>
  readonly restore: ReturnType<typeof useIdentityRestore>
  readonly hideWords: () => void
  readonly open: () => Promise<void>
  readonly showIdentity: (found: PhoneIdentity) => Promise<void>
}

/** The steps of a restore from words: over an identity of the phone, the person is asked first whether to replace it. */
function createRestoreSteps(context: RestoreContext) {
  return {
    startRestore(): void {
      context.hideWords()
      context.stage.value = context.phoneIdentity.value === undefined ? 'restore' : 'replace'
    },
    confirmReplace(): void {
      context.stage.value = 'restore'
    },
    async cancelRestore(): Promise<void> {
      context.restore.cancel()
      await context.open()
    },
    async finishRestore(): Promise<void> {
      const restored = await context.restore.restore()
      if (restored !== undefined) await context.showIdentity(restored)
    },
  }
}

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

  async function finishCreate(): Promise<void> {
    const created = await create.finish()
    if (created === undefined) return
    const words = create.words.value
    create.clear()
    await showIdentity(created)
    recoveryWords.actions.startCheck(words)
  }

  /** Makes the backup when the three words are right, and reads the identity with its backup again. */
  async function confirmWords(): Promise<void> {
    if (!(await recoveryWords.actions.confirm())) return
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
      finishCreate,
      confirmWords,
      ...createRestoreSteps({
        stage,
        phoneIdentity,
        restore,
        hideWords: recoveryWords.actions.hide,
        open,
        showIdentity,
      }),
    },
  }
}
