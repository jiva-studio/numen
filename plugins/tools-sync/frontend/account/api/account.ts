/**
 * The JSON messages of the identity methods the plugin's backend serves, and the client that calls them. Keys and
 * meaning match the Go messages in backend/api; testdata/api holds the fixtures both sides are tested against.
 */
import { ReportedError, type Api, type ApiError } from '@numen/plugin-sdk'

import { read } from '../../api/call'

/**
 * The identity fingerprint is the name of the identity, which the person types to confirm a deletion. `isDeleted` is
 * true once this device deleted the cloud data, until a sign-in succeeds again. A device with no identity has neither.
 */
interface AccountStateResponse {
  readonly hasIdentity: boolean
  readonly account: string
  readonly isDeleted: boolean
}

interface ExportAccountDataResponse {
  readonly document: string
}

export interface AccountClient {
  getAccountState(): Promise<AccountStateResponse>
  deleteCloudData(): Promise<void>
  /** The JSON document of what the server holds of the identity. */
  exportAccountData(): Promise<string>
}

const NO_IDENTITY: AccountStateResponse = {
  hasIdentity: false,
  account: '',
  isDeleted: false,
}

const createFailure = (error: ApiError): Error =>
  Object.assign(new ReportedError(error.message), { code: error.code })

const NOT_CHOSEN: AccountStateResponse = { ...NO_IDENTITY, hasIdentity: true }

export function createAccountClient(api: Api): AccountClient {
  async function call<Req extends object, Res>(method: string, request: Req): Promise<Res> {
    const result = await api.call<Req, Res>(method, request)
    if (!result.ok) throw createFailure(result.error)
    return result.value
  }

  return {
    getAccountState: () =>
      read<Record<string, never>, AccountStateResponse>(
        api,
        'GetAccountState',
        {},
        { ifNoIdentity: NO_IDENTITY, ifNotStarted: NOT_CHOSEN, toError: createFailure },
      ),
    deleteCloudData: async () => {
      await call<Record<string, never>, Record<string, never>>('DeleteCloudData', {})
    },
    exportAccountData: async () =>
      (await call<Record<string, never>, ExportAccountDataResponse>('ExportAccountData', {}))
        .document,
  }
}
