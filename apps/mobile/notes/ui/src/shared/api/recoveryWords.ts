/**
 * What the phone does with the recovery words outside the core: the screen lock it asks for before the core shows them,
 * and the two ways a person takes them off the phone, the share sheet and the clipboard.
 */
import { asFailure, asValue, type Result } from '@numen/result'
import { t, type TextKey } from '../lib/t'
import { NumenCore, SCREEN_LOCK_CANCELED } from './numenCore'

export interface RecoveryWordsApi {
  /** True once the screen lock passed, at once on a phone with none; false when the person canceled it. */
  checkScreenLock(): Promise<Result<boolean, string>>
  share(text: string): Promise<Result<undefined, string>>
  /** Copies the text marked sensitive; the phone clears the clipboard a minute later. */
  copy(text: string): Promise<Result<undefined, string>>
}

async function runNative<T>(call: () => Promise<T>, failure: TextKey): Promise<Result<T, string>> {
  try {
    return asValue(await call())
  } catch {
    return asFailure(t(failure))
  }
}

export function createRecoveryWordsApi(): RecoveryWordsApi {
  return {
    checkScreenLock: () =>
      runNative(async () => {
        try {
          await NumenCore.checkScreenLock({
            title: t('settings.identity.recoveryWords'),
            description: t('recoveryWords.screenLockDescription'),
          })
          return true
        } catch (error) {
          if (error instanceof Error && 'code' in error && error.code === SCREEN_LOCK_CANCELED) return false
          throw error
        }
      }, 'recoveryWords.screenLockNotPassed'),
    share: (text) =>
      runNative(async () => {
        await NumenCore.shareText({ text })
        return undefined
      }, 'recoveryWords.phoneFailed'),
    copy: (text) =>
      runNative(async () => {
        await NumenCore.copySensitiveText({ text, label: t('recoveryWords.clipboardLabel') })
        return undefined
      }, 'recoveryWords.phoneFailed'),
  }
}
