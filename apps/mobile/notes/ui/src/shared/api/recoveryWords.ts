/**
 * The recovery words the phone keeps behind its screen lock, and the two ways a person takes them off the phone: the
 * share sheet and the clipboard. A native rejection carries the text of the phone, which is shown as it is.
 */
import { asFailure, asValue, type Result } from '@numen/result'
import { formatError } from './errors'
import { NumenCore } from './numenCore'

/** Whether the phone keeps recovery words, and whether the person marked them saved outside the phone. */
export interface RecoveryWordsState {
  readonly isKept: boolean
  readonly isSaved: boolean
}

export interface RecoveryWordsApi {
  getState(): Promise<Result<RecoveryWordsState, string>>
  /** Keeps the words behind the screen lock; keeping them asks for no screen lock. */
  save(words: readonly string[], isSaved: boolean): Promise<Result<undefined, string>>
  markSaved(): Promise<Result<undefined, string>>
  /** The kept words, once the screen lock passed. */
  read(): Promise<Result<readonly string[], string>>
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
    getState: () =>
      runNative(async () => {
        const state = await NumenCore.getRecoveryWordsState()
        return { isKept: state.isKept, isSaved: state.isSaved }
      }),
    save: (words, isSaved) =>
      runNative(async () => {
        await NumenCore.saveRecoveryWords({ words: [...words], isSaved })
        return undefined
      }),
    markSaved: () =>
      runNative(async () => {
        await NumenCore.markRecoveryWordsSaved()
        return undefined
      }),
    read: () => runNative(async () => [...(await NumenCore.readRecoveryWords()).words]),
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
