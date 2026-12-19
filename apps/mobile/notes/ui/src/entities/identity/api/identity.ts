/**
 * The calls of the identity the phone makes: reading it, making recovery words, creating the identity from them,
 * starting a restore from the words of another device, and the backup: the words the core keeps until then and the
 * check of three of them.
 */
import {
  createIdentityClient,
  type IdentityFailure,
  type IdentityInfo,
} from '@numen/core-client'
import { asFailure, asValue, type Result } from '@numen/result'
import { formatError } from '@/shared/api/errors'
import type { MobileClients } from '@/shared/api/clients'
import type { PhoneIdentity, WordAnswer } from '../lib/identity'
import { WORDS } from '../words'

export interface IdentityApi {
  /** The identity of the phone, or undefined while it has none. */
  getIdentity(): Promise<Result<PhoneIdentity | undefined, string>>
  generateWords(): Promise<Result<readonly string[], string>>
  createIdentity(words: readonly string[]): Promise<Result<PhoneIdentity, string>>
  /**
   * Starts a restore from the words, in place of an identity of the phone without backup; the core completes it once
   * the sync server answered.
   */
  startRestore(words: readonly string[]): Promise<Result<undefined, string>>
  /** The recovery words the core keeps until the backup of the identity is made. */
  getWords(): Promise<Result<readonly string[], string>>
  /** Makes the backup when the three words are right; the core then deletes the words. */
  confirmWords(answers: readonly WordAnswer[]): Promise<Result<undefined, string>>
}

const FAILURE_TEXTS: Readonly<Partial<Record<IdentityFailure['error'], string>>> = {
  invalidWords: WORDS.invalidWords,
  identityExists: WORDS.identityExists,
  keyStoreFailed: WORDS.keyStoreFailed,
  chainOutdated: WORDS.chainOutdated,
  noKeptWords: WORDS.noKeptWords,
  restorePending: WORDS.restorePending,
}

const describeFailure = (failure: IdentityFailure): string =>
  FAILURE_TEXTS[failure.error] ?? failure.message

const readIdentity = (info: IdentityInfo): PhoneIdentity => ({
  accountFingerprint: info.accountFingerprint,
  deviceFingerprint: info.deviceFingerprint,
  isBackedUp: info.isBackedUp,
})

async function runCall<T>(call: () => Promise<Result<T, string>>): Promise<Result<T, string>> {
  try {
    return await call()
  } catch (error) {
    return asFailure(formatError(error))
  }
}

export function createIdentityApi(rpc: MobileClients['identity']): IdentityApi {
  const { account, backup } = createIdentityClient(rpc)
  return {
    getIdentity: () =>
      runCall(async () => {
        const found = await account.get()
        if (!found.ok) return asFailure(describeFailure(found.error))
        return asValue(found.value === undefined ? undefined : readIdentity(found.value))
      }),
    generateWords: () => runCall(async () => asValue(await account.generateWords())),
    createIdentity: (words) =>
      runCall(async () => {
        const created = await account.create(words)
        return created.ok
          ? asValue(readIdentity(created.value))
          : asFailure(describeFailure(created.error))
      }),
    startRestore: (words) =>
      runCall(async () => {
        const started = await account.startRestore(words, true, true)
        return started.ok ? asValue(undefined) : asFailure(describeFailure(started.error))
      }),
    getWords: () =>
      runCall(async () => {
        const kept = await backup.getWords()
        return kept.ok ? asValue(kept.value) : asFailure(describeFailure(kept.error))
      }),
    confirmWords: (answers) =>
      runCall(async () => {
        const confirmed = await backup.confirmWords(answers)
        return confirmed.ok ? asValue(undefined) : asFailure(describeFailure(confirmed.error))
      }),
  }
}
