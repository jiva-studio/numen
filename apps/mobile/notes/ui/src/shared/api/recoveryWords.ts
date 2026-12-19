/**
 * What the phone does with the recovery words outside the core: the screen lock it asks for before the core shows them,
 * and the two ways a person takes them off the phone, the share sheet and the clipboard. A native rejection carries
 * the text of the phone, which is shown as it is.
 */
import { asFailure, asValue, type Result } from '@numen/result'
import { formatError } from './errors'
import { NumenCore } from './numenCore'

export interface RecoveryWordsApi {
  /** Passes once the screen lock passed, at once on a phone with none. */
  checkScreenLock(): Promise<Result<undefined, string>>
  share(text: string): Promise<Result<undefined, string>>
  /** Copies the text marked sensitive; the phone clears the clipboard a minute later. */
  copy(text: string): Promise<Result<undefined, string>>
}

async function runNative<T>(call: () => Promise<T>): Promise<Result<T, string>> {
  try {
    return asValue(await call())
  } catch (error) {
    return asFailure(
      error instanceof Error && error.message.trim() ? error.message.trim() : formatError(error),
    )
  }
}

export function createRecoveryWordsApi(): RecoveryWordsApi {
  return {
    checkScreenLock: () =>
      runNative(async () => {
        await NumenCore.checkScreenLock()
        return undefined
      }),
    share: (text) =>
      runNative(async () => {
        await NumenCore.shareText({ text })
        return undefined
      }),
    copy: (text) =>
      runNative(async () => {
        await NumenCore.copySensitiveText({ text })
        return undefined
      }),
  }
}
