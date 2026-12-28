/**
 * The JSON message of the identity method the plugin's backend serves, and the client that calls it. Keys and meaning
 * match the Go messages in backend/api; testdata/api holds the fixtures both sides are tested against.
 */
import { ReportedError, type Api, type ApiError } from '@numen/plugin-sdk'
import { read } from '../../api/call'
import { getErrorText } from '../../lib/t'

interface GetOrCreateIdentityResponse {
  readonly isBackedUp: boolean
}

export interface IdentityClient {
  /**
   * Whether the backup of the identity is made; the backend has the host create the identity where there is none. A
   * device whose backend does not run, as one without an identity, has no backup.
   */
  getOrCreateIdentity(): Promise<boolean>
  /** Whether the backup of the identity is made, read without creating an identity or starting the backend. */
  isBackedUp(): Promise<boolean>
}

const NOT_BACKED_UP: GetOrCreateIdentityResponse = { isBackedUp: false }

const createFailure = (error: ApiError): Error =>
  Object.assign(new ReportedError(getErrorText(error)), { code: error.code })

export function createIdentityClient(api: Api): IdentityClient {
  return {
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
