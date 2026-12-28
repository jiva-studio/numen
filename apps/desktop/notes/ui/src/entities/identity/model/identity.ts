/**
 * The identity of this device as the core holds it. The recovery words are not kept here: they pass
 * through the calls that make and use them. A restore takes the place of an identity of this device
 * whose backup is not made; the window asks the person before it offers one.
 */
import { shallowRef } from 'vue'
import type { Result } from '@numen/result'
import { formatError } from '@/shared/api/errors'
import { createStreamReader } from '@/shared/api/stream'
import type { MessageWriter } from '@/shared/model/notices/messages'
import { createRemoteCalls } from '@/shared/model/remote/createRemoteCalls'
import type { IdentityApi } from '../api/identity'
import type { IdentityFailure, IdentityInfo, KitProof, WordAnswer } from '../lib/types'
import { t } from '@/shared/lib/t'
import { describeFailure } from '../lib/describeFailure'
import { createDeviceStore } from './devices'

const attempt = async <T>(call: () => Promise<T>): Promise<Result<T, string>> => {
  try {
    return { ok: true, value: await call() }
  } catch (caughtError) {
    return { ok: false, error: formatError(caughtError) }
  }
}

/** Makes a call once more after the person answered the question that its refusal raised. */
export type RetryAfterAsking = <T>(
  call: () => Promise<Result<T, string>>,
) => Promise<Result<T, string>>

const retryNever: RetryAfterAsking = (call) => call()

const followChanges = (
  api: IdentityApi,
  signal: AbortSignal,
  load: () => Promise<void>,
  notify: MessageWriter,
): Promise<void> =>
  createStreamReader({
    isOpen: () => !signal.aborted,
    setLost: (message) => {
      if (message !== '') notify(`${t('identity.loadFailed')} ${message}`, 'error')
    },
  })(
    () => api.changes.watchIdentity(signal),
    () => load(),
  )

type Settle = <T>(
  call: () => Promise<Result<T, IdentityFailure>>,
  proves: 'words' | 'sheets',
) => Promise<Result<T, string>>

const createBackupCalls = (api: IdentityApi, settle: Settle, load: () => Promise<void>) => ({
  saveKit: (proof?: KitProof): Promise<Result<boolean, string>> =>
    settle(
      () => api.account.saveKit(proof),
      proof !== undefined && 'sheets' in proof ? 'sheets' : 'words',
    ),

  getWords: (): Promise<Result<readonly string[], string>> =>
    settle(() => api.backup.getWords(), 'words'),

  confirmWords: async (answers: readonly WordAnswer[]): Promise<Result<void, string>> => {
    const answer = await settle(() => api.backup.confirmWords(answers), 'words')
    if (answer.ok) await load()
    return answer.ok ? { ok: true, value: undefined } : answer
  },
})
export function createIdentityStore(
  api: IdentityApi,
  notify: MessageWriter,
  retryAfterAsking: RetryAfterAsking = retryNever,
  notifyRemoval: MessageWriter = () => undefined,
) {
  const identity = shallowRef<IdentityInfo | undefined>(undefined)
  const remote = createRemoteCalls<IdentityFailure>(
    {
      get loadFailed() {
        return t('identity.loadFailed')
      },
      describeFailure,
    },
    notify,
  )

  const settle = <T>(
    call: () => Promise<Result<T, IdentityFailure>>,
    proves: 'words' | 'sheets',
  ): Promise<Result<T, string>> =>
    remote.run(call, { describe: (failure) => describeFailure(failure, proves) })

  /** Reads the identity again. A failed read keeps what the store held. */
  const load = async (): Promise<void> => {
    await remote.load(
      () => api.account.getIdentity(),
      (found) => {
        identity.value = found
      },
    )
  }

  const generateWords = (): Promise<Result<readonly string[], string>> =>
    attempt(() => api.account.generateWords())

  const create = (words: readonly string[]): Promise<Result<IdentityInfo, string>> =>
    retryAfterAsking(() => createOnce(words))

  const createOnce = (words: readonly string[]): Promise<Result<IdentityInfo, string>> =>
    remote.run(() => api.account.createIdentity(words), {
      onValue: (created) => {
        remote.dropReads()
        identity.value = created
      },
    })

  /** Restores the identity of the words or sheets in the core, which writes it at once, and reads it. */
  const restore = async (proof: KitProof): Promise<Result<IdentityInfo, string>> => {
    const started = await retryAfterAsking(() =>
      settle(
        () =>
          'words' in proof
            ? api.account.startRestore(proof.words, true, true)
            : api.account.startRestoreFromKit(proof.sheets, true, true),
        'words' in proof ? 'words' : 'sheets',
      ),
    )
    if (!started.ok) return started
    remote.dropReads()
    identity.value = undefined
    return attempt(async () => {
      const found = await api.account.getIdentity()
      if (found === undefined) throw new Error(t('identity.loadFailed'))
      remote.dropReads()
      identity.value = found
      return found
    })
  }

  const remove = (): Promise<Result<void, string>> =>
    attempt(async () => {
      await api.account.deleteIdentity()
      remote.dropReads()
      identity.value = undefined
    })

  const backup = createBackupCalls(api, settle, load)
  const devices = createDeviceStore(api, notify, notifyRemoval)

  return {
    identity,
    devices,
    load,
    watch: (signal: AbortSignal) => followChanges(api, signal, load, notify),
    create,
    delete: remove,
    recovery: { generateWords, restore },
    backup,
  }
}

export type IdentityStore = ReturnType<typeof createIdentityStore>
