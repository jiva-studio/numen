import { asFailure, asValue, type Result } from '@numen/result'
import { getFailureText } from '@/shared/api/getFailureText'
import type { PluginCaller } from '@/shared/api/pluginService'

/** A purchase needs the identity of this phone, even before the store opens. */
export async function getOrCreateIdentity(
  plugins: PluginCaller,
  service: string,
): Promise<Result<undefined, string>> {
  const answer = await plugins.call<{ isReadOnly: boolean }, { isBackedUp: boolean }>(
    service,
    'GetOrCreateIdentity',
    { isReadOnly: false },
  )
  return answer.ok ? asValue(undefined) : asFailure(getFailureText(service, answer.error))
}
