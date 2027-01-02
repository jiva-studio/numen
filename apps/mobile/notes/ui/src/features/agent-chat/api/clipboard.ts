/** The clipboard of the phone for an ordinary text. */
import { asFailure, asValue, type Result } from '@numen/result'
import { t } from '@/shared/lib/t'
import { NumenCore } from '@/shared/api/numenCore'

export async function copyText(text: string): Promise<Result<undefined, string>> {
  try {
    await NumenCore.copyText({ text })
    return asValue(undefined)
  } catch {
    return asFailure(t('recoveryWords.phoneFailed'))
  }
}
