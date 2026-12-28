/**
 * The JSON message of the subscription method the plugin's backend serves, and the client that calls it. Numen Sync
 * reads the subscription to know whether the server takes the changes; Numen Account sells and manages it. Keys and
 * meaning match the Go messages in backend/api; testdata/api holds the fixtures both sides are tested against.
 */
import { ReportedError, type Api, type ApiError } from '@numen/plugin-sdk'
import { read } from '../../api/call'
import { getErrorText } from '../../lib/t'
import type { SubscriptionPhase } from '../lib/phase'

/**
 * The phase is empty when the device has no identity, or when the person did not choose Numen Sync on it
 * (isSyncChosen is false): the server is not asked then.
 */
interface SubscriptionResponse {
  readonly hasIdentity: boolean
  readonly isSyncChosen: boolean
  readonly phase: SubscriptionPhase | ''
}

export interface SubscriptionClient {
  getSubscription(): Promise<SubscriptionResponse>
}

const NO_IDENTITY: SubscriptionResponse = { hasIdentity: false, isSyncChosen: false, phase: '' }

const NOT_CHOSEN: SubscriptionResponse = { ...NO_IDENTITY, hasIdentity: true }

const createFailure = (error: ApiError): Error =>
  Object.assign(new ReportedError(getErrorText(error)), { code: error.code })

export function createSubscriptionClient(api: Api): SubscriptionClient {
  return {
    getSubscription: () =>
      read<Record<string, never>, SubscriptionResponse>(
        api,
        'GetSubscription',
        {},
        { ifNoIdentity: NO_IDENTITY, ifNotStarted: NOT_CHOSEN, toError: createFailure },
      ),
  }
}
