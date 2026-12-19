/** The identity this device creates at its first use, and the backup of the recovery words it keeps until then. */
import type { Client } from '@connectrpc/connect'
import { ErrorCode as ProtoErrorCode, type IdentityService } from '@numen/protocol'
import { asFailure, asValue, formatErrorCodeMessage, type Result } from '@numen/result'
import {
  type IdentityFailure,
  type IdentityInfo,
  type Refusal,
  readAnswer,
  readFailure,
  readInfo,
  readStartAnswer,
} from './answers'
/** The calls of IdentityService that create the identity without a person asking and make its backup. */
export type BackupRpc = Pick<
  Client<typeof IdentityService>,
  'getOrCreateIdentity' | 'getRecoveryWords' | 'confirmRecoveryWords'
>

/** The word the person wrote for a position of the recovery words, from 1 to 12. */
interface WordAnswer {
  readonly position: number
  readonly word: string
}

/** The identity this device creates at its first use and the backup of its recovery words. */
export interface BackupClient {
  /** The identity of this device, created without showing its words where there is none. */
  getOrCreate(): Promise<Result<IdentityInfo, IdentityFailure>>
  /** The words this device keeps until the backup, once the check of the system passed. */
  getWords(): Promise<Result<readonly string[], IdentityFailure>>
  /** Makes the backup when the three words are right; a wrong word is the failure invalidWords. */
  confirmWords(answers: readonly WordAnswer[]): Promise<Result<undefined, IdentityFailure>>
}

const readWordsFailure = (answer: Refusal): IdentityFailure | undefined =>
  answer.error === ProtoErrorCode.NOT_FOUND
    ? { error: 'noKeptWords', message: answer.detail || formatErrorCodeMessage(answer.error) }
    : readFailure(answer)

export const createBackupClient = (rpc: BackupRpc): BackupClient => ({
  getOrCreate: async () => {
    const answer = await rpc.getOrCreateIdentity({})
    return readAnswer(answer, {
      value: answer.identity,
      read: readInfo,
      missing: 'The core returned no identity.',
    })
  },
  getWords: async () => {
    const answer = await rpc.getRecoveryWords({})
    const failure = readWordsFailure(answer)
    return failure === undefined ? asValue([...answer.words]) : asFailure(failure)
  },
  confirmWords: async (answers) =>
    readStartAnswer(
      await rpc.confirmRecoveryWords({
        answers: answers.map(({ position, word }) => ({ position, word })),
      }),
    ),
})
