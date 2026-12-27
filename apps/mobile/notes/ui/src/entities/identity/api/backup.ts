/** The calls of the backup of the identity: the recovery words the core keeps until then and the check of three of them. */
import { createBackupClient } from '@numen/core-client'
import { asFailure, asValue, type Result } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import { formatCallClause } from '@/shared/api/errors'
import type { WordAnswer } from '../lib/identity'
import { formatFailureClause, runCall } from './failure'

export interface BackupApi {
  /** The recovery words the core keeps until the backup of the identity is made. */
  getWords(): Promise<Result<readonly string[], string>>
  /** Makes the backup when the three words are right; the core then deletes the words. */
  confirmWords(answers: readonly WordAnswer[]): Promise<Result<undefined, string>>
}

export function createBackupApi(rpc: MobileClients['identity']): BackupApi {
  const backup = createBackupClient(rpc)
  return {
    getWords: () =>
      runCall(async () => {
        const kept = await backup.getWords()
        return kept.ok ? asValue(kept.value) : asFailure(formatFailureClause(kept.error))
      }, formatCallClause),
    confirmWords: (answers) =>
      runCall(async () => {
        const confirmed = await backup.confirmWords(answers.map((one) => ({ ...one, position: 0 })))
        return confirmed.ok ? asValue(undefined) : asFailure(formatFailureClause(confirmed.error))
      }, formatCallClause),
  }
}
