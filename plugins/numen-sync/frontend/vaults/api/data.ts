/**
 * The calls about what syncs beside the notes. The messages are those of backend/api; testdata/api holds the fixtures
 * both sides are tested against.
 */
import { ReportedError, type Api } from '@numen/plugin-sdk'

import { call, read, type Empty } from '../../api/call'
import { getErrorText } from '../../lib/t'

type Texts = Readonly<Record<string, string>>

export interface SyncedData {
  readonly owner: string
  readonly id: string
  readonly titles: Texts
  readonly descriptions: Texts
  readonly isOn: boolean
}

interface ListSyncedDataResponse {
  readonly entries: readonly SyncedData[]
}

interface SetSyncedDataRequest {
  readonly owner: string
  readonly id: string
  readonly isOn: boolean
}

export interface DataClient {
  /** Reads without starting the backend, which then answers no entry. */
  listSyncedData(): Promise<ListSyncedDataResponse>
  setSyncedData(request: SetSyncedDataRequest): Promise<void>
}

const NO_DATA: ListSyncedDataResponse = { entries: [] }

export const createDataClient = (api: Api): DataClient => ({
  listSyncedData: () =>
    read<Empty, ListSyncedDataResponse>(
      api,
      'ListSyncedData',
      {},
      {
        ifNoIdentity: NO_DATA,
        ifNotStarted: NO_DATA,
        toError: (failure) => new ReportedError(getErrorText(failure)),
      },
    ),
  setSyncedData: async (request) => {
    await call<SetSyncedDataRequest, Empty>(api, 'SetSyncedData', request)
  },
})
