/** The calls of the backup of the identity: the recovery words the core keeps until then and the check of three of them. */
import { createIdentityClient } from '@numen/core-client'
import { asFailure, asValue, type Result } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import type { WordAnswer } from '../lib/identity'
import { describeFailure, runCall } from './failure'

export interface BackupApi {
  /** The recovery words the core keeps until the backup of the identity is made. */
  getWords(): Promise<Result<readonly string[], string>>
  /** Makes the backup when the three words are right; the core then deletes the words. */
  confirmWords(answers: readonly WordAnswer[]): Promise<Result<undefined, string>>
}

export function createBackupApi(rpc: MobileClients['identity']): BackupApi {
  const { backup } = createIdentityClient(rpc)
  return {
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
