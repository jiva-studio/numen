/** The backup of the recovery words this device keeps until then: their reading and the check of three of them. */
import type { Client } from '@connectrpc/connect'
import { ErrorCode as ProtoErrorCode, type IdentityService } from '@numen/protocol'
import { asFailure, asValue, formatErrorCodeMessage, type Result } from '@numen/result'
import { type IdentityFailure, type Refusal, readFailure } from './answers'

/** The calls of IdentityService that make the backup of the kept recovery words. */
export type BackupRpc = Pick<Client<typeof IdentityService>, 'getRecoveryWords' | 'confirmRecoveryWords'>

/** The word the person wrote for a position of the recovery words, from 1 to 12. */
interface WordAnswer {
  readonly position: number
  readonly word: string
}

/** The backup of the recovery words this device keeps. */
export interface BackupClient {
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
  getWords: async () => {
    const answer = await rpc.getRecoveryWords({})
    const failure = readWordsFailure(answer)
    return failure === undefined ? asValue([...answer.words]) : asFailure(failure)
  },
  confirmWords: async (answers) => {
    const failure = readWordsFailure(
      await rpc.confirmRecoveryWords({
        answers: answers.map(({ position, word }) => ({ position, word })),
      }),
    )
    return failure === undefined ? asValue(undefined) : asFailure(failure)
  },
})
