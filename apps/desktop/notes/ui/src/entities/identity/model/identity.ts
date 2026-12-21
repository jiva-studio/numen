/**
 * The identity of this device as the core holds it. The recovery words are not kept here: they pass
 * through the calls that make and use them. A restore takes the place of an identity of this device
 * whose backup is not made; the window asks the person before it offers one.
 */
import { shallowRef } from 'vue'
import { ReportedError, type Result } from '@numen/result'
import { formatError } from '@/shared/api/errors'
import { createStreamReader } from '@/shared/api/stream'
import type { MessageWriter } from '@/shared/model/notices/messages'
import { createRemoteCalls } from '@/shared/model/remote/createRemoteCalls'
import { type IdentityApi, RestoreChainOutdatedError } from '../api/identity'
import type { IdentityFailure, IdentityInfo, KitProof, WordAnswer } from '../lib/types'
import { IDENTITY_WORDS } from '../words'
import { createDeviceStore } from './devices'

const RESTORE_POLL_MS = 1000
const RESTORE_READ_FAILURES = 5

const RESTORE_LIMIT_MS = 60_000

const sleep = (ms: number, signal: AbortSignal | undefined): Promise<void> =>
  new Promise<void>((resolve, reject) => {
    if (signal?.aborted === true) {
      reject(signal.reason)
      return
    }
    const onAbort = (): void => {
      clearTimeout(timer)
      reject(signal?.reason)
    }
    const timer = setTimeout(() => {
      signal?.removeEventListener('abort', onAbort)
      resolve()
    }, ms)
    signal?.addEventListener('abort', onAbort, { once: true })
  })

const waitForIdentity = async (
  api: IdentityApi,
  signal: AbortSignal | undefined,
): Promise<IdentityInfo> => {
  let failures = 0
  for (let polls = 0; polls < RESTORE_LIMIT_MS / RESTORE_POLL_MS; polls += 1) {
    await sleep(RESTORE_POLL_MS, signal)
    try {
      const found = await api.account.getRestoredIdentity()
      failures = 0
      signal?.throwIfAborted()
      if (found !== undefined) return found
    } catch (caughtError) {
      if (signal?.aborted === true) throw caughtError
      if (caughtError instanceof RestoreChainOutdatedError) throw caughtError
      failures += 1
      if (failures >= RESTORE_READ_FAILURES) throw caughtError
    }
  }
  throw new ReportedError(IDENTITY_WORDS.restoreWaiting)
}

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
      if (message !== '') notify(`${IDENTITY_WORDS.loadFailed} ${message}`, 'error')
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
) {
  const identity = shallowRef<IdentityInfo | undefined>(undefined)
  /** Whether a restore the person started waits for the account server, which stays so until the identity arrives. */
  const isRestoreWaiting = shallowRef(false)
  const remote = createRemoteCalls<IdentityFailure>(IDENTITY_WORDS, notify)

  const settle = <T>(
    call: () => Promise<Result<T, IdentityFailure>>,
    proves: 'words' | 'sheets',
  ): Promise<Result<T, string>> =>
    remote.run(call, { describe: (failure) => IDENTITY_WORDS.describeFailure(failure, proves) })

  /** Reads the identity again. A failed read keeps what the store held. */
  const load = async (): Promise<void> => {
    await remote.load(
      () => api.account.getIdentity(),
      (found) => {
        identity.value = found
        if (found !== undefined) isRestoreWaiting.value = false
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

  const restore = async (
    proof: KitProof,
    signal?: AbortSignal,
  ): Promise<Result<IdentityInfo, string>> => {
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
    isRestoreWaiting.value = true
    remote.dropReads()
    identity.value = undefined
    return attempt(async () => {
      const found = await waitForIdentity(api, signal)
      isRestoreWaiting.value = false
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
  const devices = createDeviceStore(api, notify)

  return {
    identity,
    devices,
    load,
    watch: (signal: AbortSignal) => followChanges(api, signal, load, notify),
    create,
    delete: remove,
    recovery: { generateWords, restore, isRestoreWaiting },
    backup,
  }
}

export type IdentityStore = ReturnType<typeof createIdentityStore>
