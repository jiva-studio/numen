import { createApi } from '@numen/plugin-sdk'
import { SERVICE } from '../../api/call'
import { createAccountClient } from './account'

export const accountClient = createAccountClient(createApi(SERVICE))
