import { createApi } from '@numen/plugin-sdk'
import { SERVICE } from '../../api/call'
import { createDataClient } from './data'
import { createStatusClient, createVaultsClient } from './vaults'

export const vaultsClient = createVaultsClient(createApi(SERVICE))
export const statusClient = createStatusClient(createApi(SERVICE))
export const dataClient = createDataClient(createApi(SERVICE))
