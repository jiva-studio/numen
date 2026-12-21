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
  readonly hasNoIdentity: () => boolean
  readonly restore: ReturnType<typeof useIdentityRestore>
  readonly hideWords: () => void
  readonly open: () => Promise<void>
  readonly showIdentity: (found: PhoneIdentity) => Promise<void>
}

function createRestoreSteps(context: RestoreContext) {
  return {
    startRestore(): void {
      context.hideWords()
      context.stage.value = context.hasNoIdentity() ? 'restore' : 'replace'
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

function readConnectedLabel(current: ReturnType<typeof useSyncStatus>['status']['value']): string {
  return current?.vault === undefined || current.vault.state === 'notConnected' ? '' : getSyncLabel(current)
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
  let hasNoIdentity = false
  const recoveryWords = useRecoveryWords(apis)
  const create = useIdentityCreate(apis.identity)
  const restore = useIdentityRestore(apis.identity)
  const { status } = useSyncStatus(apis.sync, () => stage.value === 'identity')
  const connect = useVaultConnect(apis.sync, () => status.value?.vault?.id)

  async function showIdentity(found: PhoneIdentity): Promise<void> {
    hasNoIdentity = false
    phoneIdentity.value = found
    stage.value = 'identity'
    await connect.load()
  }

  async function open(): Promise<void> {
    const found = await apis.identity.getIdentity()
    if (!found.ok) problem.value = found.error
    hasNoIdentity = found.ok && found.value === undefined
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
    const shown = showIdentity(created)
    recoveryWords.actions.startCheck(words)
    await shown
  }

  /** Makes the backup when the three words are right, and shows the identity with its backup. */
  async function confirmWords(): Promise<void> {
    const known = phoneIdentity.value
    if (known && (await recoveryWords.actions.confirm())) phoneIdentity.value = { ...known, isBackedUp: true }
  }

  const isConnectable = computed(() => status.value?.vault?.state === 'notConnected')
  const label = computed(() => readConnectedLabel(status.value))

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
    status,
    connection: { connect, isConnectable, label },
    steps: {
      startCreate,
      reload: open,
      finishCreate,
      confirmWords,
      ...createRestoreSteps({
        stage,
        phoneIdentity,
        hasNoIdentity: () => hasNoIdentity,
        restore,
        hideWords: recoveryWords.actions.hide,
        open,
        showIdentity,
      }),
    },
  }
}

export type SyncState = ReturnType<typeof useSyncPage>
