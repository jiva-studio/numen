import { createApi } from '@numen/plugin-sdk'
import { SERVICE } from '../../api/call'
import { createIdentityClient } from './identity'

export const identityClient = createIdentityClient(createApi(SERVICE))
