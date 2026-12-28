/**
 * The calls of the plugin Numen Account over the cloud data of the identity: read whether this phone deleted it, and
 * delete it, which the plugin asks of the account server.
 */
import { asFailure, asValue, type Result } from '@numen/result'
import { getFailureText } from '@/shared/api/getFailureText'
import type { PluginCaller } from '@/shared/api/pluginService'

/** The state of the deletion as the plugin answers it; a phone with no identity has deleted nothing. */
interface ServedAccountState {
  readonly hasIdentity: boolean
  readonly isDeleted: boolean
}

export interface CloudDataApi {
  isDeleted(): Promise<Result<boolean, string>>
  delete(): Promise<Result<undefined, string>>
}

export function createCloudDataApi(plugins: PluginCaller, service: string): CloudDataApi {
  async function call<Res>(method: string): Promise<Result<Res, string>> {
    const answer = await plugins.call<object, Res>(service, method, {})
    return answer.ok ? asValue(answer.value) : asFailure(getFailureText(service, answer.error))
  }

  return {
    isDeleted: async () => {
      const answer = await call<ServedAccountState>('GetAccountState')
      return answer.ok ? asValue(answer.value.hasIdentity && answer.value.isDeleted) : answer
    },
    delete: async () => {
      const answer = await call<object>('DeleteCloudData')
      return answer.ok ? asValue(undefined) : answer
    },
  }
}
