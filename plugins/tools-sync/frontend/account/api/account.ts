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

interface GetOrCreateIdentityResponse {
  readonly isBackedUp: boolean
}

interface ExportAccountDataResponse {
  readonly document: string
}

export interface AccountClient {
  getAccountState(): Promise<AccountStateResponse>
  deleteCloudData(): Promise<void>
  /** The JSON document of what the server holds of the identity. */
  exportAccountData(): Promise<string>
  /**
   * Whether the backup of the identity is made; the backend has the host create the identity where there is none. A
   * device whose backend does not run, as one without an identity, has no backup.
   */
  getOrCreateIdentity(): Promise<boolean>
  /** Whether the backup of the identity is made, read without creating an identity or starting the backend. */
  isBackedUp(): Promise<boolean>
}

const NO_IDENTITY: AccountStateResponse = {
  hasIdentity: false,
  account: '',
  isDeleted: false,
}

const createFailure = (error: ApiError): Error =>
  Object.assign(new ReportedError(error.message), { code: error.code })

const NOT_CHOSEN: AccountStateResponse = { ...NO_IDENTITY, hasIdentity: true }

const NOT_BACKED_UP: GetOrCreateIdentityResponse = { isBackedUp: false }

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
    getOrCreateIdentity: () => readBackup(api, false),
    isBackedUp: () => readBackup(api, true),
  }
}

const readBackup = async (api: Api, isReadOnly: boolean): Promise<boolean> => {
  const answer = await read<{ isReadOnly: boolean }, GetOrCreateIdentityResponse>(
    api,
    'GetOrCreateIdentity',
    { isReadOnly },
    {
      ifNoIdentity: NOT_BACKED_UP,
      ifNotStarted: NOT_BACKED_UP,
      toError: createFailure,
      startsPlugin: !isReadOnly,
    },
  )
  return answer.isBackedUp
}
