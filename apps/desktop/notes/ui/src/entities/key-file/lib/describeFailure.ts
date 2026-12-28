import { t } from '@/shared/lib/t'
import type { KeyFileFailure } from './types'

const FAILURE_KEYS = {
  wrongPassphrase: 'keyFile.wrongPassphrase',
  emptyPassphrase: 'keyFile.emptyPassphrase',
  saveFailed: 'keyFile.saveFailed',
  invalidMode: 'keyFile.invalidMode',
} as const satisfies Partial<Record<KeyFileFailure['error'], string>>

/** What the key file store reports when the core refuses a call. */
export const describeFailure = (failure: KeyFileFailure): string =>
  failure.error in FAILURE_KEYS
    ? t(FAILURE_KEYS[failure.error as keyof typeof FAILURE_KEYS])
    : failure.message
