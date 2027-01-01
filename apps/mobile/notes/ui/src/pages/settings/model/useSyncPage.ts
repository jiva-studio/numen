import { computed, ref, type ComputedRef, type Ref } from 'vue'
import { getNow, reportFailure, runInBackground } from '@numen/ui'
import {
  createKnownIdentity,
  readIdentity,
  type IdentityApi,
  type KnownIdentity,
  type PhoneIdentity,
} from '@/entities/identity'
import { createKnownSync, getSyncValue, useSyncStatus, type KnownSync, type SyncApi } from '@/entities/synced-vault'
import { useIdentityCreate } from '@/features/identity-create'
import { useIdentityRestore } from '@/features/identity-restore'
import { useRecoveryWords } from '@/features/recovery-words'
import { useVaultConnect } from '@/features/vault-connect'
import { formatError } from '@/shared/api/errors'
import type { RecoveryWordsApi } from '@/shared/api/recoveryWords'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'

/**
 * Where the screen stands: reading the identity, offering to make one, making or restoring it, asking before a restore
 * replaces an identity without backup, or the phone with it.
 */
type SyncStage = 'loading' | 'noIdentity' | 'create' | 'restore' | 'replace' | 'identity'

/** The stages with no step of the person under way. */
const RESTING: readonly SyncStage[] = ['loading', 'noIdentity', 'identity']

/** What the steps of a restore change and call on the screen. */
interface RestoreContext {
  readonly stage: Ref<SyncStage>
  readonly hasNoIdentity: () => boolean
  readonly restore: ReturnType<typeof useIdentityRestore>
  readonly hideWords: () => void
  readonly leaveStep: () => void
  readonly open: () => Promise<void>
  readonly showIdentity: (found: PhoneIdentity) => void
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
      context.leaveStep()
      await context.open()
    },
    async finishRestore(): Promise<void> {
      const restored = await context.restore.restore()
      if (restored !== undefined) context.showIdentity(restored)
    },
  }
}

function getFirstStage(identity: PhoneIdentity | null | undefined): SyncStage {
  if (identity === undefined) return 'loading'
  return identity === null ? 'noIdentity' : 'identity'
}

function readConnectedLabel(current: ReturnType<typeof useSyncStatus>['status']['value']): string {
  if (current?.vault === undefined || current.vault.state === 'notConnected') return ''
  // The value of the row "Sync", which would say the word twice.
  if (current.vault.phase === 'syncing') return t('settings.sync.inProgress')
  return getSyncValue(current.vault, getNow())
}

/**
 * The Numen Sync screen: the identity of the phone last known in `known` is shown and read again; a read that answers
 * while the person makes or restores an identity does not end that step. With no identity, the person creates or restores one, and a
 * created identity asks for three of its words, which make its backup; with one, the vault of the phone is connected
 * and its status followed. Until the backup is made the words can be shown and checked, and a restore may replace the
 * identity once the person agrees. An action over the identity that did not work is reported to `onFailure`.
 */
export function useSyncPage(
  apis: { identity: IdentityApi; sync: SyncApi; words: RecoveryWordsApi },
  known: { readonly identity: KnownIdentity; readonly sync: KnownSync } = {
    identity: createKnownIdentity(),
    sync: createKnownSync(),
  },
  onFailure: (failure: ActionFailure) => void = () => undefined,
) {
  const { current } = known.identity
  const stage = ref<SyncStage>(getFirstStage(current.value))
  const phoneIdentity: ComputedRef<PhoneIdentity | undefined> = computed(() => current.value ?? undefined)
  const problem = ref('')
  const recoveryWords = useRecoveryWords(apis, onFailure)
  const create = useIdentityCreate(apis.identity, onFailure)
  const restore = useIdentityRestore(apis.identity, onFailure)
  const { status } = useSyncStatus(apis.sync, () => stage.value === 'identity', known.sync.status)
  const connect = useVaultConnect(apis.sync, () => status.value?.vault?.id, known.sync.remote)

  /** Shows the identity at once; its vaults in the cloud are read meanwhile, however long the server takes. */
  function showIdentity(found: PhoneIdentity): void {
    known.identity.set(found)
    stage.value = 'identity'
    runInBackground(connect.load(), reportFailure)
  }

  function leaveStep(): void {
    stage.value = current.value ? 'identity' : 'noIdentity'
  }

  async function reloadIdentity(): Promise<void> {
    const found = await readIdentity(known.identity, apis.identity)
    problem.value = found.ok ? '' : found.error
    if (RESTING.includes(stage.value)) leaveStep()
  }

  async function open(): Promise<void> {
    await reloadIdentity()
    if (current.value) await connect.load()
  }

  async function startCreate(): Promise<void> {
    if (await create.start()) stage.value = 'create'
  }

  async function finishCreate(): Promise<void> {
    const created = await create.finish()
    if (created === undefined) return
    showIdentity(created)
    recoveryWords.actions.startCheck(create.words.value)
  }

  /** Makes the backup when the three words are right, and shows the identity with its backup. */
  async function confirmWords(): Promise<void> {
    const checked = phoneIdentity.value
    if (checked && (await recoveryWords.actions.confirm())) known.identity.set({ ...checked, isBackedUp: true })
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
    connection: { connect, isConnectable, label, status },
    steps: {
      startCreate,
      reload: open,
      reloadIdentity,
      finishCreate,
      confirmWords,
      ...createRestoreSteps({
        stage,
        hasNoIdentity: () => current.value === null,
        restore,
        hideWords: recoveryWords.actions.hide,
        leaveStep,
        open,
        showIdentity,
      }),
    },
  }
}

export type SyncState = ReturnType<typeof useSyncPage>
